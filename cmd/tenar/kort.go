package main

// Korta. Eitt trykk legg eit ord eller ein replikk i kortstokken, med
// staden i teksten. Gehør sin drill (internal/drill, FSRS) set dei upp
// til repetisjon, og øvingi fylgjer reglane hans: svaret tel paa
// trykket, gult fyrr svaret, grønt og raudt fyrst etter.
//
//	ord-kort:      replikken med eit hol der ordet stod; vel 1 av 4
//	replikk-kort:  «Kven seier dette?»; vel personen
//
// Kort og svar er liner i loggen til lesaren (drill.Log), og alt anna
// vert rekna ut or honom.

import (
	"encoding/json"
	"log"
	"math/rand"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"aasen/internal/drill"
	"aasen/internal/tei"
)

// Kort er innhaldet i eitt kort. Planlegginga (FSRS) ligg i drill.
type Kort struct {
	Id    string
	Slag  string // «ord» eller «replikk»
	Bok   string // «grammatik», stykke-id eller bok-id
	Del   int    // akt, kapittel eller grammatikk-del, fraa 0
	Blokk string // blokki kortet kom fraa, um ho er kjend
	Ord   string
	Tekst string // replikken eller setningi
	Svar  string // det rette svaret, slik det stend paa knappen
	Nr    int    // berre for korta i pronounce.go
}

// kortstokk er loggen til lesaren, og bøkene han kann ha kort fraa.
type kortstokk struct {
	*drill.Log
	b *Bibliotek
}

// brukeleg segjer um boki kortet er fraa, er her framleis.
func (k *kortstokk) brukeleg(c drill.Event) bool {
	return k.b.model(c.Book) != nil
}

func (k *kortstokk) forfalne() (n int) {
	k.Look(func(s *drill.State) {
		n = len(s.Due(drill.Now(), k.brukeleg))
	})
	return n
}

// leggTil legg kortet i stokken, um det ikkje alt er der.
func (k *kortstokk) leggTil(c Kort, no time.Time) error {
	finst := false
	k.Look(func(s *drill.State) { _, finst = s.Info[c.Id] })
	if finst {
		return nil
	}
	return k.Add(c.hending(no))
}

func (c Kort) hending(no time.Time) drill.Event {
	e := drill.Event{T: no, Type: drill.CardAdd, Card: c.Id,
		Kind: drill.Word, Book: c.Bok, Part: delId(c.Del),
		Block: c.Blokk, Form: c.Ord, Text: c.Tekst, Answer: c.Svar}
	if c.Slag == "replikk" {
		e.Kind = drill.Line
	}
	return e
}

// kortAv er kortet slik loggen fortel um det. Delen kjem av blokki, um
// ho finst, for ei bok kann verta lesi inn paa nytt med andre delar.
func (b *Bibliotek) kortAv(e drill.Event) Kort {
	c := Kort{Id: e.Card, Slag: "ord", Bok: e.Book, Blokk: e.Block,
		Ord: e.Form, Tekst: e.Text, Svar: e.Answer}
	if e.Kind == drill.Line {
		c.Slag = "replikk"
	}
	if soundCards[e.Kind] {
		c.Slag, c.Nr = e.Kind, e.N
	}
	if st, ok := b.findBlock(e.Book, e.Block); ok {
		c.Del = st.Del
	} else {
		c.Del = max(0, delNr(e.Part))
	}
	return c
}

func ordkortId(bok, ord string) string {
	return "word:" + bok + ":" + strings.ToLower(ord)
}

func replikkortId(bok, blokk string) string {
	return "line:" + bok + ":" + blokk
}

// Spursmaal er eitt kort slik øvingi syner det.
type Spursmaal struct {
	Kort    Kort
	Spurnad string
	Fyre    string // teksten fyre holet (ord-kort)
	Etter   string
	Stad    string // «Et dukkehjem · FØRSTE AKT»
	Val     []Val
	Neste   string // naar det ikkje er noko kort no: «om 3 minutt»
	Tomt    bool   // ingen kort i det heile

	SoundCard // berre for korta i pronounce.go
}

// Val er eitt svar aa trykkja paa.
type Val struct {
	Tekst string
	Rett  bool
}

// Framgang er stjernone og dagane, til lina yver øvingi.
type Framgang struct {
	Stjerner int `json:"stjerner"`
	Dagar    int `json:"dagar"`
	Maal     int `json:"maal"`
	Gjort    int `json:"gjort"`
	Forfalne int `json:"forfalne"`
}

func (k *kortstokk) framgangNo(no time.Time) (f Framgang) {
	k.Look(func(s *drill.State) {
		p := s.Progress.On(drill.DayOf(no))
		f = Framgang{Stjerner: p.Stars, Dagar: p.StreakDays,
			Maal: drill.DailyGoal, Gjort: p.GoalDone,
			Forfalne: len(s.Due(no, k.brukeleg))}
	})
	return f
}

