package main

// Leseplassen: kvar lesaren er i kvar bok, og korleis hylla skal syna
// seg for honom. Han ligg i mappa til lesaren (loadOwn i auth.go), so
// telefonen held fram der datamaskina slapp, og kvar lesar hev sin.

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// lesestad er bokmerket i éi bok.
type lesestad struct {
	Del   int       `json:"del"`          // indeks i hyllebok.Delar
	Merke string    `json:"merke"`        // ankeret i delen: «r812»
	Blokk string    `json:"blokk"`        // id-en til blokki, um kjend
	Brok  float64   `json:"brok"`         // kor langt inn i delen, 0–1
	Nr    int       `json:"nr,omitempty"` // side, § eller strofe
	Tid   time.Time `json:"tid"`
	// Parts er kor mange delar boki hadde daa staden vart sett.
	Parts int `json:"parts,omitempty"`
}

type leseplassar struct {
	sync.Mutex `json:"-"`
	sti        string
	Bok        map[string]lesestad `json:"bok"`
	// Vis er «hylle», «covers» eller «liste».
	Vis string `json:"view"`
	// Liste er det same fraa den tidi det berre fanst tvo visingar.
	Liste bool `json:"liste,omitempty"`
	// «order»: det som stod under «sort», vart valt daa heimesida hadde
	// ei hylle per forfattar, og skal ikkje gøyma samlingane.
	Sort string `json:"order"`
	// By er kva hyllone er: samling, forfattar, tid eller maal.
	By string `json:"by,omitempty"`
}

func lesLeseplassar(mappe string) *leseplassar {
	l := &leseplassar{sti: filepath.Join(mappe, "leseplass.json")}
	if raatt, err := os.ReadFile(l.sti); err == nil {
		if err := json.Unmarshal(raatt, l); err != nil {
			log.Printf("leseplass: %v", err)
		}
	}
	if l.Liste && l.Vis == "" {
		l.Vis = visListe
	}
	l.Liste = false
	if l.Bok == nil {
		l.Bok = map[string]lesestad{}
	}
	return l
}

func (l *leseplassar) hent(bok string) *lesestad {
	l.Lock()
	defer l.Unlock()
	if s, ok := l.Bok[bok]; ok {
		return &s
	}
	return nil
}

// place er leseplassen i boki. Hev ho fenge fleire eller færre delar
// sidan sist, vert staden flutt dit blokki stend no.
func (b *Bibliotek) place(bk *hyllebok) *lesestad {
	s := b.plass.hent(bk.Id)
	if s == nil || s.Parts == len(bk.Delar) {
		return s
	}
	s.Parts = len(bk.Delar)
	if at, ok := b.findBlock(bk.Id, s.Blokk); ok && at.Del != s.Del {
		s.Del, s.Merke = at.Del, s.Blokk
		s.Brok = b.model(bk.Id).Delar[at.Del].Before(s.Blokk)
	}
	s.Del = min(s.Del, max(0, len(bk.Delar)-1))
	if err := b.plass.endra(func() {
		// Lesaren kann hava lese vidare imedan.
		if b.plass.Bok[bk.Id].Tid.Equal(s.Tid) {
			b.plass.Bok[bk.Id] = *s
		}
	}); err != nil {
		log.Printf("leseplass: %v", err)
	}
	return s
}

// endra gjer ei endring og skriv fili.
func (l *leseplassar) endra(gjer func()) error {
	l.Lock()
	defer l.Unlock()
	gjer()
	raatt, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(l.sti, raatt)
}

// Prosent er kor langt inn i boki staden er.
func (bk *hyllebok) Prosent(s *lesestad) int {
	if s == nil || bk.Ord == 0 {
		return 0
	}
	fyre := 0.0
	for i, d := range bk.Delar {
		if i < s.Del {
			fyre += float64(d.Ord)
		} else if i == s.Del {
			fyre += float64(d.Ord) * s.Brok
		}
	}
	return int(100*fyre/float64(bk.Ord) + 0.5)
}

// Her er namnet paa staden, med nummeret slik boki sjølv tel: «Tredje
// akt», «Håvamål, strofe 76», «§ 10 · Lydlære», «Kapittel 4,
// side 24».
func (bk *hyllebok) Her(s *lesestad) string {
	if s == nil || s.Del >= len(bk.Delar) {
		return ""
	}
	namn, nr := bk.Delar[s.Del].Namn, strconv.Itoa(s.Nr)
	switch {
	case s.Nr == 0:
		return namn
	case bk.Id == grammatikkId:
		// «Første Afdeling · Lydlære» er langt; det siste er nok.
		if _, etter, ok := strings.Cut(namn, " · "); ok {
			namn = etter
		}
		return "§ " + nr + " · " + namn
	case strings.HasPrefix(bk.Delar[s.Del].Merk, "s. "):
		return namn + ", side " + nr
	}
	return namn + ", strofe " + nr
}

