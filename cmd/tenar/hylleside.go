package main

// Biblioteksida: bokskaapet, med eit register attmed. Eitt av fire ord
// (samling, forfattar, tid, maal) segjer kva hyllor bøkene stend paa.
// Alt valet stend i adressa (/?by=…&vis=…&q=…), so kvar vising er ei
// vanleg lenkje, og attende-knappen verkar. hylla.js byter berre ut
// sida mjukare enn nettlesaren gjer.

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// hylleval er det lesaren hev valt.
type hylleval struct {
	By    string // kva hyllone er: ei av arrangements
	Shelf string // berre denne hylla; gjeld i lista
	Q     string
	Sort  string // rekkjefylgja i lista
	Vis   string
	Snu   bool
}

// arrangements er dei fire maatane bøkene kann vera ordna paa.
var arrangements = [][2]string{{"Samling", etterSamling},
	{"Forfattar", etterForfattar}, {"Tid", etterAar},
	{"Mål", byLanguage}}

func validBy(s string) bool {
	return slices.ContainsFunc(arrangements,
		func(a [2]string) bool { return a[1] == s })
}

// Visingane: ryggjer med éi bok framme paa kvar hylle, alle umslagi, og
// lista.
const (
	visHylle  = "hylle"
	visCovers = "covers"
	visListe  = "liste"
)

func gildVis(s string) bool {
	return s == visHylle || s == visCovers || s == visListe
}

func gildSort(s string) bool {
	switch s {
	case etterSamling, etterForfattar, etterTittel, etterAar,
		etterLengd, etterLesen:
		return true
	}
	return false
}

// lesHylleval tek valet or adressa. Det som ikkje stend der, er som
// lesaren hadde det sist.
func (b *Bibliotek) lesHylleval(q url.Values) hylleval {
	v := hylleval{By: q.Get("by"), Shelf: q.Get("shelf"),
		Q: strings.TrimSpace(q.Get("q")), Sort: q.Get("sort"),
		Snu: q.Get("snu") == "1", Vis: q.Get("vis")}
	b.plass.Lock()
	defer b.plass.Unlock()
	for _, c := range []struct {
		val         *string
		sist, elles string
		gild        func(string) bool
	}{{&v.By, b.plass.By, etterSamling, validBy},
		{&v.Sort, b.plass.Sort, etterSamling, gildSort},
		{&v.Vis, b.plass.Vis, visHylle, gildVis}} {
		if !c.gild(*c.val) {
			*c.val = c.sist
		}
		if !c.gild(*c.val) {
			*c.val = c.elles
		}
	}
	if !v.Liste() {
		v.Shelf, v.Snu = "", false
	}
	return v
}

func (v hylleval) Liste() bool { return v.Vis == visListe }

func (v hylleval) adresse() string {
	q := url.Values{"by": {v.By}, "sort": {v.Sort}, "vis": {v.Vis}}
	if v.Shelf != "" {
		q.Set("shelf", v.Shelf)
	}
	if v.Q != "" {
		q.Set("q", v.Q)
	}
	if v.Snu {
		q.Set("snu", "1")
	}
	return "/?" + q.Encode()
}

// Alt er lenkja attende til alle bøkene, i same visingi.
func (v hylleval) Alt() string {
	v.Shelf, v.Q = "", ""
	return v.adresse()
}

// hyllelenkje er noko ein kann velja: ei hylle i registeret, eit av dei
// fire ordi, ei rekkjefylgja, ei vising.
type hyllelenkje struct {
	Namn, Lenkja string
	Verdi        string // det som vert hugsa, t.d. «aar»
	Tal          int
	Vald, Snudd  bool
}

// hyllerad er ei bok paa hylla eller i lista.
type hyllerad struct {
	*hyllebok
	Lesi  *hyllebok // versjonen lesaren sist valde eller las, eller nil
	Stad  *lesestad
	Treff string // det leitingi fann inne i boki
	Rygg  rygg
	Read  readable // read.go
	// Framme: framsida er vend ut (front.go).
	Framme bool
}

