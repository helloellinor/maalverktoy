package main

// Ordplatone: det rifta syner av eit uppslag. Kvar ordklassa ordet kann
// vera, er ei plata med si eigi fane: grunnforma, éi tyding med kjelda,
// og eitt steg attende. Resten ligg i flisene.

import (
	"slices"
	"strings"
)

// Ordplate er éi ordklassa av ordet.
type Ordplate struct {
	Klassa string // «namnord»
	Kjoen  string // «inkjekjøn»
	Lemma  string
	// Article stend fyre ordet: «het huis».
	Article string
	Tyding  string
	// Examples er dømi til Tyding.
	Examples []string
	Kjelda   string // «Ordbøkene»
	Tal      int    // kor mange tydingar kjelda hev i alt
	Steg     []Eske // fraa det eldste til ordet i dag
}

// Eske er eitt steg i upphavet, teikna som ei eske inni den eldre.
type Eske struct {
	Slag           string // «idag», «gissa» eller tomt
	Maal, Ord, Tid string
	Glose          string
}

// Teikn: ◆ i dag, ◇ skrive ned, △ rekna ut (merkt * i ordbøkene).
func (e Eske) Teikn() string {
	switch {
	case e.Slag == "idag":
		return "◆"
	case strings.HasPrefix(e.Ord, "*"):
		return "△"
	}
	return "◇"
}

// kjeldenamn er namnet paa kvar ordbok, slik lesaren ser det.
var kjeldenamn = map[string]string{
	"ordbokapi":  "Ordbøkene",
	"naob":       "NAOB",
	"maallekken": "Mållekken",
	"svenska":    "Svenska Akademien",
	"dalin":      "Dalin",
	"dansk":      "Danske ordbøker",
	"wiktionary": "Wiktionary",
	"ordbank":    "Norsk Ordbank",
	"aasen":      "Aasens ordbok",
	"zoega":      "Zoëga",
}

func (k Ordkjelda) Namn() string {
	if n, ok := kjeldenamn[k.Kjelde]; ok {
		return n
	}
	return k.Tittel
}

// nameOf er namnet paa boki uppslaget stend i. Dei danske er tvo.
func (k Ordkjelda) nameOf(u Uppslag) string {
	if k.Kjelde == "dansk" && u.Ordbok != "" {
		return u.Ordbok
	}
	return k.Namn()
}

// Plator gjev ei plata per ordklassa, i den rekkja klassone hev paa
// staden, og elles den ordbøkene for boki hev. Grunnforma er den dei
// fleste ordbøkene er samde um: ei ordbok kann ha funne noko som berre
// liknar («hu» for «hus»). Alle klassone er med; er det trongt, gøymer
// sida nokre faner bak «+2» (bibliotek.js).
func (s Ordside) Plator() []Ordplate {
	pl := s.alleKlassor()
	if !slices.ContainsFunc(pl, func(p Ordplate) bool {
		return p.Tyding != ""
	}) {
		pl = s.meaningInLines(pl)
	}
	ordnaPlator(pl, s.Rekkja)
	// Ei plata utan tyding hev lite aa segja; ho kjem sist.
	slices.SortStableFunc(pl, func(a, b Ordplate) int {
		switch {
		case (a.Tyding == "") == (b.Tyding == ""):
			return 0
		case a.Tyding != "":
			return -1
		}
		return 1
	})
	if len(pl) == 0 {
		pl = []Ordplate{s.utanKlassa()}
	}
	if len(s.Lemmas) > 0 || s.Chains != nil { // danish.go, dutch.go
		s.Kjede = s.Chains[pl[0].Klassa]
	}
	if len(s.Kjede) > 0 && s.Kjede[0].Ord != "" {
		pl[0].Steg = s.kjedesteg(pl[0].Lemma)
	}
	return pl
}

// alleKlassor er platone i den rekkja ordbøkene hev klassone.
func (s Ordside) alleKlassor() []Ordplate {
	type rom struct {
		p     Ordplate
		lemma map[string]int
	}
	var ut []*rom
	etter := map[string]*rom{}
	kjelder := slices.Clone(s.Kjelder)
	for i, k := range kjelder {
		kjelder[i].Uppslag = k.Shown()
	}
	for _, k := range kjelder {
		sett := map[string]bool{}
		for _, u := range k.Uppslag {
			if u.Klassa == "" {
				continue
			}
			r := etter[u.Klassa]
			if r == nil {
				r = &rom{p: Ordplate{Klassa: u.Klassa},
					lemma: map[string]int{}}
				etter[u.Klassa] = r
				ut = append(ut, r)
			}
			if !sett[u.Klassa+u.Lemma] {
				sett[u.Klassa+u.Lemma] = true
				r.lemma[u.Lemma]++
			}
		}
	}
	for _, r := range ut {
		head, danish := s.Heads[r.p.Klassa]
		if danish {
			// Det danske ordet, og tydingi fraa den fyrste ordboki
			// som forklaarar det: ei dansk, um ho kann.
			r.p.Lemma = head.Danish
		}
		mest := 0
		for i, l := range s.Lemmas { // dei tel fyre alle hine
			if r.lemma[l] > 0 {
				r.lemma[l] += (len(s.Lemmas) - i) *
					(len(s.Kjelder) + 1)
			}
		}
		for _, k := range kjelder { // fyrste kjelda vinn um likt
			for _, u := range k.Uppslag {
				n := r.lemma[u.Lemma]
				if !danish && u.Klassa == r.p.Klassa && n > mest {
					mest, r.p.Lemma = n, u.Lemma
				}
			}
		}
		for _, k := range kjelder {
			for _, u := range k.Uppslag {
				if u.Klassa != r.p.Klassa || danish && !head.has(u.Lemma) ||
					!danish && u.Lemma != r.p.Lemma {
					continue
				}
				if r.p.Kjoen == "" && r.p.Article == "" {
					r.p.Kjoen, r.p.Article = u.Kjoen, u.Article
				}
				if r.p.Tyding == "" && len(u.Tydingar) > 0 {
					m := u.Meanings()[0]
					r.p.Tyding = strings.TrimSpace(m.Text)
					r.p.Examples = m.Examples
					r.p.Kjelda, r.p.Tal = k.nameOf(u), u.Tal
				}
			}
		}
	}
	var pl []Ordplate
	for _, r := range ut {
		if r.p.Lemma == "" {
			r.p.Lemma = s.grunnform()
		}
		pl = append(pl, r.p)
	}
	return pl
}

