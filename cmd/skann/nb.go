package main

// skann -nb: a book from nb.no instead of a PDF. Each step is skipped
// when its output is already there, so a stopped run picks up again.
//
//	go run ./cmd/skann -nb digibok_2007032901031 -slug is-slottet
//
//	fetch     bøker/nb/<id>/manifest.json and img/NNNN.jpg
//	ocr       bøker/nb/<id>/ocr.tsv, one row per line, Apple Vision
//	          (ocr-nb.tsv with -lang nb, for a book in Bokmål)
//	assemble  bøker/<shelf>/<slug>.md with metadata and page marks
//	check     bøker/<shelf>/<slug>.check.txt, words to look at
//	epub      bøker/<shelf>/<slug>.epub, made by pandoc
//
// Hand-checked fixes go in bøker/<shelf>/<slug>.fixes and real words
// the word lists lack in bøker/<shelf>/words.txt; check applies and
// reads them. bøker/nb/ and the shelf stay out of git.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const nbAPI = "https://api.nb.no/catalog/v1/iiif/URN:NBN:no-nb_"

var (
	reNBID = regexp.MustCompile(`^digibok_\d+$`)
	reSlug = regexp.MustCompile(`^[a-z0-9-]+$`)
)

type nbOptions struct {
	id, slug    string
	shelf, work string
	lang        language
	blank       float64
	jobs        int
	pause       time.Duration
	words       []string
	lookup      bool
	steps       map[string]bool
}

func (o nbOptions) dir() string  { return filepath.Join(o.work, o.id) }
func (o nbOptions) urn() string  { return "URN:NBN:no-nb_" + o.id }
func (o nbOptions) book() string { return o.shelfFile(".md") }
func (o nbOptions) shelfFile(ext string) string {
	return filepath.Join(o.shelf, o.slug+ext)
}

// nbPage is one numbered page of the scan. Covers (C1, I1 …) are
// left out.
type nbPage struct {
	num     string // "0001", also the image file name
	label   string // printed page number, or ""
	service string // IIIF image service
	size    image.Point
}

// nbMeta is what the catalogue says about the book.
type nbMeta struct {
	Title, Subtitle, Author, Year, Published, Extent string
}

var errNBArgs = errors.New("-nb wants an id like " +
	"digibok_2007032901031, -slug a file name like is-slottet")

func runNB(o nbOptions) error {
	if !reNBID.MatchString(o.id) || !reSlug.MatchString(o.slug) {
		return errNBArgs
	}
	img := filepath.Join(o.dir(), "img")
	if err := os.MkdirAll(img, 0o755); err != nil {
		return err
	}
	f := &fetcher{client: &http.Client{Timeout: 2 * time.Minute},
		pause: o.pause}
	pages, md, err := readManifest(f, o)
	if err != nil {
		return err
	}
	fmt.Printf("%s: %s (%s), %d pages\n", o.id, md.Title, md.Year,
		len(pages))
	if o.steps["fetch"] {
		if err := fetchImages(f, pages, o.dir()); err != nil {
			return err
		}
	}
	if o.steps["ocr"] {
		if err := runVision(o, pages); err != nil {
			return err
		}
	}
	if o.steps["assemble"] {
		if err := os.MkdirAll(o.shelf, 0o755); err != nil {
			return err
		}
		if err := assembleBook(o, pages, md); err != nil {
			return err
		}
	}
	if o.steps["check"] {
		if err := checkBook(o); err != nil {
			return err
		}
	}
	if o.steps["epub"] {
		return writeEpub(o)
	}
	return nil
}

