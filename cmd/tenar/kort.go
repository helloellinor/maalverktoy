package main

// Korta. Eitt trykk legg eit ord eller ein replikk i kortstokken, med
// staden i teksten. Gehør sin drill (internal/drill, FSRS) set dei upp
// til repetisjon, og øvingi fylgjer reglane hans: svaret tel paa
// trykket, gult fyrr svaret, grønt og raudt fyrst etter.
//
//	ord-kort:      replikken med eit hol der ordet stod; vel 1 av 4
//	replikk-kort:  «Kven seier dette?»; vel personen

import (
	"encoding/json"
	"log"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"aasen/internal/drill"
	"aasen/internal/tei"
)

// Kort er innhaldet i eitt kort. Planlegginga (FSRS) ligg i drill.
type Kort struct {
	Id    string    `json:"id"`
	Slag  string    `json:"slag"` // «ord» eller «replikk»
	Bok   string    `json:"bok"`  // «grammatik» eller stykke-id
	Del   int       `json:"del"`  // akt (fraa 0) eller grammatikk-del
	Nr    int       `json:"nr,omitempty"`
	Ord   string    `json:"ord,omitempty"`
	Tekst string    `json:"tekst"`          // replikken eller setningi
	Kven  string    `json:"kven,omitempty"` // rolle-id, replikk-kort
	Skapt time.Time `json:"skapt"`
}

type kortstokk struct {
	sync.Mutex
	mappe    string
	innhald  map[string]Kort
	planar   *drill.CardStore
	framgang *drill.Progress
}

const kortfil = "kortstokk.json"

func lesKortstokk(mappe string) *kortstokk {
	k := &kortstokk{
		mappe:    mappe,
		innhald:  map[string]Kort{},
		planar:   drill.LoadCards(mappe),
		framgang: drill.LoadProgress(mappe),
	}
	raatt, err := os.ReadFile(filepath.Join(mappe, kortfil))
	if err == nil {
		if err := json.Unmarshal(raatt, &k.innhald); err != nil {
			log.Printf("kort: %v", err)
		}
	}
	return k
}

func (k *kortstokk) lagre() {
	raatt, err := json.MarshalIndent(k.innhald, "", "  ")
	if err != nil {
		log.Printf("kort: %v", err)
		return
	}
	if err := os.MkdirAll(k.mappe, 0o755); err != nil {
		log.Printf("kort: %v", err)
		return
	}
	sti := filepath.Join(k.mappe, kortfil)
	if err := os.WriteFile(sti+".tmp", raatt, 0o644); err != nil {
		log.Printf("kort: %v", err)
		return
	}
	if err := os.Rename(sti+".tmp", sti); err != nil {
		log.Printf("kort: %v", err)
	}
}

func (k *kortstokk) finst(id string) bool {
	_, ok := k.innhald[id]
	return ok
}

func (k *kortstokk) forfalne() int {
	k.Lock()
	defer k.Unlock()
	return k.planar.DueCount(drill.Now(), k.finst)
}

// leggTil legg kortet i stokken, um det ikkje alt er der.
func (k *kortstokk) leggTil(c Kort) {
	k.Lock()
	defer k.Unlock()
	if _, ok := k.innhald[c.Id]; !ok {
		k.innhald[c.Id] = c
		k.lagre()
	}
	k.planar.IntroduceID(c.Id)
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

func (k *kortstokk) framgangNo() Framgang {
	p := k.framgang
	p.RollDay()
	return Framgang{
		Stjerner: p.Stars, Dagar: p.StreakDays,
		Maal: drill.DailyGoal, Gjort: p.GoalDone,
		Forfalne: k.planar.DueCount(drill.Now(), k.finst),
	}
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
	} else if bk := b.anyBook(c.Bok); bk != nil {
		sp.Stad = bk.Tittel
		if c.Del >= 0 && c.Del < len(bk.Kapittel) {
			sp.Stad += " · " + bk.Kapittel[c.Del].Tittel
		}
	} else {
		sp.Stad = b.verk.Tittel
	}
	if c.Slag == "replikk" {
		sp.Spurnad = "Kven seier dette?"
		sp.Fyre = c.Tekst
		sp.Val = rolleval(s, c.Kven, r)
		return sp
	}
	sp.Spurnad = "Kva ord manglar?"
	fyre, etter, ok := hol(c.Tekst, c.Ord)
	if !ok {
		fyre, etter = c.Tekst+" ", ""
	}
	sp.Fyre, sp.Etter = fyre, etter
	sp.Val = []Val{{Tekst: strings.ToLower(c.Ord), Rett: true}}
	for _, o := range avleidarar(c.Ord, b.ordtilfang(c), r) {
		sp.Val = append(sp.Val, Val{Tekst: o})
	}
	stokk(r, sp.Val)
	return sp
}

