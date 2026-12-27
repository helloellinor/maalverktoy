package main

// Katalogen yver lesaren sine eigne bøker. Ei bok er tung aa lesa (ho
// skal pakkast ut, setjast og faa id-ar), og med hundrad av deim tok det
// eit kvart minutt aa koma i gang. Difor held katalogen berre det hylla
// treng, i ei fil i kortmappa, og sjølve boki vert lesi fyrste gongen
// nokon opnar henne. Dei sist lesne vert verande i minnet.
//
// Katalogen er rekna ut av bøkene og kann kastast. Han held titlar og
// aldri tekst, men høyrer like fullt heime utanfor git, som bøkene.

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"aasen/internal/bok"
	"aasen/internal/epub"
)

// oversyn er det me veit um ei bok utan aa lesa henne.
type oversyn struct {
	// Fili er stigen, storleiken og tidi, og utgaava av tolken. Er noko
	// av det nytt, vert oversynet rekna ut paa nytt.
	Fili     string            `json:"file"`
	Hovud    epub.Bok          `json:"head"` // utan kapittel
	Maal     string            `json:"lang"` // «nn», «da», «en»; maalAv
	Kapittel []kapitteloversyn `json:"chapters"`
	Pakka    pakkehovud        `json:"package"`
	Colour   string            `json:"colour,omitempty"` // paa umslaget
	// Samling kjem berre fraa books.txt.
	Samling string `json:"-"`
	// OldSpelling er etter teksti (oldspelling.go) eller books.txt.
	OldSpelling bool `json:"-"`
}

type kapitteloversyn struct {
	Tittel string   `json:"title"`
	Namn   string   `json:"name"`
	Bolk   string   `json:"section,omitempty"`
	Side   int      `json:"page,omitempty"`
	Ord    int      `json:"words"`
	Tal    bool     `json:"number,omitempty"`
	Maal   []string `json:"langs,omitempty"`
	Cover  bool     `json:"cover,omitempty"`
	// PartPage: sida hev berre namnet paa bolken (Bolk).
	PartPage bool `json:"partPage,omitempty"`
}

// ord er kor lang boki er.
func (o *oversyn) ord() (n int) {
	for _, k := range o.Kapittel {
		n += k.Ord
	}
	return n
}

// lesiBok er ei bok i minnet.
type lesiBok struct {
	*epub.Bok
	Modell *bok.Bok
}

// eigaBok er éi av bøkene i katalogen. syn kann lesast utan laas; berre
// den som hev laasen, set det.
type eigaBok struct {
	fil epub.Fil
	syn atomic.Pointer[oversyn] // nil: ikkje utrekna enno
	// thumb er umslaget til hylla (front.go), naar nokon hev bede um det.
	thumb  atomic.Pointer[thumb]
	covers sync.Mutex // held medan eit umslag vert laga (covers.go)

	sync.Mutex
	raatt *oversyn // syn utan rettingane, slik det vert gøymt
	bok   *lesiBok // nil: ikkje i minnet
	feil  error
}

func (e *eigaBok) setSyn(o *oversyn) {
	e.raatt = o
	e.syn.Store(rettaOversyn(o, e.fil.Retting))
}

// minnemest er kor mange ord dei opna bøkene kann ha i hop. Ei bok tek
// um lag 100 byte ordet, so dette er kring 100 MB.
const minnemest = 1_000_000

// katalog held bøkene. nil er ein katalog utan bøker: ein ven hev ingi
// (friendView i auth.go).
type katalog struct {
	bøker []*eigaBok
	etter map[string]*eigaBok
	mappe string        // kortmappa, eller tomt
	klar  chan struct{} // stengd naar alle bøkene er rekna ut
	nr    atomic.Int64  // aukar naar eit oversyn er nytt

	sync.Mutex            // tek ein aldri fyrr laasen paa ei bok
	opna       []*eigaBok // den sist nytta sist
}