// readManifest loads the IIIF manifest (fetched once) and reads the
// pages and the catalogue fields from it.
func readManifest(f *fetcher, o nbOptions) ([]nbPage, nbMeta, error) {
	var md nbMeta
	path := filepath.Join(o.dir(), "manifest.json")
	if err := f.save(nbAPI+o.id+"/manifest", path); err != nil {
		return nil, md, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, md, err
	}
	var m struct {
		Label    string `json:"label"`
		Metadata []struct {
			Label string `json:"label"`
			Value string `json:"value"`
		} `json:"metadata"`
		Sequences []struct {
			Canvases []struct {
				Label  string `json:"label"`
				Width  int    `json:"width"`
				Height int    `json:"height"`
				Images []struct {
					Resource struct {
						Service struct {
							ID string `json:"@id"`
						} `json:"service"`
					} `json:"resource"`
				} `json:"images"`
			} `json:"canvases"`
		} `json:"sequences"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, md, fmt.Errorf("%s: %w", path, err)
	}
	if len(m.Sequences) == 0 {
		return nil, md, fmt.Errorf("%s: no pages", path)
	}
	numbered := regexp.MustCompile(`_(\d{4})$`)
	var pages []nbPage
	for _, c := range m.Sequences[0].Canvases {
		if len(c.Images) == 0 {
			continue
		}
		s := c.Images[0].Resource.Service.ID
		n := numbered.FindStringSubmatch(s)
		if n == nil {
			continue
		}
		label := strings.TrimSpace(c.Label)
		if label == "-" {
			label = ""
		}
		pages = append(pages, nbPage{n[1], label, s,
			image.Pt(c.Width, c.Height)})
	}
	repairLabels(pages)
	fields := map[string]string{}
	for _, f := range m.Metadata {
		fields[f.Label] = f.Value
	}
	return pages, catalogue(fields, m.Label), nil
}

// repairLabels puts printed page numbers back in order where the
// catalogue has them wrong. Is-slottet has 150–155 labelled 10–15
// and 156–158 unlabelled. A number lower than the one before becomes
// the next in turn; a gap of unlabelled pages is filled when the
// numbers on both sides leave exactly room for it.
func repairLabels(pages []nbPage) {
	prev, gap := 0, 0
	for i := range pages {
		n, err := strconv.Atoi(pages[i].label)
		switch {
		case err != nil && prev > 0:
			gap++
			continue
		case err != nil:
			continue
		case prev > 0 && n <= prev:
			n = prev + 1 + gap
			fmt.Printf("page %s: label %s → %d\n", pages[i].num,
				pages[i].label, n)
			pages[i].label = strconv.Itoa(n)
		}
		if gap > 0 && n == prev+gap+1 {
			for j := 1; j <= gap; j++ {
				pages[i-j].label = strconv.Itoa(n - j)
			}
		}
		prev, gap = n, 0
	}
}

var (
	reYear     = regexp.MustCompile(`\b1[5-9]\d\d\b|\b20\d\d\b`)
	reLifespan = regexp.MustCompile(`\s*\([^)]*\)\s*$`)
)

// catalogue tidies the catalogue fields: «Is-slottet : roman» is
// title and subtitle, «Vesaas, Tarjei (1897-1970)» is Tarjei Vesaas.
func catalogue(f map[string]string, label string) nbMeta {
	md := nbMeta{Title: f["Tittel"], Author: f["Forfatter"],
		Published: f["Publisert"], Extent: f["Omfang"]}
	if md.Title == "" {
		md.Title = label
	}
	if t, sub, ok := strings.Cut(md.Title, " : "); ok {
		md.Title, md.Subtitle = t, sub
	}
	md.Author = reLifespan.ReplaceAllString(md.Author, "")
	if last, first, ok := strings.Cut(md.Author, ", "); ok {
		md.Author = first + " " + last
	}
	md.Year = reYear.FindString(md.Published)
	return md
}

// fetcher asks nb.no for one thing at a time, with a pause between
// pages, and retries server errors with growing waits.
type fetcher struct {
	client *http.Client
	pause  time.Duration
	last   time.Time
}

// save fetches url into path unless path is there already.
func (f *fetcher) save(url, path string) error {
	if st, err := os.Stat(path); err == nil && st.Size() > 0 {
		return nil
	}
	f.wait()
	b, err := f.get(url)
	if err != nil {
		return err
	}
	return writeWhole(path, b)
}

// writeWhole writes to .part first: whole or nothing.
func writeWhole(path string, b []byte) error {
	part := path + ".part"
	if err := os.WriteFile(part, b, 0o644); err != nil {
		return err
	}
	return os.Rename(part, path)
}

// wait keeps the pause between one page and the next.
func (f *fetcher) wait() {
	if d := time.Until(f.last.Add(f.pause)); d > 0 {
		time.Sleep(d)
	}
	f.last = time.Now()
}

func (f *fetcher) get(url string) ([]byte, error) {
	var err error
	for try := range 4 {
		if try > 0 {
			time.Sleep(time.Duration(try*try) * 5 * time.Second)
		}
		var b []byte
		var retry bool
		b, retry, err = f.once(url)
		if err == nil {
			return b, nil
		}
		if !retry {
			break
		}
	}
	return nil, fmt.Errorf("%s: %w", url, err)
}

func (f *fetcher) once(url string) (b []byte, retry bool, err error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		retry = resp.StatusCode == 429 || resp.StatusCode >= 500
		return nil, retry, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err = io.ReadAll(resp.Body)
	return b, true, err
}

// nb.no serves a page in tiles. The size, the address and the
// User-Agent are those of nbno.py, which the same books open for.
const (
	tileSize  = 1024
	userAgent = "Mozilla/5.0"
	quality   = 95 // of the page put together from the tiles
	sizeSlack = 4  // pixels the manifest may be off by
)

// page fetches the tiles of p and puts them together. The tiles set the
// size: the manifest can be a pixel off.
func (f *fetcher) page(p nbPage) ([]byte, error) {
	if p.size.X <= 0 || p.size.Y <= 0 {
		return nil, fmt.Errorf("page %s: no size in the manifest", p.num)
	}
	type placed struct {
		at  image.Rectangle
		img image.Image
	}
	var tiles []placed
	var size image.Rectangle
	area := 0
	for y := 0; y < p.size.Y; y += tileSize {
		for x := 0; x < p.size.X; x += tileSize {
			url := fmt.Sprintf("%s/%d,%d,%d,%d/full/0/native.jpg",
				p.service, x, y, tileSize, tileSize)
			b, err := f.get(url)
			if err != nil {
				return nil, err
			}
			tile, err := jpeg.Decode(bytes.NewReader(b))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", url, err)
			}
			d := tile.Bounds().Size()
			at := image.Rect(x, y, x+d.X, y+d.Y)
			tiles = append(tiles, placed{at, tile})
			size = size.Union(at)
			area += d.X * d.Y
		}
	}
	off := size.Max.Sub(p.size)
	if area != size.Dx()*size.Dy() || max(off.X, -off.X) > sizeSlack ||
		max(off.Y, -off.Y) > sizeSlack {
		return nil, fmt.Errorf("page %s: the tiles make %v, want %v",
			p.num, size.Max, p.size)
	}
	whole := image.NewRGBA(size)
	for _, t := range tiles {
		draw.Draw(whole, t.at, t.img, t.img.Bounds().Min, draw.Src)
	}
	var out bytes.Buffer
	err := jpeg.Encode(&out, whole, &jpeg.Options{Quality: quality})
	return out.Bytes(), err
}

// fetchImages downloads every page image not yet on disk.
func fetchImages(f *fetcher, pages []nbPage, dir string) error {
	got := 0
	for _, p := range pages {
		dst := filepath.Join(dir, "img", p.num+".jpg")
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		f.wait()
		b, err := f.page(p)
		if err != nil {
			return err
		}
		if err := writeWhole(dst, b); err != nil {
			return err
		}
		if got++; got%20 == 0 {
			fmt.Printf("fetched %d, now at page %s\n", got, p.num)
		}
	}
	fmt.Printf("%d pages fetched now\n", got)
	return nil
}