var reOrd = regexp.MustCompile(`[\p{L}ſ]+(?:[-'’][\p{L}ſ]+)*`)

// ordI legg dei ulike orda i ein tekst i ut, med smaa bokstavar.
func ordI(tekst string, ut map[string]bool) {
	for _, o := range reOrd.FindAllString(tekst, -1) {
		ut[strings.ToLower(o)] = true
	}
}

func stokk[T any](r *rand.Rand, v []T) {
	r.Shuffle(len(v), func(i, j int) { v[i], v[j] = v[j], v[i] })
}

// avleidarar gjev tri ord or same staden som ligg nær ordet i lengd.
func avleidarar(ord string, tilfang map[string]bool,
	r *rand.Rand) []string {
	maal := strings.ToLower(ord)
	n := utf8.RuneCountInString(maal)
	var naer, alle []string
	for o := range tilfang {
		if o == maal || utf8.RuneCountInString(o) < 2 {
			continue
		}
		alle = append(alle, o)
		d := utf8.RuneCountInString(o) - n
		if d >= -2 && d <= 2 {
			naer = append(naer, o)
		}
	}
	// Map-rekkjefylgja er tilfeldig; sorter fyrst, so er det r
	// aaleine som vel.
	sort.Strings(naer)
	sort.Strings(alle)
	pool := naer
	if len(pool) < 3 {
		pool = alle
	}
	stokk(r, pool)
	if len(pool) > 3 {
		pool = pool[:3]
	}
	return pool
}

// hol finn ordet i teksten (heilt ord, store eller smaa bokstavar) og
// gjev det som stend fyre og etter.
func hol(tekst, ord string) (string, string, bool) {
	lag := strings.ToLower(ord)
	for _, p := range reOrd.FindAllStringIndex(tekst, -1) {
		if strings.ToLower(tekst[p[0]:p[1]]) == lag {
			return tekst[:p[0]], tekst[p[1]:], true
		}
	}
	return "", "", false
}

// spursmaal byggjer spursmaalet for eit kort.
func (b *Bibliotek) spursmaal(c Kort, r *rand.Rand) Spursmaal {
	sp := Spursmaal{Kort: c}
	s := b.etter[c.Bok]
	if s != nil {
		sp.Stad = s.Tittel
		if c.Del >= 0 && c.Del < len(s.Akter) {
			sp.Stad += " · " + s.Akter[c.Del].Tittel
		}
	} else if e, ok := b.article(c.Bok); ok {
		sp.Stad = e.Model.Tittel + " · " + e.Site
	} else if bk := b.bok[c.Bok]; bk != nil {
		sp.Stad = bk.Tittel
		if c.Del >= 0 && c.Del < len(bk.Kapittel) {
			sp.Stad += " · " + bk.Kapittel[c.Del].Tittel
		}
	} else {
		sp.Stad = b.verk.Tittel
	}
	if q, ok := b.soundQuestion(c, sp, r); ok {
		return q
	}
	if c.Slag == "replikk" {
		sp.Spurnad = "Kven seier dette?"
		sp.Fyre = c.Tekst
		sp.Val = rolleval(s, c.Svar, r)
		return sp
	}
	sp.Spurnad = "Kva ord manglar?"
	fyre, etter, ok := hol(c.Tekst, c.Ord)
	if !ok {
		fyre, etter = c.Tekst+" ", ""
	}
	sp.Fyre, sp.Etter = fyre, etter
	sp.Val = []Val{{Tekst: c.Svar, Rett: true}}
	for _, o := range avleidarar(c.Svar, b.ordtilfang(c), r) {
		sp.Val = append(sp.Val, Val{Tekst: o})
	}
	stokk(r, sp.Val)
	return sp
}

// ordtilfang er orda i akten eller grammatikk-delen kortet kom fraa.
func (b *Bibliotek) ordtilfang(c Kort) map[string]bool {
	ut := map[string]bool{}
	if e, ok := b.article(c.Bok); ok {
		ordI(e.Text(), ut)
		return ut
	}
	if bk := b.bok[c.Bok]; bk != nil {
		if c.Del >= 0 && c.Del < len(bk.Kapittel) {
			ordI(bk.Kapittel[c.Del].Tekst, ut)
		}
		return ut
	}
	if s := b.etter[c.Bok]; s != nil {
		if c.Del >= 0 && c.Del < len(s.Akter) {
			for _, bl := range s.Akter[c.Del].Blokker {
				ordI(bl.Tekst(), ut)
			}
		}
		return ut
	}
	if c.Del >= 0 && c.Del < len(b.verk.Delar) {
		for _, bl := range b.verk.Delar[c.Del].Blokker {
			ordI(bl.Tekst(), ut)
		}
	}
	return ut
}