// Lenkja gjeng til versjonen lesaren valde eller er i, elles til hovudversjonen.
func (r *hyllerad) Lenkja() string {
	return r.Vist().Lenkja
}

// Prosent er rekna i den versjonen staden høyrer til.
func (r *hyllerad) Prosent(s *lesestad) int {
	if r.Lesi == nil {
		return 0
	}
	return r.Lesi.Prosent(s)
}

// hyllegruppe er ei hylle i skaapet. Id er ankeret registeret peikar til.
type hyllegruppe struct {
	Id, Namn string
	Bøker    []*hyllerad
}

type hylleside struct {
	Val      hylleval
	Account  string
	Forfalne int
	Siste    []sistlese
	Home     []*hyllebok   // homeSpines
	By       []hyllelenkje // dei fire ordi
	Index    []hyllelenkje // hyllone
	Shelf    *hyllelenkje  // hylla lista er stytt til; trykk syner alt
	Visingar []hyllelenkje
	Sort     []hyllelenkje
	Grupper  []hyllegruppe // skaapet; tomt i lista
	Bøker    []*hyllerad   // lista
	Tal      int
	Alle     int
	Articles bool // there is a reading list
	Marks    bool // there is something on the page with the marks
	// Inflection is the sheet with the forms to choose among.
	Inflection []inflectionSheet
}

func (b *Bibliotek) hylleside(v hylleval) hylleside {
	h := b.hylla()
	side := hylleside{Val: v, Account: b.account,
		Forfalne: b.kort.forfalne(), Siste: b.sisteBøker(3),
		Home: b.homeSpines(), Alle: len(h.verk),
		Articles:   b.articles != nil,
		Marks:      b.hasMarks() || b.isOwner() && b.excerpts.any(),
		Inflection: b.inflectionSheets()}
	read := b.readMarks()
	var funne []*hyllerad
	for _, bk := range h.verk {
		if t, ok := bk.finn(v.Q); ok {
			r := &hyllerad{hyllebok: bk, Treff: t,
				Read: read.of(bk)}
			r.Lesi, r.Stad = b.sistLesi(bk)
			funne = append(funne, r)
		}
	}
	skaap := shelves(funne, v.By)
	for _, g := range skaap {
		l := hyllelenkje{Namn: g.Namn, Lenkja: "#" + g.Id,
			Tal: len(g.Bøker)}
		if v.Liste() {
			ny := v
			ny.Shelf = g.Namn
			if l.Vald = v.Shelf == g.Namn; l.Vald {
				ny.Shelf = "" // ein gong til: alle
			}
			l.Lenkja = ny.adresse()
		}
		side.Index = append(side.Index, l)
	}
	if v.Liste() {
		side.Bøker = funne
		if v.Shelf != "" {
			ny := v
			ny.Shelf = ""
			side.Shelf = &hyllelenkje{Namn: v.Shelf,
				Lenkja: ny.adresse()}
			side.Bøker = nil
			for _, g := range skaap {
				if g.Namn == v.Shelf {
					side.Bøker = g.Bøker
				}
			}
		}
		sorter(side.Bøker, v.Sort, v.Snu)
		side.Tal = len(side.Bøker)
	} else {
		side.Grupper, side.Tal = skaap, len(funne)
		for i := range skaap {
			skaap[i].set(v.Vis)
		}
	}

	for _, a := range arrangements {
		ny := v
		ny.By, ny.Shelf = a[1], ""
		side.By = append(side.By, hyllelenkje{Namn: a[0],
			Verdi: a[1], Lenkja: ny.adresse(), Vald: v.By == a[1]})
	}
	for _, l := range [][2]string{{"Hylle", visHylle},
		{"Omslag", visCovers}, {"Liste", visListe}} {
		ny := v
		ny.Vis = l[1]
		if !ny.Liste() {
			ny.Shelf, ny.Snu = "", false
		}
		side.Visingar = append(side.Visingar, hyllelenkje{
			Namn: l[0], Verdi: l[1], Lenkja: ny.adresse(),
			Vald: v.Vis == l[1]})
	}
	for _, l := range [][2]string{{"Samling", etterSamling},
		{"Forfattar", etterForfattar},
		{"Tittel", etterTittel}, {"År", etterAar},
		{"Lengd", etterLengd}, {"Sist lese", etterLesen}} {
		ny := v
		ny.Sort = l[1]
		ny.Snu = v.Sort == l[1] && !v.Snu // ein gong til: snu
		side.Sort = append(side.Sort, hyllelenkje{Namn: l[0],
			Verdi: l[1], Lenkja: ny.adresse(),
			Vald: v.Sort == l[1], Snudd: v.Sort == l[1] && v.Snu})
	}
	return side
}