func (k *katalog) stig() string {
	return filepath.Join(k.mappe, "catalog.json")
}

// nyKatalog finn bøkene i mappone, og nyttar det som er gøymt um deim.
// Resten lyt reknast ut (rekn).
func nyKatalog(mappor []string, kortmappe string,
	teken func(id string) bool) *katalog {
	k := &katalog{etter: map[string]*eigaBok{}, mappe: kortmappe,
		klar: make(chan struct{})}
	gøymt := map[string]*oversyn{}
	if kortmappe != "" {
		if raatt, err := os.ReadFile(k.stig()); err == nil {
			if err := json.Unmarshal(raatt, &gøymt); err != nil {
				log.Printf("katalog: %v", err)
			}
		}
	}
	for _, mappe := range mappor {
		filer, feil := epub.Filer(mappe)
		if feil != nil {
			log.Printf("bøker: %v", feil)
		}
		for _, f := range filer {
			if k.etter[f.Id] != nil || teken(f.Id) {
				continue
			}
			e := &eigaBok{fil: f}
			if o := gøymt[f.Id]; o != nil && o.Fili == filmerke(f) {
				e.setSyn(o)
			}
			k.legg(e)
		}
		log.Printf("%d eigne bøker frå %s", len(filer), mappe)
	}
	return k
}

func (k *katalog) legg(e *eigaBok) {
	k.bøker = append(k.bøker, e)
	k.etter[e.fil.Id] = e
}

// katalogform skal aukast naar oversynet fær noko nytt som boki lyt
// lesast for, men pakka er den same.
const katalogform = 1

// filmerke skifter naar fili gjer det, eller naar tolken er ny.
func filmerke(f epub.Fil) string {
	ut := fmt.Sprintf("%d.%d.%d", epub.Versjon, pakkeform, katalogform)
	for _, s := range []string{f.Stig, f.Reserve} {
		if s == "" {
			continue
		}
		i, err := os.Stat(s)
		if err != nil {
			return ""
		}
		ut += fmt.Sprintf(" %s %d %d", s, i.Size(),
			i.ModTime().UnixNano())
	}
	// Maalet avgjer kva former pakka hev, so det kann ikkje rettast
	// etterpaa slik tittelen kann.
	if f.Retting.Maal != "" {
		ut += " " + f.Retting.Maal
	}
	// Tittelbladet er kjent paa tittelen, og yverskriftene laaner
	// bokstavane hans.
	if r := f.Retting; r.Tittel+r.Forfattar != "" {
		ut += fmt.Sprintf(" %q %q", r.Tittel, r.Forfattar)
	}
	return ut
}

// rettaOversyn er oversynet med det som er retta for hand. Det gøymde
// er slik boki sjølv segjer, so ei retting kann takast burt att.
func rettaOversyn(o *oversyn, r epub.Retting) *oversyn {
	ut := *o
	ut.Hovud.Rett(r)
	ut.Samling = r.Samling
	ut.OldSpelling, _ = isOldSpelling(o.Maal, o.Pakka.OldWords)
	if r.Spelling != "" {
		ut.OldSpelling = r.Spelling == "old"
	}
	return &ut
}

// rekn reknar ut dei oversyni som vantar, nokre um gongen, og skriv
// katalogen. Han kann gaa medan nokon les.
func (k *katalog) rekn() {
	defer close(k.klar)
	fyrr := time.Now()
	var vantar []*eigaBok
	for _, e := range k.bøker {
		if e.syn.Load() == nil {
			vantar = append(vantar, e)
		}
	}
	if len(vantar) == 0 {
		return
	}
	arbeid := make(chan *eigaBok)
	var vent sync.WaitGroup
	for range max(1, min(4, runtime.NumCPU()/2)) {
		vent.Add(1)
		go func() {
			defer vent.Done()
			for e := range arbeid {
				o, err := k.oversyn(e)
				if err != nil {
					log.Printf("bøker: %s: %v",
						e.fil.Id, err)
					continue
				}
				k.tellUnsure(e, o)
			}
		}()
	}
	for _, e := range vantar {
		arbeid <- e
	}
	close(arbeid)
	vent.Wait()
	k.gøym()
	// Utrekningi las kvar bok; det minnet skal attende.
	debug.FreeOSMemory()
	log.Printf("%d bøker nye i katalogen, %.1f s", len(vantar),
		time.Since(fyrr).Seconds())
}

