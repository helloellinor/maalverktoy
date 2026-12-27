// Package epub les EPUB-bøker (2 og 3) til kapittel med rein, flat
// sats: kvar blokk (avsnitt, overskrift, line i eit dikt) vert eit
// barn av arket, so rifta i lesaren kann skjera under ei line.
//
// Tekst, enkel utheving, bilete, tabellar og notar vert med. Lenkjor,
// stilark og klassar fell burt; dei høyrer til forlaget si sats.
package epub

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"aasen/internal/bok"
)

// Versjon er kva utgaava av tolken dette er. Han skal aukast naar same
// fili gjev ei onnor bok enn fyrr, so det som er gøymt um boki
// (cmd/tenar/catalog.go), vert reikna ut paa nytt. Det same gjeld naar
// yverskriftene vert laga annleis (internal/bok/labels.go og opening.go):
// telefonen hentar ikkje boki paa nytt fyrr merket hennar er nytt.
const Versjon = 19

// Bok er ei EPUB-bok, eller ei bok i Markdown (md.go).
type Bok struct {
	Id          string // filnamnet utan .epub
	Tittel      string
	Undertittel string // «roman»
	Original    string // tittelen paa grunnmaalet (original.go)
	Forfattar   string
	Aar         string       // aaret verket vart skrive, um me veit det
	Utgjeven    string       // aaret denne utgaava kom, etter fili sjølv
	Utgjeving   string       // «Oslo: Gyldendal, 1957»
	Kjelde      string       // adressa skanningi er henta fraa
	Maal        string       // dc:language, t.d. «nn», «nb», «no»
	Sider       int          // siste prenta sida, um sidone er merkte
	Cover       *bok.Picture // umslaget (cover.go), eller nil
	Trimmed     bool         // umslaget hev ei rand som ikkje skal synast
	Kapittel    []Kapittel
}

// Kapittel er eitt dokument i lesestigen (spine).
type Kapittel struct {
	Tittel string
	Bolk   string // bolken i boki: «I. Siss og Unn»
	// PartPage: sida hev berre namnet paa bolken.
	PartPage bool
	Side     int          // prenta sida kapitlet byrjar paa, eller 0
	Blokker  []*bok.Blokk // teksten; Sats teiknar honom
	Tekst    string       // rein tekst, til kort og ordtilfang
	// Bitar er kapitlet i strofepar naar det er tvimaalt, elles nil.
	Bitar []Bit
	Maal  [2]string // maalet paa kvar sida av pari
	Cover bool      // kapitlet er umslaget og ikkje noko anna
	// Rights: fili kallar det sida med rettane (rights.go).
	Rights bool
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
	ark := nyttArkiv(&z.Reader)
	les := ark.les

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
		Utgjeven:  p.aar(),
	}
	if b.Tittel == "" {
		b.Tittel = b.Id
	}

	post := map[string]element{}
	for _, e := range p.Manifest {
		post[e.Id] = e
	}
	titlar := navTitlar(p, mappe, les)
	ncx, heiter := ncxTitlar(p, post, mappe, les)
	if len(titlar) == 0 {
		titlar = ncx
	}
	if umbytt(b.Tittel, b.Forfattar, heiter) {
		b.Tittel, b.Forfattar = b.Forfattar, b.Tittel
	}

	var dok []*dokument
	for _, ref := range p.Spine.Ref {
		e, ok := post[ref.IdRef]
		if !ok || !strings.Contains(e.Type, "html") {
			continue
		}
		namn := fullSti(mappe, e.Href)
		raatt, err := les(namn)
		if err != nil {
			continue
		}
		rot, err := lesXhtml(raatt)
		if err != nil {
			continue
		}
		d := &dokument{namn: namn, body: finn(rot, atom.Body),
			utanfor: ref.Linear == "no",
			merkt:   bytes.HasPrefix(raatt, bom)}
		if t := finn(rot, atom.Title); t != nil {
			d.tittel = rein(tekstAv(t))
		}
		dok = append(dok, d)
	}

	b.Cover = p.cover(ark, mappe)
	notar := finnNotar(dok)
	var named []bool // kapitlet hev namn i innhaldslista
	var files []string
	for i, d := range dok {
		if d.utanfor {
			continue // notone der er sette attmed teksten
		}
		var her []*note
		for _, o := range notar.rekkja {
			if o.heim == i {
				her = append(her, o)
			}
		}
		namn := d.namn
		s := &setjar{ark: ark, namn: namn, notar: notar}
		k := s.kapittel(d.body, her)
		// Ei sida med merket U+FEFF hev alltid vore eit kapittel, for
		// tittelen stod som tekst paa henne. Ho held fram med det, so
		// nummeri paa dei andre stend, og lenkjone med deim.
		if k.Tekst == "" && !(d.merkt && len(k.Blokker) > 0) {
			// Ei sida med berre bilete høyrer til kapitlet fyre.
			// Umslaget hev ikkje noko fyre seg, og er ikkje eit
			// kapittel.
			if n := len(b.Kapittel); n > 0 {
				b.Kapittel[n-1].leggBilete(k.Blokker)
			} else if b.Cover == nil {
				b.Cover = fyrstebilete(k.Blokker)
			}
			continue
		}
		if t := titlar[namn]; t != "" {
			k.Tittel = t
		}
		if k.Tittel == "" {
			k.Tittel = stutt(rein(k.Tekst), 40)
		}
		if k.Tittel == "" {
			k.Tittel = d.tittel
		}
		if len(b.Kapittel) == 0 {
			if b.Cover == nil && k.Tekst == "" {
				b.Cover = fyrstebilete(k.Blokker)
			} else if b.Cover == nil {
				b.Cover = framside(k.Blokker)
			}
			k.Cover = k.erCover(b.Cover)
		}
		k.Rights = saysRights(d, k.Tittel)
		b.Kapittel = append(b.Kapittel, k)
		files = append(files, namn)
		named = append(named, titlar[namn] != "")
	}
	if len(b.Kapittel) == 0 {
		return nil, fmt.Errorf("ingen tekst i lesestigen")
	}
	b.Original = original(b.Kapittel)
	b.setParts(contentsParts(p, mappe, les), files)
	b.setPartPages(listedUnder(p, post, mappe, les), files)
	b.tidy(ark, named)
	return b, nil
}

