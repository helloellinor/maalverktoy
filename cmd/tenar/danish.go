package main

// Danske bøker: slaaupp (/danish) segjer fyrst kva ord det trykte ordet
// er paa dansk, og kva det heiter paa norsk. So spyr me ordbøkene um dei
// ordi, og tek berre imot uppslag som er eitt av deim, i den ordklassa
// det danske ordet hev. Utan dette svara den fyrste ordboki som kjende
// forma: «Svig» vart ein kvist, og «Tankens» ein behaldar for bensin.

import (
	"cmp"
	"context"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// danishLemma er eitt grunnord, og det likaste norske ordet fyrst.
type danishLemma struct {
	Lemma     string   `json:"lemma"`
	Class     string   `json:"class"`
	Norwegian []string `json:"norwegian"`
	Tail      bool     `json:"tail"` // berre sisteleden i ordet
}

// danishVerbs stend i nyForm, men er rettare her: «blev» er «blive», og
// ikkje «ble».
var danishVerbs = []string{"havde", "vilde", "skulde", "kunde", "blev",
	"gør", "gjør"}

// mostLemmas er so mange grunnord me spyr um for eitt trykt ord.
const mostLemmas = 5

// norwegianSources svarar paa norsk. Wiktionary og dei hine er med naar
// ingi av desse kjenner ordet (slaaUpp).
const norwegianSources = "naob,ordbokapi,ordbank,aasen,maallekken"

// danishLemmas er tom naar slaaupp ikkje kjenner ordet, eller er so gamal
// at han ikkje kann svara.
func (b *Bibliotek) danishLemmas(ctx context.Context,
	word string) (ll []danishLemma, ok bool) {
	var svar struct {
		Lemmas []danishLemma `json:"lemmas"`
	}
	if b.hentJSON(ctx, b.ordbok+"/danish?word="+url.QueryEscape(word),
		&svar) != nil {
		return nil, false
	}
	return svar.Lemmas[:min(len(svar.Lemmas), mostLemmas)], true
}

// classFits segjer um ei ordbok kann meina det same ordet med klassa a
// som den danske med b. Dei deler smaaordi og biordi ulikt.
func classFits(a, b string) bool {
	in := func(alle ...string) bool {
		return slices.Contains(alle, a) && slices.Contains(alle, b)
	}
	return a == b || a == "" || in("pronomen", "determinativ") ||
		in("biord", "kjenneord") ||
		in("biord", "preposisjon", "bindeord", "interjeksjon")
}

// sameLemma toler skilnaden paa Aasen («vita», «Maate») og ordbøkene no.
func sameLemma(a, b string) bool {
	fold := func(s string) string {
		s = strings.ReplaceAll(strings.ToLower(s), "aa", "å")
		if r, ok := strings.CutSuffix(s, "a"); ok {
			return r + "e"
		}
		return s
	}
	return fold(a) == fold(b)
}

// lookUpDanish fyller sida med uppslagi for lemmas. Han segjer nei naar
// ingi av ordbøkene hev noko av deim.
func (b *Bibliotek) lookUpDanish(ctx context.Context, side *Ordside,
	lemmas []danishLemma, late *atomic.Bool) bool {
	var vent sync.WaitGroup
	var laas sync.Mutex
	svar := map[string][]Ordkjelda{} // etter ordet
	kjedor := map[string][]Kjedeledd{}
	started := map[string]bool{}
	ask := func(word, sources string) {
		n := word // norsk
		if sources == "dansk" {
			n = "dansk|" + word
		}
		if started[n] {
			return
		}
		started[n] = true
		vent.Add(1)
		go func() {
			defer vent.Done()
			k, err := b.tydingar(ctx, word, sources, late)
			if err != nil {
				late.Store(true) // spyr att neste gong
			}
			laas.Lock()
			svar[n] = k
			laas.Unlock()
		}()
	}
	for _, l := range lemmas {
		ask(l.Lemma, "dansk")
		for _, n := range l.Norwegian {
			ask(n, norwegianSources)
		}
		if started["kjede|"+l.Lemma] {
			continue
		}
		started["kjede|"+l.Lemma] = true
		vent.Add(1)
		go func() {
			defer vent.Done()
			k := b.kjede(ctx, l.Lemma, kjedeMaal["ibsen"])
			laas.Lock()
			kjedor[l.Lemma] = k
			laas.Unlock()
		}()
	}
	vent.Wait()

	var alle []Ordkjelda
	heile := false // eit heilt ord svara, so sisteleden trengst ikkje
	for _, l := range lemmas {
		if l.Tail && heile {
			continue
		}
		kjede := kjedor[l.Lemma]
		k, word := bestNorwegian(l, kjede, svar)
		d := onlyLemma(svar["dansk|"+l.Lemma], l.Lemma, l.Class,
			kjede)
		if len(k) == 0 && len(d) == 0 {
			continue
		}
		heile = heile || !l.Tail
		for _, x := range []string{word, l.Lemma} {
			if x != "" && !slices.Contains(side.Lemmas, x) {
				side.Lemmas = append(side.Lemmas, x)
			}
		}
		alle = slaaSaman(alle, slaaSaman(k, d))
		if !chainFits(l, lemmas, kjede, slaaSaman(k, d)) {
			continue
		}
		if side.Chains == nil {
			side.Chains = map[string][]Kjedeledd{}
		}
		if side.Chains[l.Class] == nil {
			side.Chains[l.Class] = kjede
		}
		if side.Kjede == nil {
			side.Kjede = kjede
		}
	}
	if len(alle) == 0 {
		return false
	}
	side.Kjelder = ordna(alle, kjeldeRekkje["ibsen"])
	if side.Lemmas[0] != side.Ord {
		side.Form = side.Lemmas[0]
	}
	return true
}

// bestNorwegian er uppslagi for det fyrste av dei norske ordi som ei
// ordbok forklaarar. Fyrst gjeld det NAOB forklaarar, av di NAOB er
// ordboki yver maalet til Ibsen.
func bestNorwegian(l danishLemma, kjede []Kjedeledd,
	svar map[string][]Ordkjelda) (best []Ordkjelda, word string) {
	for _, source := range []string{"naob", ""} {
		for _, n := range l.Norwegian {
			k := onlyLemma(svar[n], n, l.Class, kjede)
			if explained(k, source) {
				return k, n
			}
		}
	}
	return nil, ""
}

// explained segjer um source, eller ei kva som helst, hev ei tyding.
func explained(k []Ordkjelda, source string) bool {
	has := func(u Uppslag) bool { return len(u.Tydingar) > 0 }
	return slices.ContainsFunc(k, func(k Ordkjelda) bool {
		return (source == "" || k.Kjelde == source) &&
			slices.ContainsFunc(k.Uppslag, has)
	})
}

// explainedNorwegian segjer um ei norsk ordbok hev ei tyding.
func explainedNorwegian(k []Ordkjelda) bool {
	return slices.ContainsFunc(strings.Split(norwegianSources, ","),
		func(s string) bool { return explained(k, s) })
}

// onlyLemma er dei uppslagi som er ordet sjølv i rett ordklassa. Dei som
// hev same norrøne upphavet som det danske ordet, kjem fyrst, og so dei med
// flest tydingar: «dag» er helst ein dag, og ikkje «dekagram».
func onlyLemma(k []Ordkjelda, lemma, class string,
	kjede []Kjedeledd) (ut []Ordkjelda) {
	for _, x := range k {
		var u []Uppslag
		for _, e := range x.Uppslag {
			if sameLemma(e.Lemma, lemma) &&
				classFits(e.Klassa, class) {
				u = append(u, e)
			}
		}
		if len(u) == 0 && len(x.Uppslag) > 0 {
			continue
		}
		slices.SortStableFunc(u, func(a, b Uppslag) int {
			// Eit anna upphav vert ikkje rekna mot ordet: kjeda
			// kann vera um eit anna ord med same forma.
			same := func(u Uppslag) int {
				return max(entryOrigin(kjede, u), unknownOrigin)
			}
			return cmp.Or(same(b)-same(a),
				len(b.Tydingar)-len(a.Tydingar))
		})
		x.Uppslag = u
		ut = append(ut, x)
	}
	return ut
}

// Kva det norrøne upphavet segjer um tvo ord.
const (
	otherWord = iota - 1
	unknownOrigin
	sameWord
)

var norseIn = regexp.MustCompile(`norrønt\s+\*?(\pL+)`)

// foldNorse gjer dei ulike skrivemaatane av norrønt like.
func foldNorse(s string) string {
	s = strings.NewReplacer("ǫ", "ö", "ø", "ö", "œ", "æ",
		"ð", "d").Replace(
		strings.ToLower(s))
	return strings.Map(func(r rune) rune {
		if r == '\u0301' {
			return -1
		}
		return r
	}, strings.ReplaceAll(norm.NFD.String(s), "o\u0308", "ö"))
}

func entryOrigin(kjede []Kjedeledd, u Uppslag) int {
	i := slices.IndexFunc(kjede, func(l Kjedeledd) bool {
		return l.Maal == "norrønt" || l.Maal == "Old Norse"
	})
	if i < 0 {
		return unknownOrigin
	}
	ut := unknownOrigin
	for _, s := range u.Upphav {
		for _, m := range norseIn.FindAllStringSubmatch(s, -1) {
			if foldNorse(m[1]) == foldNorse(kjede[i].Ord) {
				return sameWord
			}
			ut = otherWord
		}
	}
	return ut
}

// origin er det beste nokor av ordbøkene segjer.
func origin(kjede []Kjedeledd, k []Ordkjelda) int {
	best, sedd := otherWord, false
	for _, x := range k {
		for _, u := range x.Uppslag {
			o := entryOrigin(kjede, u)
			sedd = sedd || o != unknownOrigin
			best = max(best, o)
		}
	}
	if !sedd {
		return unknownOrigin
	}
	if best == unknownOrigin {
		return otherWord
	}
	return best
}

// chainFits segjer um upphavet høyrer til denne klassa. Upphavet veit
// ikkje kva klassa det gjeld, so er grunnordet likt i tvo klassor, lyt ei
// ordbok hava det same upphavet.
func chainFits(l danishLemma, alle []danishLemma, kjede []Kjedeledd,
	k []Ordkjelda) bool {
	if len(kjede) == 0 {
		return false
	}
	o := origin(kjede, k)
	for _, x := range alle {
		if x.Lemma == l.Lemma && x.Class != l.Class {
			return o == sameWord
		}
	}
	return o != otherWord
}

// ---- ordklassa i ei dansk bok ----

// usualClass er ord der den same forma tidt er noko anna i ordbøkene:
// «Højre» er ei retning og sjeldan eit parti, og «Hør!» er ikkje lin.
var usualClass = map[string]string{"højre": "kjenneord",
	"høire": "kjenneord", "venstre": "kjenneord", "hør": "gjerningord",
	"vilde": "gjerningord"}

// danishOrder rettar rekkja r der boki sjølv segjer meir enn grannane.
// Dei eldste stykki hev stor bokstav i alle namnord, so eit ord med liten
// er noko anna. Og fyrst i setningi er det tidt berre ordet sjølv ein hev
// aa gaa etter: «Kære Gvo» er eit kjenneord.
func (b *Bibliotek) danishOrder(r, tilbod, setning []string, i int,
	id string) []string {
	first := func(class string) []string {
		return append([]string{class}, slices.DeleteFunc(
			slices.Clone(r), func(k string) bool {
				return k == class
			})...)
	}
	liten := strings.ToLower(setning[i])
	usual := vanlegRekkja("ibsen", liten)
	start := i == 0 || !reOrd.MatchString(setning[i-1])
	switch {
	case slices.Contains(tilbod, "pronomen"):
		return first("pronomen") // «eder» er sjeldan fleire eidar
	case slices.Contains(tilbod, usualClass[liten]):
		return first(usualClass[liten])
	case strings.HasSuffix(liten, "løs") &&
		slices.Contains(tilbod, "kjenneord"):
		return first("kjenneord") // «Fredløs!» er ikkje blomen
	case setning[i] == liten && b.capitalNouns(id):
		k := slices.DeleteFunc(slices.Clone(r), func(k string) bool {
			return k == "namnord"
		})
		return append(k, "namnord")
	case start && len(usual) == 1 && slices.Contains(tilbod, usual[0]):
		return first(usual[0])
	}
	return r
}

// capitalNouns segjer um boki skriv namnord med stor bokstav: daa er meir
// enn kvart tiande ord inne i setningane stort.
func (b *Bibliotek) capitalNouns(id string) bool {
	if v, ok := b.capitals.Load(id); ok {
		return v.(bool)
	}
	m := b.model(id)
	if m == nil {
		return false
	}
	big, alle := 0, 0
	for _, d := range m.Delar {
		for _, bl := range d.Blokker {
			tekst := bl.Tekst()
			for _, p := range reOrd.FindAllStringIndex(tekst, -1) {
				fyre := strings.TrimRight(tekst[:p[0]], " ,")
				ending, _ := utf8.DecodeLastRuneInString(fyre)
				if !unicode.IsLower(ending) ||
					strings.HasSuffix(tekst[:p[0]], "\n") {
					continue
				}
				alle++
				c, _ := utf8.DecodeRuneInString(tekst[p[0]:])
				if unicode.IsUpper(c) {
					big++
				}
			}
		}
	}
	v := big*10 > alle
	b.capitals.Store(id, v)
	return v
}