// tellUnsure segjer ifraa um ei bok som hev nokre gamle ord, men ikkje
// mange nok, so nokon kann skriva «old» eller «new» i books.txt.
func (k *katalog) tellUnsure(e *eigaBok, o *oversyn) {
	_, unsure := isOldSpelling(o.Maal, o.Pakka.OldWords)
	if unsure && e.fil.Retting.Spelling == "" {
		log.Printf("spelling: %s: %.0f old words in 10,000, "+
			"taken as new", e.fil.Id, o.Pakka.OldWords)
	}
}

// oversyn gjev oversynet yver boki, og reknar det ut um det vantar.
func (k *katalog) oversyn(e *eigaBok) (*oversyn, error) {
	if o := e.syn.Load(); o != nil {
		return o, nil
	}
	e.Lock()
	defer e.Unlock()
	if e.syn.Load() == nil && e.feil == nil {
		_, e.feil = k.lesInn(e)
	}
	return e.syn.Load(), e.feil
}

// lesInn les boki av fili og set oversynet um det vantar. e er laast.
func (k *katalog) lesInn(e *eigaBok) (*lesiBok, error) {
	merke := filmerke(e.fil)
	b, err := e.fil.Les()
	if err != nil {
		return nil, err
	}
	o := e.raatt
	nytt := o == nil
	if nytt {
		o = &oversyn{Fili: merke, Maal: e.fil.Retting.Maal}
		if o.Maal == "" {
			o.Maal = maalAv(b)
		}
	}
	if danskNorskBok(b, o.Maal) {
		merkNyStaving(b)
	}
	spell := spellBook(b, o.Maal)
	if nytt {
		o.Hovud = *b
		o.Hovud.Kapittel = nil
		if b.Cover != nil {
			// Let fargen seg ikkje lesa, fær ryggen ein av sine.
			l, _ := epub.LookAt(e.fil.Stig, b.Cover.Src)
			o.Colour = l.Colour
			if o.Hovud.Trimmed = l.Width > 0; l.Width > 0 {
				c := *b.Cover
				c.Width, c.Height = l.Width, l.Height
				o.Hovud.Cover = &c
			}
		}
	}
	b.Rett(e.fil.Retting)
	l := &lesiBok{b, epubmodell(b, o.Maal)}
	if err := gjevIdar(l.Modell, k.mappe); err != nil {
		log.Printf("idar: %v", err)
	}
	spell(l.Modell)
	if nytt {
		o.Kapittel = kapitteloversyni(b)
		o.Pakka, err = pakkehovudet(l.Modell,
			former(l.Modell, func(m string) string {
				return eigaSlag(o.Maal, m)
			}))
		if err != nil {
			return nil, err
		}
		e.setSyn(o)
		k.nr.Add(1)
	}
	return l, nil
}

// vent ventar til alle bøkene er med. Ein telefon som fekk ei halv
// lista, kunde tru at resten var teken burt.
func (k *katalog) vent() {
	if k != nil && k.klar != nil {
		<-k.klar
	}
}

func (k *katalog) gøym() {
	if k.mappe == "" {
		return
	}
	ut := map[string]*oversyn{}
	for _, e := range k.bøker {
		e.Lock()
		if e.raatt != nil {
			ut[e.fil.Id] = e.raatt
		}
		e.Unlock()
	}
	raatt, err := json.Marshal(ut)
	if err == nil {
		err = writeAtomic(k.stig(), raatt)
	}
	if err != nil {
		log.Printf("katalog: %v", err)
	}
}

