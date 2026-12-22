package main

// Hylla: alle bøkene i biblioteket paa éi form, same um teksten kjem
// fraa TEI, EPUB, Markdown eller Grammatikken. Biblioteksida, stonga
// øvst, innhaldslista og leseplassen spyr alle her.

import (
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"aasen/internal/bok"
	"aasen/internal/epub"
	"aasen/internal/tei"
)

// hyllebok er ei bok slik hylla ser henne.
type hyllebok struct {
	Id, Tittel, Forfattar string
	Slag                  string // «Roman», «Skodespel»
	Aar                   int    // 0: ukjent
	Maal                  []string
	Lenkja                string // tittelbladet
	Ord                   int
	Farge                 int  // kva farge ryggen hev
	Frak                  bool // tittelen er sett i fraktur
	Delar                 []bokdel
	DelOrd                string // «akt», «kapittel», «del»
	Personar              []string
	leit                  []leitefelt
	// Utgaavor er alle versjonane av same verket, i rekkjefylgja dei
	// kom; tom naar det berre finst éin. Utgaava er namnet paa denne.
	Utgaavor []*hyllebok
	Utgaava  string
}

// bokdel er ei akt, eit kapittel eller ein del.
type bokdel struct {
	Tittel string
	Namn   string // tittelen naar han stend aaleine: «I · 4»
	Bolk   string // bolken i boki delen høyrer til
	Lenkja string
	Ord    int
	Merk   string // «302 repl.», «s. 84»
	Tal    bool   // tittelen er berre eit tal
}

// Fargane paa ryggane ligg i stilarket (.f0 til .f5); den siste er
// skinnet paa Grammatikken og vert ikkje delt ut.
const (
	ryggfargar = 6
	fargeAasen = 6
)

type hylle struct {
	bøker []*hyllebok // kvar versjon for seg
	verk  []*hyllebok // éin rygg for kvart verk (editions.go)
	etter map[string]*hyllebok
}

// hyllebygg held hylla. Ho vert bygd fyrste gongen nokon spyr, daa
// alle bøkene er lesne inn.
type hyllebygg struct {
	ein sync.Once
	h   hylle
}

// hylla gjev bøkene denne lesaren hev. Ein ven hev ingen b.bøker
// (friendView i auth.go), og difor finst dei ikkje her heller.
func (b *Bibliotek) hylla() *hylle {
	b.hyllebygg.ein.Do(func() {
		h := &b.hyllebygg.h
		h.etter = map[string]*hyllebok{}
		if b.verk != nil && len(b.verk.Delar) > 1 {
			h.legg(grammatikkbok(b.verk))
		}
		for _, s := range b.stykke {
			h.legg(stykkebok(s))
		}
		for _, bk := range b.bøker {
			h.legg(epubbok(bk))
		}
		h.samla()
		førre := -1
		for _, bk := range h.verk {
			if bk.Farge == førre {
				bk.Farge = (bk.Farge + 1) % ryggfargar
			}
			førre = bk.Farge
			for _, u := range bk.Utgaavor {
				u.Farge = bk.Farge
			}
		}
	})
	return &b.hyllebygg.h
}

func (h *hylle) legg(bk *hyllebok) {
	if h.etter[bk.Id] != nil {
		return
	}
	for _, d := range bk.Delar {
		bk.Ord += d.Ord
	}
	bk.leit = bk.leitefelt()
	h.bøker = append(h.bøker, bk)
	h.etter[bk.Id] = bk
}

// ryggfarge gjev ein farge som ser tilfeldig ut, men som er den same
// kvar gong: han kjem av namnet paa boki.
func ryggfarge(id string) int {
	f := fnv.New32a()
	f.Write([]byte(id))
	return int(f.Sum32() % ryggfargar)
}

func ordtal(s string) int { return len(strings.Fields(s)) }

const danskNorsk = "Dansk-norsk"

const grammatikkId = "grammatik"

func grammatikkbok(v *Verk) *hyllebok {
	bk := &hyllebok{Id: grammatikkId, Tittel: v.Tittel,
		Forfattar: "Ivar Aasen", Slag: "Grammatikk", Aar: 1864,
		Maal: []string{danskNorsk}, Lenkja: veg("/del/0"),
		Farge: fargeAasen, Frak: true, DelOrd: "del"}
	for _, d := range v.Delar {
		n := 0
		for _, bl := range d.Blokker {
			n += ordtal(bl.Tekst())
		}
		merk := ""
		if k := len(d.Paragr); k > 0 {
			merk = "§ " + d.Paragr[0] + "–" + d.Paragr[k-1]
		}
		bk.Delar = append(bk.Delar, bokdel{Tittel: rundS(d.Tittel),
			Namn: rundS(d.Tittel), Lenkja: veg("/del/%d", d.Id),
			Ord: n, Merk: merk})
	}
	return bk
}