// ordtilfang er orda i akten eller grammatikk-delen kortet kom fraa.
func (b *Bibliotek) ordtilfang(c Kort) map[string]bool {
	ut := map[string]bool{}
	if bk := b.anyBook(c.Bok); bk != nil {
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
func rolleval(s *tei.Stykke, kven string, r *rand.Rand) []Val {
	if s == nil {
		return nil
	}
	val := []Val{{Tekst: s.RolleNamn(kven), Rett: true}}
	var andre []*tei.Rolle
	for _, ro := range s.Roller {
		if ro.Id != kven && ro.Replikkar > 0 &&
			ro.Namn != val[0].Tekst {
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

// Svar er éi lina i svarloggen (svar.jsonl), den raae loggen
// oversyn §4.5 ber um.
type Svar struct {
	Time   time.Time `json:"time"`
	Id     string    `json:"id"`
	Rett   bool      `json:"rett"`
	Valt   string    `json:"valt"`
	Millis int       `json:"millis"`
	Grade  int       `json:"grade"`
}

// tenkjetid er tida eit rett svar kann ta fyrr det tel som Hard, som
// i Gehør (10 sekund).
const tenkjetid = 10 * time.Second

// grad gjev FSRS-graden slik Gehør gjev han.
func grad(rett bool, ms int) drill.Rating {
	switch {
	case !rett:
		return drill.Again
	case time.Duration(ms)*time.Millisecond > tenkjetid:
		return drill.Hard
	}
	return drill.Good
}

func (b *Bibliotek) kortruter(mux *http.ServeMux,
	vis func(http.ResponseWriter, string, any)) {
	k := b.kort

	mux.HandleFunc("GET /kort", func(w http.ResponseWriter,
		r *http.Request) {
		k.Lock()
		f := k.framgangNo()
		k.Unlock()
		vis(w, "kort.html", f)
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
		k.leggTil(c)
		svarJSON(w, map[string]any{"id": c.Id,
			"forfalne": k.forfalne()})
	})

	mux.HandleFunc("POST /kort/svar", func(w http.ResponseWriter,
		r *http.Request) {
		id := r.FormValue("id")
		rett := r.FormValue("rett") == "1"
		ms, _ := strconv.Atoi(r.FormValue("ms"))
		k.Lock()
		defer k.Unlock()
		if !k.finst(id) {
			http.Error(w, "ukjent kort", http.StatusNotFound)
			return
		}
		g := grad(rett, ms)
		k.planar.Review(id, g)
		k.planar.Log(Svar{Time: drill.Now(), Id: id, Rett: rett,
			Valt: r.FormValue("valt"), Millis: ms, Grade: int(g)})
		if rett {
			k.framgang.CountRight(10)
		}
		svarJSON(w, k.framgangNo())
	})
}

// neste gjev det kortet som hev venta lengst, eller naar det neste
// kjem.
func (b *Bibliotek) neste() Spursmaal {
	k := b.kort
	k.Lock()
	id, ok := k.planar.NextDue(drill.Now(), k.finst)
	if !ok {
		var sp Spursmaal
		if t, finst := k.planar.Soonest(k.finst); finst {
			sp.Neste = drill.InWords(t)
		} else {
			sp.Tomt = true
		}
		k.Unlock()
		return sp
	}
	c := k.innhald[id]
	k.Unlock()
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
		Skapt: drill.Now(),
	}
	c.Del, _ = strconv.Atoi(r.FormValue("del"))
	c.Nr, _ = strconv.Atoi(r.FormValue("nr"))
	s := b.etter[c.Bok]
	switch {
	case s != nil && c.Nr > 0:
		bl, akt, ok := s.Finn(c.Nr)
		if !ok {
			return c, false
		}
		c.Del, c.Tekst = akt, bl.Tekst()
		if len(bl.Kven) > 0 {
			c.Kven = bl.Kven[0]
		}
	case s == nil && c.Bok != "grammatik" && b.anyBook(c.Bok) == nil:
		return c, false
	}
	switch c.Slag {
	case "replikk":
		if c.Kven == "" || c.Tekst == "" {
			return c, false
		}
		c.Ord = ""
		c.Id = "replikk/" + c.Bok + "/" + strconv.Itoa(c.Nr)
	case "ord":
		if c.Ord == "" || c.Tekst == "" {
			return c, false
		}
		c.Id = "ord/" + c.Bok + "/" + strings.ToLower(c.Ord)
	default:
		return c, false
	}
	return c, true
}