// hev segjer um boki finst, utan aa lesa henne.
func (k *katalog) hev(id string) bool {
	return k != nil && k.etter[id] != nil
}

// syn er oversynet yver boki med denne id-en, eller nil.
func (k *katalog) syn(id string) *oversyn {
	if !k.hev(id) {
		return nil
	}
	o, err := k.oversyn(k.etter[id])
	if err != nil {
		return nil
	}
	return o
}

// ferdige er oversyni som er klaare no. Det som enno vert rekna ut,
// kjem paa hylla naar det er ferdig.
func (k *katalog) ferdige() (ut []*oversyn) {
	if k == nil {
		return nil
	}
	for _, e := range k.bøker {
		if o := e.syn.Load(); o != nil {
			ut = append(ut, o)
		}
	}
	slices.SortStableFunc(ut, func(a, b *oversyn) int {
		if c := strings.Compare(a.Hovud.Forfattar,
			b.Hovud.Forfattar); c != 0 {
			return c
		}
		return strings.Compare(a.Hovud.Tittel, b.Hovud.Tittel)
	})
	return ut
}

// utgaava skifter naar fleire bøker er klaare til hylla.
func (k *katalog) utgaava() int64 {
	if k == nil {
		return 0
	}
	return k.nr.Load()
}

// les gjev heile boki, or minnet eller or fili. nil: ho finst ikkje.
func (k *katalog) les(id string) *lesiBok {
	if !k.hev(id) {
		return nil
	}
	e := k.etter[id]
	e.Lock()
	if e.bok == nil && e.feil == nil {
		e.bok, e.feil = k.lesInn(e)
		if e.feil != nil {
			log.Printf("bøker: %s: %v", id, e.feil)
		}
	}
	b := e.bok
	e.Unlock()
	if b != nil {
		k.nytta(e)
	}
	return b
}

// nytta set boki sist i rekkja, og slepper dei som er lengst ute naar
// det vert for mykje i minnet.
func (k *katalog) nytta(e *eigaBok) {
	k.Lock()
	k.opna = slices.DeleteFunc(k.opna, func(x *eigaBok) bool {
		return x == e
	})
	k.opna = append(k.opna, e)
	ord := 0
	var ut []*eigaBok
	for i := len(k.opna) - 1; i >= 0; i-- {
		x := k.opna[i]
		if ord += x.lengd(); ord > minnemest && x != e {
			ut = append(ut, k.opna[:i+1]...)
			k.opna = slices.Clone(k.opna[i+1:])
			break
		}
	}
	k.Unlock()
	for _, x := range ut {
		x.Lock()
		if x.fil.Stig != "" { // ei bok utan fil finst berre her
			x.bok = nil
		}
		x.Unlock()
	}
}

func (e *eigaBok) lengd() int {
	if o := e.syn.Load(); o != nil {
		return o.ord()
	}
	return 0
}

func kapitteloversyni(b *epub.Bok) (ut []kapitteloversyn) {
	for _, k := range b.Kapittel {
		o := kapitteloversyn{Tittel: k.Tittel, Namn: k.Namn(),
			Bolk: k.Bolk, Side: k.Side, Ord: ordtal(k.Tekst),
			Tal: k.BerreTal(), Cover: k.Cover,
			PartPage: k.PartPage}
		for _, m := range k.Maal {
			if m != "" {
				o.Maal = append(o.Maal, m)
			}
		}
		ut = append(ut, o)
	}
	return ut
}

// eigaSlag er kva ordbøker som svarar i ei bok paa maalet hennar; ei
// blokk paa eit anna maal hev sine eigne.
func eigaSlag(bokmaal, maal string) string {
	if _, ok := kjeldeRekkje[maal]; ok {
		return maal
	}
	return bokmaalslag(bokmaal)
}