// Attende er lenkja til staden.
func (bk *hyllebok) Attende(s *lesestad) string {
	if s == nil || s.Del >= len(bk.Delar) {
		return bk.Lenkja
	}
	l := bk.Delar[s.Del].Lenkja
	if s.Merke != "" {
		l += "#" + s.Merke
	}
	return l
}

// sistlese er eitt av korti øvst i biblioteket.
type sistlese struct {
	*hyllebok
	Stad *lesestad
	Read readable
}

// Short er tittelen utan undertittel, so korti er like høge.
func (s sistlese) Short() string { return ryggtittel(s.Rund()) }

// homeSpines er dei tri bøkene paa knappen heim: dei lesaren sist las, og
// elles dei fyrste paa hylla. Kvart verk stend éin gong, i den utgaava
// hylla syner (editions.go).
func (b *Bibliotek) homeSpines() []*hyllebok {
	verk := b.hylla().verk
	var rekkja, ut []*hyllebok
	for _, s := range b.sisteBøker(3) {
		for _, bk := range verk {
			if bk.work == s.work && !slices.Contains(rekkja, bk) {
				rekkja = append(rekkja, bk)
			}
		}
	}
	for _, bk := range verk {
		if len(rekkja) < 3 && !slices.Contains(rekkja, bk) {
			rekkja = append(rekkja, bk)
		}
	}
	for _, bk := range rekkja {
		ut = append(ut, b.shown(bk))
	}
	return ut
}

// sisteBøker gjev dei n bøkene lesaren sist hadde oppe.
func (b *Bibliotek) sisteBøker(n int) []sistlese {
	var ut []sistlese
	read := b.readMarks()
	for _, bk := range b.hylla().bøker {
		if s := b.place(bk); s != nil {
			ut = append(ut, sistlese{bk, s, read.edition(bk)})
		}
	}
	sort.SliceStable(ut, func(i, j int) bool {
		return ut[i].Stad.Tid.After(ut[j].Stad.Tid)
	})
	return ut[:min(n, len(ut))]
}

// reMerke: eit gamalt anker («r812», «p112», «t3-5»), nummeret i arket
// («b12»), eller id-en til blokki («a3.b17»).
var reMerke = regexp.MustCompile(
	`^([a-z]{1,4}\d{1,5}(-\d{1,3})?|a\d{1,4}\.b\d{1,6})$`)

// dagen er det lengste ei sending um leseplassen kann vera gamal, i ms.
const dagen = 24 * 60 * 60 * 1000

func (b *Bibliotek) plassruter(mux *http.ServeMux) {
	lagra := func(w http.ResponseWriter, err error) {
		if err != nil {
			log.Printf("leseplass: %v", err)
			http.Error(w, "vart ikkje lagra",
				http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
	mux.HandleFunc("POST /leseplass", func(w http.ResponseWriter,
		r *http.Request) {
		bk := b.anyBook(r.FormValue("bok"))
		if bk == nil {
			http.NotFound(w, r)
			return
		}
		del, e1 := strconv.Atoi(r.FormValue("del"))
		brok, e2 := strconv.ParseFloat(r.FormValue("brok"), 64)
		merke := r.FormValue("merke")
		if e1 != nil || e2 != nil || del < 0 ||
			del >= len(bk.Delar) || !(brok >= 0 && brok <= 1) ||
			merke != "" && !reMerke.MatchString(merke) {
			http.Error(w, "ugild stad", http.StatusBadRequest)
			return
		}
		nr, _ := strconv.Atoi(r.FormValue("nr"))
		blokk := r.FormValue("blokk")
		if _, ok := b.findBlock(bk.Id, blokk); !ok {
			blokk = ""
		}
		// Tidi er daa lesaren rulla, etter klokka her. Ein nyare stad
		// fraa ein annan skjerm vert ståande.
		ago, _ := strconv.ParseInt(r.FormValue("ago"), 10, 64)
		tid := time.Now().Add(-time.Duration(
			min(max(0, ago), dagen)) * time.Millisecond)
		lagra(w, b.plass.endra(func() {
			if b.plass.Bok[bk.Id].Tid.After(tid) {
				return
			}
			b.plass.Bok[bk.Id] = lesestad{Del: del, Merke: merke,
				Blokk: blokk, Brok: brok, Nr: max(0, nr),
				Tid: tid, Parts: len(bk.Delar)}
		}))
	})
	// Korleis hylla syner seg: visingi og rekkjefylgja.
	mux.HandleFunc("POST /hylla", func(w http.ResponseWriter,
		r *http.Request) {
		s, vis := r.FormValue("sort"), r.FormValue("vis")
		by := r.FormValue("by")
		if !gildSort(s) || !gildVis(vis) || !validBy(by) {
			http.Error(w, "ukjend rekkjefylgja eller vising",
				http.StatusBadRequest)
			return
		}
		lagra(w, b.plass.endra(func() {
			b.plass.Vis, b.plass.Sort, b.plass.By = vis, s, by
		}))
	})
}
