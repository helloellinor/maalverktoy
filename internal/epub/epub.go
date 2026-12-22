// Package epub les EPUB-bøker (2 og 3) til kapittel med rein, flat
// sats: kvar blokk (avsnitt, overskrift, line i eit dikt) vert eit
// barn av arket, so rifta i lesaren kann skjera under ei line.
//
// Berre tekst og enkel utheving vert med. Bilete, lenkjor, stilark og
// klassar fell burt; dei høyrer til forlaget si sats, ikkje til boki.
package epub

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"html/template"
	"io"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Bok er ei EPUB-bok.
type Bok struct {
	Id        string // filnamnet utan .epub
	Tittel    string
	Forfattar string
	Maal      string // dc:language, t.d. «nn», «nb», «no»
	Kapittel  []Kapittel
}

// Kapittel er eitt dokument i lesestigen (spine).
type Kapittel struct {
	Tittel string
	Sats   template.HTML // blokkene, kvar med class="tekst"
	Tekst  string        // rein tekst, til kort og ordtilfang
	// Blokker er same satsen som data, til lesarar som set teksten
	// sjølve (Svar paa telefonen, SPEC.md).
	Blokker []Blokk
}

// Blokk er eitt avsnitt, ei overskrift eller eit skilje (hr).
type Blokk struct {
	Slag   string // p, h2, h3, hr
	Vers   bool
	Strofe bool // fyrste lina i ei ny strofe
	Inn    bool // i eit sitat
	Bitar  []Bit
}

// Bit er ein bit tekst med eller utan utheving.
type Bit struct {
	Tekst  string
	Uthevd bool
}

// LesMappe les alle .epub-filene i mappa, sortert etter forfattar og
// tittel. Ei fil som ikkje lèt seg lesa, vert hoppa yver med ein feil.
func LesMappe(mappe string) ([]*Bok, []error) {
	filer, err := filepath.Glob(filepath.Join(mappe, "*.epub"))
	if err != nil {
		return nil, []error{err}
	}
	var bøker []*Bok
	var feil []error
	for _, f := range filer {
		b, err := Les(f)
		if err != nil {
			namn := filepath.Base(f)
			feil = append(feil, fmt.Errorf("%s: %w", namn, err))
			continue
		}
		bøker = append(bøker, b)
	}
	sort.SliceStable(bøker, func(i, j int) bool {
		a, b := bøker[i], bøker[j]
		if a.Forfattar != b.Forfattar {
			return a.Forfattar < b.Forfattar
		}
		return a.Tittel < b.Tittel
	})
	return bøker, feil
}

// lesar les ei fil i arkivet.
type lesar func(namn string) ([]byte, error)