func (s Ordside) grunnform() string {
	if s.Form != "" {
		return s.Form
	}
	return s.Ord
}

// utanKlassa er plata for eit ord som berre hev liner, t.d. «han». Den
// fyrste lina er «Nynorskordboka  pronomen, hankjøn»; tydingi er den
// som er merkt «1.».
func (s Ordside) utanKlassa() Ordplate {
	p := Ordplate{Lemma: s.grunnform()}
	for _, k := range s.Kjelder {
		for _, l := range k.Linor {
			t, ok := strings.CutPrefix(l, "1. ")
			if !ok {
				continue
			}
			p.Tyding = strings.TrimSuffix(strings.TrimSpace(t), ":")
			p.Kjelda = k.Namn()
			_, klassa, _ := strings.Cut(k.Linor[0], "  ")
			p.Klassa, _, _ = strings.Cut(strings.TrimSpace(klassa),
				",")
			if c := lineClasses[p.Klassa]; c != "" {
				p.Klassa = c
			}
			return p
		}
	}
	return p
}

// lineClasses er ordklassone slik Wiktionary skriv deim i linone.
var lineClasses = map[string]string{
	"noun": "namnord", "verb": "gjerningord", "adjective": "kjenneord",
	"adverb": "biord", "pronoun": "pronomen", "preposition": "preposisjon",
	"conjunction": "bindeord", "interjection": "interjeksjon",
	"determiner": "determinativ", "numeral": "talord",
}

func numbered(line string) bool { return strings.HasPrefix(line, "1. ") }

// meaningInLines set tydingi or linone paa plata med same ordklassa, eller
// paa ei ny. Wiktionary gjev upphavet som uppslag, og tydingi som liner.
func (s Ordside) meaningInLines(pl []Ordplate) []Ordplate {
	p := s.utanKlassa()
	if len(pl) == 0 || p.Tyding == "" {
		return pl
	}
	for i := range pl {
		if pl[i].Klassa == p.Klassa {
			pl[i].Tyding, pl[i].Kjelda = p.Tyding, p.Kjelda
			return pl
		}
	}
	return append(pl, p)
}

// kjedesteg gjev ordet i eska til det næraste steget attende. Kjeda
// byrjar i steget fyre ordet sjølv. Eit norrønt ord er ikkje i dag.
func (s Ordside) kjedesteg(lemma string) []Eske {
	k := s.Kjede[0]
	eldre := Eske{Maal: k.Maal, Ord: k.Ord, Tid: maaltid[k.Maal]}
	if strings.HasPrefix(k.Ord, "*") {
		eldre.Slag = "gissa"
	}
	ordet := Eske{Slag: "idag", Maal: "i dag", Ord: lemma}
	if len(s.Kjelder) > 0 && s.Kjelder[0].Kjelde == norrønKjelder {
		ordet = Eske{Maal: "norrønt", Ord: lemma,
			Tid: maaltid["norrønt"]}
	}
	return []Eske{eldre, ordet}
}

// Esker er heile upphavet, det eldste ytst.
func (u SogaUpphav) Esker() []Eske {
	var ut []Eske
	for i := len(u.Stamme) - 1; i >= 0; i-- {
		l := u.Stamme[i]
		e := Eske{Maal: l.Maal, Ord: l.Ord, Tid: l.Tid, Glose: l.Glose}
		if l.Svak || strings.HasPrefix(l.Ord, "*") {
			e.Slag = "gissa"
		}
		ut = append(ut, e)
	}
	if u.Ord != "" {
		ut = append(ut, Eske{Slag: "idag", Maal: "i dag", Ord: u.Ord})
	}
	return ut
}

// Steg er dei tvo inste eskone: ordet i dag og roti det kjem av.
func (u SogaUpphav) Steg() []Eske {
	e := u.Esker()
	ut := append([]Eske(nil), e[max(0, len(e)-2):]...)
	for i := range ut {
		ut[i].Glose = "" // gloseringi stend i flisa
	}
	return ut
}

// Paradigme er bøygningi i eitt maal, ei form per rad.
type Paradigme struct {
	Maal  string
	Radar []Formrad
}

type Formrad struct {
	Vis, Form string
	Andre     string // sideformene
	Ny        bool
}

// Alle er sitati i den rekkjefylgja dei vert synte.
func (s Soga) Alle() []Sitat {
	if s.Fram == nil {
		return s.Sitat
	}
	return append([]Sitat{*s.Fram}, s.Sitat...)
}
