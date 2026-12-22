package main

// Biblioteksida: bøkene paa hylla eller i ei liste, med spaltor til aa
// bla seg fram i, eit leitefelt og ei rekkjefylgja. Alt valet stend i
// adressa (/?forfattar=…&slag=…&q=…), so kvar vising er ei vanleg
// lenkje, og attende-knappen verkar. hylla.js byter berre ut sida
// mjukare enn nettlesaren gjer.

import (
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// hylleval er det lesaren hev valt.
type hylleval struct {
	Forfattar, Slag, Tid, Maal string
	Q                          string
	Sort                       string
	Snu, Liste                 bool
}

func gildSort(s string) bool {
	switch s {
	case etterForfattar, etterTittel, etterAar, etterLengd, etterLesen:
		return true
	}
	return false
}

// lesHylleval tek valet or adressa. Vising og rekkjefylgja som ikkje
// stend der, er dei lesaren hadde sist.
func (b *Bibliotek) lesHylleval(q url.Values) hylleval {
	v := hylleval{Forfattar: q.Get("forfattar"), Slag: q.Get("slag"),
		Tid: q.Get("tid"), Maal: q.Get("maal"),
		Q: strings.TrimSpace(q.Get("q")), Sort: q.Get("sort"),
		Snu: q.Get("snu") == "1", Liste: q.Get("vis") == "liste"}
	b.plass.Lock()
	defer b.plass.Unlock()
	if !gildSort(v.Sort) {
		v.Sort = b.plass.Sort
	}
	if !gildSort(v.Sort) {
		v.Sort = etterForfattar
	}
	if q.Get("vis") == "" {
		v.Liste = b.plass.Liste
	}
	return v
}

// Vis er namnet paa visingi i adressa.
func (v hylleval) Vis() string {
	if v.Liste {
		return "liste"
	}
	return "hylle"
}

func (v hylleval) adresse() string {
	q := url.Values{}
	for n, s := range map[string]string{"forfattar": v.Forfattar,
		"slag": v.Slag, "tid": v.Tid, "maal": v.Maal, "q": v.Q} {
		if s != "" {
			q.Set(n, s)
		}
	}
	q.Set("sort", v.Sort)
	q.Set("vis", v.Vis())
	if v.Snu {
		q.Set("snu", "1")
	}
	return veg("/") + "?" + q.Encode()
}

// Tom segjer um ingenting er valt burt.
func (v hylleval) Tom() bool {
	return v.Forfattar+v.Slag+v.Tid+v.Maal+v.Q == ""
}

// Alt er lenkja attende til alle bøkene, i same visingi.
func (v hylleval) Alt() string {
	return hylleval{Sort: v.Sort, Snu: v.Snu, Liste: v.Liste}.adresse()
}

// spaltor er det ein kann bla i. Verdi gjev det ei bok hev i spalta, og
// felt er plassen i valet.
var spaltor = []struct {
	Namn  string
	param string
	verdi func(*hyllebok) []string
	felt  func(*hylleval) *string
}{
	{"Forfattar", "forfattar",
		func(b *hyllebok) []string { return []string{b.Forfattar} },
		func(v *hylleval) *string { return &v.Forfattar }},
	{"Slag", "slag",
		func(b *hyllebok) []string { return []string{b.Slag} },
		func(v *hylleval) *string { return &v.Slag }},
	{"Tid", "tid",
		(*hyllebok).tider,
		func(v *hylleval) *string { return &v.Tid }},
	{"Mål", "maal",
		func(b *hyllebok) []string { return b.Maal },
		func(v *hylleval) *string { return &v.Maal }},
}

// hyllelenkje er noko ein kann velja: eit namn i ei spalta, ei
// rekkjefylgja, ei vising.
type hyllelenkje struct {
	Namn, Lenkja string
	Verdi        string // det som vert hugsa, t.d. «aar»
	Tal          int
	Vald, Snudd  bool
}

type hyllespalte struct {
	Namn string
	Val  []hyllelenkje // «Alle» fyrst
}

// hyllerad er ei bok paa hylla eller i lista.
type hyllerad struct {
	*hyllebok
	Lesi  *hyllebok // versjonen lesaren sist hadde oppe, eller nil
	Stad  *lesestad
	Treff string // det leitingi fann inne i boki
}

// Lenkja gjeng til versjonen lesaren er i, elles til hovudversjonen.
func (r *hyllerad) Lenkja() string {
	if r.Lesi != nil {
		return r.Lesi.Lenkja
	}
	return r.hyllebok.Lenkja
}

// Prosent er rekna i den versjonen staden høyrer til.
func (r *hyllerad) Prosent(s *lesestad) int {
	if r.Lesi == nil {
		return 0
	}
	return r.Lesi.Prosent(s)
}

type hyllegruppe struct {
	Namn  string
	Aari  string // «1850–1902»
	Bøker []*hyllerad
}

// Stor: gruppa fyller ei hylle aaleine.
func (g hyllegruppe) Stor() bool { return len(g.Bøker) > 8 }

type hylleside struct {
	Val      hylleval
	Account  string
	Forfalne int
	Siste    []sistlese
	Smular   []hyllelenkje // det som er valt; trykk tek det burt
	Visingar []hyllelenkje
	Sort     []hyllelenkje
	Spaltor  []hyllespalte
	Grupper  []hyllegruppe // hylla
	Bøker    []*hyllerad   // lista
	Tal      int
	Alle     int
	Articles bool // there is a reading list
}

// høver segjer um boki er med i valet. Spalta nr utan vert ikkje rekna
// med, so ho kann syna kva ein kunde ha valt i staden.
func (v hylleval) høver(bk *hyllebok, utan int) bool {
	for i, s := range spaltor {
		vil := *s.felt(&v)
		if vil == "" || i == utan {
			continue
		}
		har := false
		for _, m := range s.verdi(bk) {
			har = har || m == vil
		}
		if !har {
			return false
		}
	}
	return true
}

func (b *Bibliotek) hylleside(v hylleval) hylleside {
	h := b.hylla()
	side := hylleside{Val: v, Account: b.account,
		Forfalne: b.kort.forfalne(), Siste: b.sisteBøker(3),
		Alle: len(h.verk), Articles: b.articles != nil}
	treff := map[*hyllebok]string{}
	var funne []*hyllebok // etter leitefeltet, fyre spaltone
	for _, bk := range h.verk {
		if t, ok := bk.finn(v.Q); ok {
			treff[bk] = t
			funne = append(funne, bk)
		}
	}
	for i := range spaltor {
		side.Spaltor = append(side.Spaltor, v.spalte(i, funne))
	}
	for _, bk := range funne {
		if v.høver(bk, -1) {
			r := &hyllerad{hyllebok: bk, Treff: treff[bk]}
			r.Lesi, r.Stad = b.sistLesi(bk)
			side.Bøker = append(side.Bøker, r)
		}
	}
	side.Tal = len(side.Bøker)
	sorter(side.Bøker, v.Sort, v.Snu)
	side.Grupper = grupper(side.Bøker, v.Sort)

	for _, s := range spaltor {
		ny := v
		if vald := *s.felt(&v); vald != "" {
			*s.felt(&ny) = ""
			side.Smular = append(side.Smular,
				hyllelenkje{Namn: vald, Lenkja: ny.adresse()})
		}
	}
	if v.Q != "" {
		ny := v
		ny.Q = ""
		side.Smular = append(side.Smular, hyllelenkje{
			Namn: "«" + v.Q + "»", Lenkja: ny.adresse()})
	}
	for _, l := range []struct {
		namn, verdi string
		liste       bool
	}{{"Hylle", "hylle", false}, {"Liste", "liste", true}} {
		ny := v
		ny.Liste = l.liste
		side.Visingar = append(side.Visingar, hyllelenkje{
			Namn: l.namn, Verdi: l.verdi, Lenkja: ny.adresse(),
			Vald: v.Liste == l.liste})
	}
	for _, l := range [][2]string{{"Forfattar", etterForfattar},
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

// spalte tel upp kva som finst i spalta nr i, naar dei andre spaltone
// og leitingi er tekne med.
func (v hylleval) spalte(i int, bøker []*hyllebok) hyllespalte {
	s := spaltor[i]
	vald := *s.felt(&v)
	tal, alle := map[string]int{}, 0
	for _, bk := range bøker {
		if !v.høver(bk, i) {
			continue
		}
		alle++
		for _, m := range s.verdi(bk) {
			tal[m]++
		}
	}
	if vald != "" && tal[vald] == 0 {
		tal[vald] = 0 // det valde stend, òg naar det er tomt
	}
	var namn []string
	for n := range tal {
		namn = append(namn, n)
	}
	nykel := sortnykel
	if s.param == "forfattar" {
		nykel = namnenykel
	}
	sort.Slice(namn, func(a, b int) bool {
		return nykel(namn[a]) < nykel(namn[b])
	})
	lenkja := func(n string) string {
		ny := v
		*s.felt(&ny) = n
		return ny.adresse()
	}
	ut := hyllespalte{Namn: s.Namn, Val: []hyllelenkje{{Namn: "Alle",
		Lenkja: lenkja(""), Tal: alle, Vald: vald == ""}}}
	for _, n := range namn {
		ut.Val = append(ut.Val, hyllelenkje{Namn: n,
			Lenkja: lenkja(n), Tal: tal[n], Vald: n == vald})
	}
	return ut
}

// grupper deler hylla: ei hylle per forfattar eller per tiaar, elles éi
// lang. Etter forfattar kjem dei smaa hyllone fyrst, attmed kvarandre,
// so ein ser dei utan aa rulla forbi alt av Ibsen.
func grupper(r []*hyllerad, etter string) []hyllegruppe {
	namn := func(b *hyllerad) string { return "" }
	switch etter {
	case etterForfattar:
		namn = func(b *hyllerad) string { return b.Forfattar }
	case etterAar:
		namn = func(b *hyllerad) string { return b.tidAv() }
	}
	var ut []hyllegruppe
	for _, b := range r {
		if n := len(ut); n > 0 && ut[n-1].Namn == namn(b) {
			ut[n-1].Bøker = append(ut[n-1].Bøker, b)
			continue
		}
		ut = append(ut, hyllegruppe{Namn: namn(b),
			Bøker: []*hyllerad{b}})
	}
	if etter == etterForfattar {
		for i := range ut {
			ut[i].Aari = aari(ut[i].Bøker)
		}
		sort.SliceStable(ut, func(i, j int) bool {
			return !ut[i].Stor() && ut[j].Stor()
		})
	}
	return ut
}

// aari er fraa det eldste til det yngste aaret i gruppa.
func aari(r []*hyllerad) string {
	fyrst, sist := 0, 0
	for _, b := range r {
		if b.Aar > 0 && (fyrst == 0 || b.Aar < fyrst) {
			fyrst = b.Aar
		}
		sist = max(sist, b.Aar)
	}
	if fyrst == sist {
		return ""
	}
	return fmt.Sprintf("%d–%d", fyrst, sist)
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