// leggBilete set bilete sist i kapitlet, men fyre notone.
func (k *Kapittel) leggBilete(bb []*bok.Blokk) {
	if len(bb) == 0 {
		return
	}
	i := len(k.Blokker)
	for i > 0 && k.Blokker[i-1].Slag == bok.Note {
		i--
	}
	k.Blokker = slices.Insert(k.Blokker, i, bb...)
	if k.Bitar != nil {
		k.Bitar = append(k.Bitar, Bit{Blokker: bb})
	}
}

// umbytt segjer um tittel og forfattar hev bytt plass i fili. Prova er
// innhaldslista: ho ber tittelen paa boki, og er det den som stend som
// forfattar, er det klaart. Elles rører me ingen ting; det lyt gjerast
// for hand (Rettetavla).
func umbytt(tittel, forf, heiter string) bool {
	h := samannamn(heiter)
	return h != "" && h == samannamn(forf) && h != samannamn(tittel)
}

func samannamn(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s),
		func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		}), " ")
}

// fullSti gjer ein href relativ til mappa om til ein sti i arkivet.
func fullSti(mappe, href string) string {
	if i := strings.IndexByte(href, '#'); i >= 0 {
		href = href[:i]
	}
	if s, err := url.PathUnescape(href); err == nil {
		href = s
	}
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
		Dato      []struct {
			Hending string `xml:"event,attr"`
			Dato    string `xml:",chardata"`
		} `xml:"date"`
		Meta []struct {
			Namn    string `xml:"name,attr"`
			Innhald string `xml:"content,attr"`
		} `xml:"meta"`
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

// aar er aaret utgaava kom: datoen merkt «publication», elles den fyrste.
// EPUB 2 fører gjerne òg naar fili sist vart endra; det er eit anna aar.
func (p pakke) aar() string {
	ut := ""
	for _, d := range p.Meta.Dato {
		t := strings.TrimSpace(d.Dato)
		if len(t) < 4 || d.Hending == "modification" {
			continue
		}
		if ut == "" || d.Hending == "publication" {
			ut = t[:4]
		}
	}
	return ut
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
		rot, err := lesXhtml(raatt)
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

// ncxTitlar les toc.ncx (EPUB 2): titlane, og kva ho kallar boki.
func ncxTitlar(p pakke, post map[string]element, mappe string,
	les lesar) (titlar, string) {
	ut := titlar{}
	e, ok := post[p.Spine.Toc]
	if !ok {
		return ut, ""
	}
	sti := fullSti(mappe, e.Href)
	raatt, err := les(sti)
	if err != nil {
		return ut, ""
	}
	var ncx struct {
		Tittel string     `xml:"docTitle>text"`
		Punkt  []navPunkt `xml:"navMap>navPoint"`
	}
	if xml.Unmarshal(raatt, &ncx) != nil {
		return ut, ""
	}
	var gaa func([]navPunkt)
	gaa = func(pp []navPunkt) {
		for _, np := range pp {
			ut.set(fullSti(path.Dir(sti), np.Innhald.Src), np.Merke)
			gaa(np.Under)
		}
	}
	gaa(ncx.Punkt)
	return ut, ncx.Tittel
}

// attr gjev verdien av attributten namn, same kva namnerom han har:
// «type» finn òg epub:type, og «href» finn xlink:href i ein svg.
func attr(n *html.Node, namn string) string {
	for _, a := range n.Attr {
		if a.Key == namn || strings.HasSuffix(a.Key, ":"+namn) {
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