// Rekkja gjev lenkja for ei rekkjefylgja, til overskriftene i lista.
func (s hylleside) Rekkja(verdi string) hyllelenkje {
	for _, l := range s.Sort {
		if l.Verdi == verdi {
			return l
		}
	}
	return hyllelenkje{}
}

const andreForfattarar = "Andre forfattarar"

// letterShelves er kor alfabetet er delt. Tri einslege bøker fyller ikkje
// ei hylle, so forfattarane stend i lag, som paa eit bibliotek.
var letterShelves = strings.Fields("a–b c–d e–g h i–j k–l m–n o–p q–r " +
	"s t–v w–å")

// letterShelf er hylla etternamnet stend paa. Bøker utan forfattar, og
// namn i andre alfabet, stend for seg.
func letterShelf(namn string) string {
	nykel := []rune(leiteform(namnenykel(namn)))
	if len(nykel) == 0 || nykel[0] < 'a' || nykel[0] > '}' {
		return andreForfattarar
	}
	hylle := ""
	for _, s := range letterShelves {
		if nykel[0] >= []rune(s)[0] {
			hylle = s
		}
	}
	return strings.ToUpper(hylle)
}

// shelfNames er hyllone boki stend paa. Ei bok paa tvo maal stend paa
// baae.
func (bk *hyllebok) shelfNames(by string) []string {
	switch by {
	case etterForfattar:
		return []string{letterShelf(bk.Forfattar)}
	case etterAar:
		return []string{bk.tidAv()}
	case byLanguage:
		return bk.Maal
	}
	return []string{bk.Samling}
}

// shelves set bøkene paa hyllone. Kvar hylle hev sine eigne rader, for
// den same boki kann standa ulikt paa tvo av deim.
func shelves(r []*hyllerad, by string) []hyllegruppe {
	r = slices.Clone(r)
	sorter(r, by, false)
	var ut []hyllegruppe
	for _, b := range r {
		for _, n := range b.shelfNames(by) {
			i := slices.IndexFunc(ut, func(g hyllegruppe) bool {
				return g.Namn == n
			})
			if i < 0 {
				i = len(ut)
				ut = append(ut, hyllegruppe{Namn: n})
			}
			rad := *b
			ut[i].Bøker = append(ut[i].Bøker, &rad)
		}
	}
	// Sorteringi hev alt sett dei andre hyllone rett.
	slices.SortStableFunc(ut, func(a, b hyllegruppe) int {
		if by == byLanguage {
			return strings.Compare(sortnykel(a.Namn),
				sortnykel(b.Namn))
		}
		sist := func(g hyllegruppe) int {
			if g.Namn == andreForfattarar {
				return 1
			}
			return 0
		}
		return sist(a) - sist(b)
	})
	for i := range ut {
		ut[i].Id = "shelf-" + strconv.Itoa(i+1)
	}
	return ut
}

// set gjer bøkene ferdige til skaapet: ryggjer med éi bok framme, eller
// alle umslagi.
func (g *hyllegruppe) set(vis string) {
	for _, b := range g.Bøker {
		b.Rygg = b.Spine()
		b.Framme = vis == visCovers
	}
	if vis == visHylle {
		g.opna()
	}
}

func (b *Bibliotek) hylleruter(mux *http.ServeMux,
	vis func(http.ResponseWriter, string, any)) {
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter,
		r *http.Request) {
		vis(w, "bibliotek.html",
			b.hylleside(b.lesHylleval(r.URL.Query())))
	})
	b.plassruter(mux)
}