// Les les éi EPUB-fil.
func Les(sti string) (*Bok, error) {
	z, err := zip.OpenReader(sti)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	filer := map[string]*zip.File{}
	for _, f := range z.File {
		filer[f.Name] = f
	}
	les := func(namn string) ([]byte, error) {
		f, ok := filer[namn]
		if !ok {
			return nil, fmt.Errorf("manglar %s", namn)
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(r)
	}

	opfSti, err := rotfil(les)
	if err != nil {
		return nil, err
	}
	raatt, err := les(opfSti)
	if err != nil {
		return nil, err
	}
	var p pakke
	if err := xml.Unmarshal(raatt, &p); err != nil {
		return nil, fmt.Errorf("%s: %w", opfSti, err)
	}
	mappe := path.Dir(opfSti)

	b := &Bok{
		Id:        strings.TrimSuffix(filepath.Base(sti), ".epub"),
		Tittel:    rein(fyrst(p.Meta.Tittel)),
		Forfattar: rein(fyrst(p.Meta.Forfattar)),
		Maal:      strings.ToLower(rein(fyrst(p.Meta.Maal))),
	}
	if b.Tittel == "" {
		b.Tittel = b.Id
	}

	post := map[string]element{}
	for _, e := range p.Manifest {
		post[e.Id] = e
	}
	titlar := navTitlar(p, mappe, les)
	if len(titlar) == 0 {
		titlar = ncxTitlar(p, post, mappe, les)
	}

	for _, ref := range p.Spine.Ref {
		if ref.Linear == "no" {
			continue
		}
		e, ok := post[ref.IdRef]
		if !ok || !strings.Contains(e.Type, "html") {
			continue
		}
		namn := fullSti(mappe, e.Href)
		raatt, err := les(namn)
		if err != nil {
			continue
		}
		k := kapittel(raatt)
		if k.Tekst == "" {
			continue // umslag og bilete-sider
		}
		if t := titlar[namn]; t != "" {
			k.Tittel = t
		}
		if k.Tittel == "" {
			k.Tittel = stutt(rein(k.Tekst), 40)
		}
		b.Kapittel = append(b.Kapittel, k)
	}
	if len(b.Kapittel) == 0 {
		return nil, fmt.Errorf("ingen tekst i lesestigen")
	}
	return b, nil
}

// fullSti gjer ein href relativ til mappa om til ein sti i arkivet.
func fullSti(mappe, href string) string {
	if i := strings.IndexByte(href, '#'); i >= 0 {
		href = href[:i]
	}
	href = strings.ReplaceAll(href, "%20", " ")
	return path.Clean(path.Join(mappe, href))
}

func fyrst(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

func rein(s string) string { return strings.Join(strings.Fields(s), " ") }

func stutt(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	t := string(r[:n])
	if i := strings.LastIndex(t, " "); i > n/2 {
		t = t[:i]
	}
	return t + " …"
}

// ---- Pakka (OPF) ----------------------------------------------------

type pakke struct {
	Meta struct {
		Tittel    []string `xml:"title"`
		Forfattar []string `xml:"creator"`
		Maal      []string `xml:"language"`
	} `xml:"metadata"`
	Manifest []element `xml:"manifest>item"`
	Spine    struct {
		Toc string `xml:"toc,attr"`
		Ref []struct {
			IdRef  string `xml:"idref,attr"`
			Linear string `xml:"linear,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

type element struct {
	Id    string `xml:"id,attr"`
	Href  string `xml:"href,attr"`
	Type  string `xml:"media-type,attr"`
	Eigen string `xml:"properties,attr"`
}

func rotfil(les lesar) (string, error) {
	raatt, err := les("META-INF/container.xml")
	if err != nil {
		return "", err
	}
	var c struct {
		Rot []struct {
			Sti string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := xml.Unmarshal(raatt, &c); err != nil || len(c.Rot) == 0 {
		return "", fmt.Errorf("container.xml: ingen rootfile")
	}
	return c.Rot[0].Sti, nil
}

// titlar gjev tittelen for kvar fil; den fyrste som peikar dit, gjeld.
type titlar map[string]string

func (t titlar) set(sti, tittel string) {
	tittel = rein(tittel)
	if tittel == "" {
		return
	}
	if _, ok := t[sti]; !ok {
		t[sti] = tittel
	}
}

// navTitlar les innhaldslista i nav-dokumentet (EPUB 3).
func navTitlar(p pakke, mappe string, les lesar) titlar {
	ut := titlar{}
	for _, e := range p.Manifest {
		if !strings.Contains(" "+e.Eigen+" ", " nav ") {
			continue
		}
		sti := fullSti(mappe, e.Href)
		raatt, err := les(sti)
		if err != nil {
			return ut
		}
		rot, err := html.Parse(strings.NewReader(string(raatt)))
		if err != nil {
			return ut
		}
		navLenkjor(rot, false, path.Dir(sti), ut)
	}
	return ut
}

func navLenkjor(n *html.Node, iToc bool, mappe string, ut titlar) {
	if n.Type == html.ElementNode && n.DataAtom == atom.Nav {
		t := attr(n, "type")
		iToc = t == "" || strings.Contains(t, "toc")
	}
	erLenkje := n.Type == html.ElementNode && n.DataAtom == atom.A
	if iToc && erLenkje && attr(n, "href") != "" {
		ut.set(fullSti(mappe, attr(n, "href")), tekstAv(n))
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		navLenkjor(c, iToc, mappe, ut)
	}
}

type navPunkt struct {
	Merke   string `xml:"navLabel>text"`
	Innhald struct {
		Src string `xml:"src,attr"`
	} `xml:"content"`
	Under []navPunkt `xml:"navPoint"`
}

// ncxTitlar les toc.ncx (EPUB 2).
func ncxTitlar(p pakke, post map[string]element, mappe string,
	les lesar) titlar {
	ut := titlar{}
	e, ok := post[p.Spine.Toc]
	if !ok {
		return ut
	}
	sti := fullSti(mappe, e.Href)
	raatt, err := les(sti)
	if err != nil {
		return ut
	}
	var ncx struct {
		Punkt []navPunkt `xml:"navMap>navPoint"`
	}
	if xml.Unmarshal(raatt, &ncx) != nil {
		return ut
	}
	var gaa func([]navPunkt)
	gaa = func(pp []navPunkt) {
		for _, np := range pp {
			ut.set(fullSti(path.Dir(sti), np.Innhald.Src), np.Merke)
			gaa(np.Under)
		}
	}
	gaa(ncx.Punkt)
	return ut
}

// attr gjev verdien av attributten namn, same kva namnerom han har
// (epub:type kjem som Key «type» med Namespace «epub»).
func attr(n *html.Node, namn string) string {
	for _, a := range n.Attr {
		if a.Key == namn {
			return a.Val
		}
	}
	return ""
}

func tekstAv(n *html.Node) string {
	var b strings.Builder
	var gaa func(*html.Node)
	gaa = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			gaa(c)
		}
	}
	gaa(n)
	return rein(b.String())
}