// rolleval gjev den rette personen og tri andre or stykket, valde
// millom dei fem som talar mest: dei er dei ein kann forveksla.
func rolleval(s *tei.Stykke, namn string, r *rand.Rand) []Val {
	val := []Val{{Tekst: namn, Rett: true}}
	if s == nil {
		return val
	}
	var andre []*tei.Rolle
	for _, ro := range s.Roller {
		if ro.Namn != namn && ro.Replikkar > 0 {
			andre = append(andre, ro)
		}
	}
	sort.SliceStable(andre, func(i, j int) bool {
		return andre[i].Replikkar > andre[j].Replikkar
	})
	if len(andre) > 5 {
		andre = andre[:5]
	}
	stokk(r, andre)
	for i := 0; i < len(andre) && i < 3; i++ {
		val = append(val, Val{Tekst: andre[i].Namn})
	}
	stokk(r, val)
	return val
}

// lesartid er klokka no, med den tidssona lesaren er i. Nettlesaren
// segjer henne i ei informasjonskapsel (drakt.js), minutt aust for UTC;
// ein dag er difor ein dag der lesaren er, òg naar tenaren er ein annan
// stad.
func lesartid(r *http.Request) time.Time {
	no := drill.Now()
	c, err := r.Cookie("tenar-tz")
	if err != nil {
		return no
	}
	m, err := strconv.Atoi(c.Value)
	if err != nil || m < -14*60 || m > 14*60 {
		return no
	}
	return no.In(time.FixedZone("", m*60))
}

func vartIkkjeLagra(w http.ResponseWriter, err error) {
	log.Printf("lagring: %v", err)
	http.Error(w, "vart ikkje lagra", http.StatusInternalServerError)
}

func (b *Bibliotek) kortruter(mux *http.ServeMux,
	vis func(http.ResponseWriter, string, any)) {
	k := b.kort

	mux.HandleFunc("GET /kort", func(w http.ResponseWriter,
		r *http.Request) {
		vis(w, "kort.html", k.framgangNo(lesartid(r)))
	})

	mux.HandleFunc("GET /kort/neste", func(w http.ResponseWriter,
		r *http.Request) {
		vis(w, "spursmaal.html", b.neste())
	})

	mux.HandleFunc("POST /kort", func(w http.ResponseWriter,
		r *http.Request) {
		c, ok := b.nyttKort(r)
		if !ok {
			http.Error(w, "ugyldig kort", http.StatusBadRequest)
			return
		}
		if err := k.leggTil(c, lesartid(r)); err != nil {
			vartIkkjeLagra(w, err)
			return
		}
		svarJSON(w, map[string]any{"id": c.Id,
			"forfalne": k.forfalne()})
	})
}

// neste gjev det kortet som hev venta lengst, eller naar det neste
// kjem.
func (b *Bibliotek) neste() Spursmaal {
	var sp Spursmaal
	var c Kort
	b.kort.Look(func(s *drill.State) {
		id, ok := s.NextDue(drill.Now(), b.kort.brukeleg)
		if ok {
			c = b.kortAv(s.Info[id])
		} else if t, ok := s.Soonest(b.kort.brukeleg); ok {
			sp.Neste = drill.InWords(t)
		} else {
			sp.Tomt = true
		}
	})
	if c.Id == "" {
		return sp
	}
	rnd := rand.New(rand.NewSource(time.Now().UnixNano()))
	return b.spursmaal(c, rnd)
}

func svarJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("json: %v", err)
	}
}

// nyttKort les eit kort fraa skjemaet lesaren sender. Teksten til ein
// replikk tek me fraa stykket sjølv, ikkje fraa lesaren.
func (b *Bibliotek) nyttKort(r *http.Request) (Kort, bool) {
	c := Kort{
		Slag:  r.FormValue("slag"),
		Bok:   r.FormValue("bok"),
		Ord:   strings.TrimSpace(r.FormValue("ord")),
		Tekst: strings.TrimSpace(r.FormValue("tekst")),
	}
	c.Del, _ = strconv.Atoi(r.FormValue("del"))
	nr, _ := strconv.Atoi(r.FormValue("nr"))
	if b.model(c.Bok) == nil {
		return c, false
	}
	s, kven := b.etter[c.Bok], ""
	if s != nil && nr > 0 {
		bl, akt, ok := s.Finn(nr)
		if !ok {
			return c, false
		}
		c.Del, c.Tekst, c.Blokk = akt, bl.Tekst(), bl.Id
		if len(bl.Kven) > 0 {
			kven = bl.Kven[0]
		}
	} else if st, ok := b.findBlock(c.Bok,
		r.FormValue("blokk")); ok {
		c.Del, c.Blokk = st.Del, st.Bl.Id
	}
	switch c.Slag {
	case "replikk":
		if kven == "" || c.Tekst == "" {
			return c, false
		}
		c.Ord, c.Svar = "", s.RolleNamn(kven)
		c.Id = replikkortId(c.Bok, c.Blokk)
	case "ord":
		if c.Ord == "" || c.Tekst == "" {
			return c, false
		}
		c.Svar = strings.ToLower(c.Ord)
		c.Id = ordkortId(c.Bok, c.Ord)
	default:
		return c, false
	}
	return c, true
}