func stykkebok(s *tei.Stykke) *hyllebok {
	bk := &hyllebok{Id: s.Id, Tittel: s.Tittel,
		Forfattar: "Henrik Ibsen", Slag: "Skodespel",
		Maal: []string{danskNorsk}, Lenkja: veg("/ibsen/%s", s.Id),
		Farge: ryggfarge(s.Id), DelOrd: "akt"}
	bk.Aar, _ = strconv.Atoi(s.Aar)
	for _, r := range s.Roller {
		bk.Personar = append(bk.Personar, r.Namn)
	}
	for i, a := range s.Akter {
		n, repl := 0, 0
		for _, bl := range a.Blokker {
			n += ordtal(bl.Tekst())
			if bl.Nr > 0 {
				repl++
			}
		}
		t := smaa(a.Tittel)
		if t == "" {
			t = s.Tittel
		}
		bk.Delar = append(bk.Delar, bokdel{Tittel: t, Namn: t,
			Lenkja: veg("/ibsen/%s/%d", s.Id, i+1), Ord: n,
			Merk: tusen(repl) + " repl."})
	}
	return bk
}

func epubbok(e *epub.Bok) *hyllebok {
	bk := &hyllebok{Id: e.Id, Tittel: e.Tittel,
		Forfattar: namnFram(e.Forfattar), Slag: slagAv(e),
		Lenkja: veg("/bok/%s", e.Id), Farge: ryggfarge(e.Id),
		DelOrd: "kapittel"}
	bk.Aar, _ = strconv.Atoi(e.Aar)
	bk.Utgaava = e.Utgjeven
	for _, k := range e.Kapittel {
		for _, m := range k.Maal {
			if m != "" {
				bk.Maal = leggTil(bk.Maal, maalnamn[m])
			}
		}
	}
	if len(bk.Maal) == 0 {
		bk.Maal = []string{maalnamn[maalAv(e)]}
	}
	for i, k := range e.Kapittel {
		d := bokdel{Tittel: k.Tittel, Namn: k.Namn(), Bolk: k.Bolk,
			Lenkja: veg("/bok/%s/%d", e.Id, i+1),
			Ord:    ordtal(k.Tekst), Tal: k.BerreTal()}
		if k.Side > 0 {
			d.Merk = "s. " + strconv.Itoa(k.Side)
			if !d.Tal {
				d.Tittel, d.Namn = smaa(d.Tittel), smaa(d.Namn)
			}
		} else {
			d.Merk = tusen(d.Ord) + " ord"
		}
		bk.Delar = append(bk.Delar, d)
	}
	return bk
}

// slagAv segjer kva slags bok det er. Ei EPUB fører det sjeldan, so
// forma lyt svara: talarnamn gjer eit skodespel, vers eit dikt, og
// resten er prosa.
func slagAv(e *epub.Bok) string {
	if e.Undertittel != "" {
		r := []rune(e.Undertittel)
		return string(unicode.ToUpper(r[0])) + string(r[1:])
	}
	kven, vers, prosa := 0, 0, 0
	for _, k := range e.Kapittel {
		for _, b := range k.Blokker {
			switch b.Slag {
			case bok.Talar:
				kven++
			case bok.Vers:
				vers++
			case bok.Avsnitt:
				prosa++
			}
		}
	}
	switch {
	case kven >= 50:
		return "Skodespel"
	case vers > prosa:
		return "Dikt"
	}
	return "Roman"
}

// tidAv er tiaaret boki kom ut i.
func (bk *hyllebok) tidAv() string {
	if bk.Aar == 0 {
		return "Utan år"
	}
	return strconv.Itoa(bk.Aar/10*10) + "-åra"
}

// Rund er tittelen med rund s, til liner som ikkje er i fraktur.
func (bk *hyllebok) Rund() string { return rundS(bk.Tittel) }

// Breidd er kor tjukk ryggen er, i pikslar: ei lang bok er tjukk.
func (bk *hyllebok) Breidd() int {
	return min(56, max(24, 19+bk.Ord/1250))
}

// Teikn er lengdi paa ryggtittelen; stilarket set graden etter henne.
func (bk *hyllebok) Teikn() int { return len([]rune(bk.Tittel)) }

func (bk *hyllebok) Maala() string { return strings.Join(bk.Maal, ", ") }

func (bk *hyllebok) Lengd() string {
	return tusen((bk.Ord+50)/100*100) + " ord"
}

func rundS(s string) string { return strings.ReplaceAll(s, "ſ", "s") }

// smaa set ein tittel som berre hev store bokstavar, med smaa: «TREDJE
// AKT» er «Tredje akt» i ei liste. I sjølve satsen stend han som i
// trykket.
func smaa(s string) string {
	if s != strings.ToUpper(s) {
		return s
	}
	r := []rune(strings.ToLower(s))
	for i, b := range r {
		if unicode.IsLetter(b) {
			r[i] = unicode.ToUpper(b)
			break
		}
	}
	return string(r)
}

// namnebokstavar gjer «GAMLE EKDAL» til «Gamle Ekdal».
func namnebokstavar(s string) string {
	ord := strings.Fields(s)
	for i := range ord {
		ord[i] = smaa(ord[i])
	}
	return strings.Join(ord, " ")
}

