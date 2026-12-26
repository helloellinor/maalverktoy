package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestJoinHyphenAndPageMark(t *testing.T) {
	j := &joiner{hyphened: map[string]bool{"sol-huset": true},
		plain: map[string]bool{}}
	cases := []struct {
		lines []string
		want  string
	}{
		{[]string{"Ho sette seg ved vind-", "auga og venta"},
			"Ho sette seg ved vindauga og venta"},
		{[]string{"ei gammal stall-", "lykt"},
			"ei gammal stall-lykt"},
		{[]string{"inn i Sol-", "huset no"},
			"inn i Sol-huset no"},
		{[]string{"Ho sette seg ved vind-",
			markOpen + "[s. 8]" + markClose + "auga og venta"},
			"Ho sette seg ved vindauga [s. 8] og venta"},
		{[]string{markOpen + "[s. 5]" + markClose + "- Kom no inn",
			"att til meg - sa ho"},
			"[s. 5] – Kom no inn att til meg – sa ho"},
	}
	for _, c := range cases {
		if got := j.join(c.lines); got != c.want {
			t.Errorf("join %q\n got %q\nwant %q", c.lines, got,
				c.want)
		}
	}
}

func TestStandardFixes(t *testing.T) {
	var log strings.Builder
	in := "Det regna lenge. 1 morgon var alt vått. Ho gløymde à " +
		"lukke. Side 1 av 2. Eg og Per, du og."
	want := "Det regna lenge. I morgon var alt vått. Ho gløymde å " +
		"lukke. Side 1 av 2. Eg og Per, du òg."
	got := standardFixes(in, languages["nn"], &log)
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestBokmaalKeepsOg(t *testing.T) {
	var log strings.Builder
	in := "[s. 9] Det regnet lenge. 1 morgen kommer hun, og. Han " +
		"glemte à lukke."
	want := "[s. 9] Det regnet lenge. I morgen kommer hun, og. Han " +
		"glemte å lukke."
	got := standardFixes(in, languages["nb"], &log)
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	report := checkReport(got, known{}, languages["nb"], log.String())
	if strings.Contains(report, "òg") {
		t.Errorf("the Bokmål report talks of «òg»:\n%s", report)
	}
	if !strings.Contains(report, "before a stop: 1, pages 9\n") {
		t.Errorf("«og» before a stop is not listed:\n%s", report)
	}
}

func TestLanguageReachesOCRAndMetadata(t *testing.T) {
	for _, c := range []struct{ lang, models, file, meta string }{
		{"nn", "nn-NO,nb-NO", "ocr.tsv", "(Apple Vision, nn-NO)"},
		{"nb", "nb-NO,nn-NO", "ocr-nb.tsv", "(Apple Vision, nb-NO)"},
	} {
		l := languages[c.lang]
		got := strings.Join(l.visionArgs([]string{"a.jpg"}), " ")
		if want := "--use " + c.models + " a.jpg"; got != want {
			t.Errorf("%s: args %q, want %q", c.lang, got, want)
		}
		o := nbOptions{id: "digibok_1", work: "w", lang: l}
		if want := "w/digibok_1/" + c.file; o.ocrFile() != want {
			t.Errorf("%s: %q, want %q", c.lang, o.ocrFile(), want)
		}
		head := frontMatter(nbMeta{Title: "Steinbrua"}, o.urn(), l)
		if !strings.Contains(head, c.meta) {
			t.Errorf("%s: %q not in\n%s", c.lang, c.meta, head)
		}
	}
}

// The EPUB carries the book's language and lands on the shelf asked
// for.
func TestEpubLanguageAndShelf(t *testing.T) {
	if _, err := exec.LookPath("pandoc"); err != nil {
		t.Skip("no pandoc")
	}
	for _, code := range []string{"nn", "nb"} {
		o := nbOptions{slug: "steinbrua", shelf: t.TempDir(),
			lang: languages[code]}
		text := "---\ntitle: Steinbrua\n---\n\n## 1\n\n" +
			"[s. 5] Det regnet lenge.\n"
		err := os.WriteFile(o.book(), []byte(text), 0o644)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeEpub(o); err != nil {
			t.Fatal(err)
		}
		opf := readZipped(t, filepath.Join(o.shelf, "steinbrua.epub"),
			".opf")
		want := "<dc:language>" + code + "</dc:language>"
		if !strings.Contains(opf, want) {
			t.Errorf("%s: no %s in\n%s", code, want, opf)
		}
	}
}

// readZipped gives the first file in the zip whose name ends in ext.
func readZipped(t *testing.T, path, ext string) string {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, f := range z.File {
		if !strings.HasSuffix(f.Name, ext) {
			continue
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		b, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	t.Fatalf("no %s in %s", ext, path)
	return ""
}

func TestReplaceWord(t *testing.T) {
	got, n := replaceWord("deg óg, óg óg. lóg", "óg", "òg")
	if got != "deg òg, òg òg. lóg" || n != 3 {
		t.Errorf("got %q, %d", got, n)
	}
}

func TestAutofix(t *testing.T) {
	k := known{"lampa": true, "òg": true, "idé": true, "ide": false,
		"skulen": true, "nei": true}
	delete(k, "ide")
	var log strings.Builder
	in := "Iampa lyste, han óg. Ein ide om Skuien. Neil"
	want := "lampa lyste, han óg. Ein idé om Skulen. Nei!"
	if got := autofix(in, k, &log); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestUnknownWordsHavePages(t *testing.T) {
	k := known{"han": true, "gjekk": true}
	text := "[s. 5] Han gjekk morkande [s. 6] morkande han"
	u := unknownWords(text, k)
	s := u["morkande"]
	if s == nil || s.n != 2 || strings.Join(s.pages, ",") != "5,6" {
		t.Errorf("got %+v", s)
	}
}

func TestRepairLabels(t *testing.T) {
	in := []string{"", "", "148", "149", "10", "11", "", "", "152",
		"153", ""}
	want := []string{"", "", "148", "149", "150", "151", "", "",
		"152", "153", ""}
	in2 := []string{"7", "8", "", "", "11"}
	want2 := []string{"7", "8", "9", "10", "11"}
	for c, l := range [][2][]string{{in, want}, {in2, want2}} {
		var ps []nbPage
		for _, s := range l[0] {
			ps = append(ps, nbPage{label: s})
		}
		repairLabels(ps)
		for i, p := range ps {
			if p.label != l[1][i] {
				t.Errorf("case %d page %d: %q, want %q", c, i,
					p.label, l[1][i])
			}
		}
	}
}

func TestCatalogue(t *testing.T) {
	md := catalogue(map[string]string{
		"Tittel":    "Steinbrua : roman",
		"Forfatter": "Nordmo, Kari (1901-1980)",
		"Publisert": "Oslo:Fjordforlaget, 1955",
	}, "")
	if md.Title != "Steinbrua" || md.Subtitle != "roman" ||
		md.Author != "Kari Nordmo" || md.Year != "1955" {
		t.Errorf("got %+v", md)
	}
}

// page sets invented lines on a page: 0.02 high, 0.02 apart.
func page(top float64, lines ...string) []row {
	var rows []row
	for _, l := range lines {
		if l != "" {
			rows = append(rows, row{0.1, top, top + 0.02, 0.02, l})
		}
		top += 0.02
	}
	return rows
}

const long = "Det regnet lenge den høsten, og veien var borte"

func prose(n int) []string {
	return strings.Split(strings.Repeat(long+"\n", n-1)+long, "\n")
}

// Prose about a school or a library is no stamp, and a short first
// line is no pencil note when the text starts that high.
func TestCleanKeepsProse(t *testing.T) {
	rows := page(0.056, "og så var han hjemme.",
		"Hun gikk på skolen og siden til biblioteket hver dag")
	if got := clean(rows, 0.056); len(got) != 2 {
		t.Errorf("got %d lines, want 2: %+v", len(got), got)
	}
	rows = page(0.05, "Merk:", "Fjordby folkebibliotek")
	if got := clean(rows, 0.1); len(got) != 0 {
		t.Errorf("notes and stamps left: %+v", got)
	}
}

func TestTitledPartsAndBlankLines(t *testing.T) {
	big := func(text string, top float64) row {
		return row{0.3, top, top + 0.03, 0.03, text}
	}
	num := func(text string, top float64) row {
		return row{0.45, top, top + 0.016, 0.016, text}
	}
	body := prose(9)
	first := append([]row{big("Den gamle brua", 0.05),
		num("1", 0.18)}, page(0.22, body...)...)
	first[len(first)-1].text = "og så ble det stille."
	// A blank line at the page turn, one on the page, and a number.
	second := page(0.056, append(append(prose(3), "",
		"Mandag. "+long), body...)...)
	second = append(second, num("2", 0.4))
	second = append(second, page(0.44, body...)...)
	// The number is lost, but not the room for it.
	third := page(0.1, body...)
	fourth := append([]row{big("Det nye huset", 0.05)},
		page(0.2, body...)...)
	fifth := append(page(0.056, body...), num("2", 0.4))
	fifth = append(fifth, page(0.44, body...)...)
	pages := map[string][]row{"1": first, "2": second, "3": third,
		"4": fourth, "5": fifth}
	order := []string{"1", "2", "3", "4", "5"}
	got := assemble(pages, order, nil, newJoiner(pages),
		layout{0.056, 0.6})
	var marks []string
	for _, l := range strings.Split(got, "\n") {
		if strings.HasPrefix(l, "#") || strings.HasPrefix(l, "* *") {
			marks = append(marks, l)
		}
	}
	want := "# Den gamle brua|## 1|* * *|* * *|## 2|## 3|" +
		"# Det nye huset|## 1|## 2"
	if s := strings.Join(marks, "|"); s != want {
		t.Errorf("got  %s\nwant %s", s, want)
	}
}

func TestSameLine(t *testing.T) {
	rows := []row{{0.5, 0.2, 0.22, 0.02, "sa hun."},
		{0.1, 0.201, 0.221, 0.02, "Kom inn,"}}
	got := sameLine(rows)
	if len(got) != 1 || got[0].text != "Kom inn, sa hun." {
		t.Errorf("got %+v", got)
	}
}

func TestDashRow(t *testing.T) {
	j := joiner{}
	got := j.join([]string{"- Eg veit - - -, sa ho. Vent - - -"})
	if want := "– Eg veit – – –, sa ho. Vent – – –"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A page comes in tiles, and is one picture on disk.
func TestFetchTiles(t *testing.T) {
	size := image.Pt(tileSize+300, tileSize+200)
	src := image.NewRGBA(image.Rectangle{Max: size})
	for y := range size.Y {
		for x := range size.X {
			src.Set(x, y, color.RGBA{uint8(x / 8), uint8(y / 8), 90, 255})
		}
	}
	var asked []string
	h := func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		if r.UserAgent() != userAgent {
			t.Errorf("User-Agent %q", r.UserAgent())
		}
		var x, y, wd, ht int
		if _, err := fmt.Sscanf(r.URL.Path,
			"/b_0001/%d,%d,%d,%d/full/0/native.jpg",
			&x, &y, &wd, &ht); err != nil {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		jpeg.Encode(w, src.SubImage(image.Rect(x, y, x+wd, y+ht)),
			&jpeg.Options{Quality: 100})
	}
	srv := httptest.NewServer(http.HandlerFunc(h))
	defer srv.Close()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "img"), 0o755); err != nil {
		t.Fatal(err)
	}
	f := &fetcher{client: srv.Client()}
	pages := []nbPage{{num: "0001", service: srv.URL + "/b_0001",
		size: size.Sub(image.Pt(1, 0))}} // a pixel off, as nb.no can be
	for range 2 { // the second time it is there already
		if err := fetchImages(f, pages, dir); err != nil {
			t.Fatal(err)
		}
	}
	if len(asked) != 4 {
		t.Errorf("asked for %v", asked)
	}
	file, err := os.Open(filepath.Join(dir, "img", "0001.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	got, err := jpeg.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds().Size() != size {
		t.Fatalf("size %v, want %v", got.Bounds().Size(), size)
	}
	for _, p := range []image.Point{{9, 9}, {1023, 500}, {1024, 500},
		{500, 1024}, {1300, 1200}} {
		r1, g1, _, _ := src.At(p.X, p.Y).RGBA()
		r2, g2, _, _ := got.At(p.X, p.Y).RGBA()
		if d := max(r1, r2) - min(r1, r2); d>>8 > 6 {
			t.Errorf("%v: red off by %d", p, d>>8)
		}
		if d := max(g1, g2) - min(g1, g2); d>>8 > 6 {
			t.Errorf("%v: green off by %d", p, d>>8)
		}
	}

	// A page that is far too small is not saved.
	pages[0].num, pages[0].size = "0003", size.Add(image.Pt(200, 0))
	if err := fetchImages(f, pages, dir); err == nil {
		t.Error("a page with a strip missing was saved")
	}

	// A refusal stops the run at once, and leaves no file.
	asked = nil
	pages[0].num, pages[0].service = "0002", srv.URL+"/no"
	err = fetchImages(f, pages, dir)
	if err == nil || !strings.Contains(err.Error(), "HTTP 403") {
		t.Errorf("got %v, want HTTP 403", err)
	}
	if left, _ := os.ReadDir(filepath.Join(dir, "img")); len(left) != 1 ||
		len(asked) != 1 {
		t.Errorf("%d files, asked %v", len(left), asked)
	}
}

func TestGluedDash(t *testing.T) {
	for in, want := range map[string]string{
		"-Kom inn, sa ho.":      "– Kom inn, sa ho.",
		"–Åleine?":              "– Åleine?",
		"- Kom inn, sa ho.":     "- Kom inn, sa ho.",
		"båt-turen var i går -": "båt-turen var i går -",
	} {
		got := clean([]row{{0.1, 0.4, 0.42, 0.02, in}}, 0.08)
		if len(got) != 1 || got[0].text != want {
			t.Errorf("%q: got %+v", in, got)
		}
	}
}

// A page of short speeches: more long lines are indented than not.
func TestSpeechesKeepTheirLines(t *testing.T) {
	long := "- Det var no eit langt svar på eit stutt spørsmål, sa ho"
	at := func(x, top float64, s string) row {
		return row{x, top, top + 0.02, 0.02, s}
	}
	rows := []row{at(0.30, 0.05, "1"), at(0.13, 0.10, long), at(0.10, 0.13, "og sette seg."),
		at(0.13, 0.16, "- Ja."), at(0.13, 0.19, long),
		at(0.10, 0.22, "att."), at(0.13, 0.25, long),
		at(0.13, 0.28, "- Nei."), at(0.10, 0.31, "- Jau?")}
	got := assemble(map[string][]row{"a": rows}, []string{"a"}, nil,
		&joiner{}, layout{0.1, 1.2})
	said := "–" + long[1:]
	want := strings.Join([]string{"## 1", said + " og sette seg.",
		"– Ja.", said + " att.", said, "– Nei.", "– Jau?"}, "\n\n")
	if strings.TrimSpace(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestReplaceWordOnce(t *testing.T) {
	got, n := replaceWord("Ja ja. ja ja jau", "ja", "– ja")
	if want := "Ja – ja. – ja – ja jau"; got != want || n != 3 {
		t.Errorf("got %q, %d times", got, n)
	}
}

// The title of a part stands over its first chapter, in the same file.
func TestPartTitlesHaveNoFile(t *testing.T) {
	if _, err := exec.LookPath("pandoc"); err != nil {
		t.Skip("no pandoc")
	}
	o := nbOptions{slug: "steinbrua", shelf: t.TempDir(),
		lang: languages["nn"]}
	text := "---\ntitle: Steinbrua\n---\n\n# Den gamle brua\n\n## 1\n\n" +
		"[s. 5] Det regnet lenge.\n\n## 2\n\nSo kom sola.\n\n" +
		"# Det nye huset\n\n## 1\n\nHuset stod der.\n"
	if err := os.WriteFile(o.book(), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	var pic bytes.Buffer
	err := jpeg.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 200, 300)),
		nil)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(o.shelfFile(".jpg"), pic.Bytes(), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeEpub(o); err != nil {
		t.Fatal(err)
	}
	names, files, err := readZip(o.shelfFile(".epub"))
	if err != nil {
		t.Fatal(err)
	}
	if names[0] != "mimetype" {
		t.Errorf("the first file is %s", names[0])
	}
	var got []string
	heads := regexp.MustCompile("<h[12][^>]*>([^<]*)</h[12]>")
	for _, name := range names {
		if !chapterFile.MatchString(name) {
			continue
		}
		var h []string
		for _, m := range heads.FindAllStringSubmatch(files[name], -1) {
			h = append(h, m[1])
		}
		got = append(got, strings.Join(h, "+"))
	}
	if s := strings.Join(got, "|"); s !=
		"Den gamle brua+1|2|Det nye huset+1" {
		t.Errorf("chapters: %s", s)
	}
	opf := files["EPUB/content.opf"]
	if !strings.Contains(opf, "cover-image") {
		t.Errorf("no cover in\n%s", opf)
	}
	all := opf + files["EPUB/nav.xhtml"] + files["EPUB/toc.ncx"]
	for _, m := range regexp.MustCompile(`(text/ch\d+\.xhtml)`).
		FindAllString(all, -1) {
		if files["EPUB/"+m] == "" {
			t.Errorf("a link to %s, which is not there", m)
		}
	}
	if n := strings.Count(opf, "<itemref idref=\"ch"); n != 3 {
		t.Errorf("%d chapters in the spine", n)
	}
}

// A tilted page: the margin drifts further than an indent, and the text
// is still two paragraphs.
func TestStraighten(t *testing.T) {
	rows := page(0.1, prose(30)...)
	rows[12].x += 0.035
	for i := range rows {
		rows[i].x += 0.08 * rows[i].top
	}
	rows = straighten(rows)
	margin, _ := measure(rows)
	for i, r := range rows {
		if in := r.x-margin > 0.02; in != (i == 12) {
			t.Errorf("line %d: indented is %v", i, in)
		}
	}
	flat := page(0.1, prose(30)...)
	for i, r := range straighten(flat) {
		if r != flat[i] {
			t.Fatalf("line %d of a straight page moved", i)
		}
	}
}