// tusen skriv 31400 som «31 400», med hardt mellomrom.
func tusen(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	return tusen(n/1000) + "\u00a0" + s[len(s)-3:]
}

// ---- Leiting og rekkjefylgja ----------------------------------------

// brett tek av skilnaden paa skrivemaatar, so «aa», «å» og «a» finn
// kvarandre, og «havamal» finn «Hávamál».
var brett = strings.NewReplacer("aa", "a", "å", "a", "á", "a", "à",
	"a", "ä", "a", "æ", "ae", "ø", "o", "ö", "o", "ǫ", "o", "ó", "o",
	"ò", "o", "ô", "o", "é", "e", "è", "e", "ê", "e", "í", "i", "ú",
	"u", "ý", "y", "ð", "d", "þ", "th", "ſ", "s")

func leiteform(s string) string {
	return brett.Replace(strings.ToLower(s))
}

// leitefelt er noko i boki ein kann leita etter. Namn er tomt for det
// som alt stend paa rada.
type leitefelt struct {
	Namn, Tekst, form string
}

func (bk *hyllebok) leitefelt() []leitefelt {
	var ut []leitefelt
	legg := func(namn, t string) {
		ut = append(ut, leitefelt{namn, t, leiteform(t)})
	}
	legg("", strings.Join([]string{bk.Rund(), bk.Forfattar, bk.Slag,
		bk.tidAv(), strconv.Itoa(bk.Aar), bk.Maala()}, " "))
	for _, p := range bk.Personar {
		legg("Person", namnebokstavar(p))
	}
	for _, d := range bk.Delar {
		if !d.Tal {
			legg("Innhald", rundS(d.Tittel))
		}
		if d.Bolk != "" {
			legg("Innhald", d.Bolk)
		}
	}
	return ut
}

// finn segjer um alle ordi i leitingi finst i boki. Treff er det fyrste
// som ikkje alt stend paa rada, t.d. «Person: Hedvig».
func (bk *hyllebok) finn(q string) (treff string, ok bool) {
	for _, ord := range strings.Fields(leiteform(q)) {
		funne := false
		for _, f := range bk.leit {
			if !strings.Contains(f.form, ord) {
				continue
			}
			funne = true
			if f.Namn != "" && treff == "" {
				treff = f.Namn + ": " + f.Tekst
			}
			break
		}
		if !funne {
			return "", false
		}
	}
	return treff, true
}

// sorteringsform legg ordi i norsk rekkjefylgja: æ, ø, å sist, og
// «Aa» er å. Aasen stend altso etter Ødegård.
var sorteringsform = strings.NewReplacer("aa", "}", "å", "}", "æ", "{",
	"ä", "{", "ø", "|", "ö", "|", "ſ", "s", "é", "e")

func sortnykel(s string) string {
	return sorteringsform.Replace(strings.ToLower(s))
}

// etternamn fyrst: «Henrik Ibsen» -> «ibsen henrik».
func namnenykel(s string) string {
	f := strings.Fields(s)
	if len(f) < 2 {
		return sortnykel(s)
	}
	i := len(f) - 1
	return sortnykel(f[i] + " " + strings.Join(f[:i], " "))
}

// Rekkjefylgjone bøkene kann standa i.
const (
	etterForfattar = "forfattar"
	etterTittel    = "tittel"
	etterAar       = "aar"
	etterLengd     = "lengd"
	etterLesen     = "lesen"
)

// sorter set radene i rekkjefylgja. Same kva ein vel, er forfattar, aar
// og tittel det som skil dei som er like. Bøker utan aar eller aldri
// opna kjem sist, òg naar rekkja er snudd.
func sorter(r []*hyllerad, etter string, snu bool) {
	veg := 1
	if snu {
		veg = -1
	}
	jamfør := func(a, b *hyllerad) int {
		switch etter {
		case etterTittel:
			return veg * strings.Compare(sortnykel(a.Rund()),
				sortnykel(b.Rund()))
		case etterAar:
			if a.Aar == 0 || b.Aar == 0 {
				return b.Aar - a.Aar
			}
			return veg * (a.Aar - b.Aar)
		case etterLengd:
			return veg * (b.Ord - a.Ord)
		case etterLesen:
			switch {
			case a.Stad == nil && b.Stad == nil:
				return 0
			case a.Stad == nil:
				return 1
			case b.Stad == nil:
				return -1
			}
			return veg * b.Stad.Tid.Compare(a.Stad.Tid)
		}
		return veg * strings.Compare(namnenykel(a.Forfattar),
			namnenykel(b.Forfattar))
	}
	sort.SliceStable(r, func(i, j int) bool {
		a, b := r[i], r[j]
		if c := jamfør(a, b); c != 0 {
			return c < 0
		}
		if c := strings.Compare(namnenykel(a.Forfattar),
			namnenykel(b.Forfattar)); c != 0 {
			return c < 0
		}
		if a.Aar != b.Aar {
			return b.Aar == 0 || a.Aar != 0 && a.Aar < b.Aar
		}
		return sortnykel(a.Rund()) < sortnykel(b.Rund())
	})
}
