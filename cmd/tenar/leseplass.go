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
}

type leseplassar struct {
	sync.Mutex `json:"-"`
	sti        string
	Bok        map[string]lesestad `json:"bok"`
	Liste      bool                `json:"liste"` // lista for hylla
	Sort       string              `json:"sort"`
}

func lesLeseplassar(mappe string) *leseplassar {
	l := &leseplassar{sti: filepath.Join(mappe, "leseplass.json")}
	if raatt, err := os.ReadFile(l.sti); err == nil {
		if err := json.Unmarshal(raatt, l); err != nil {
			log.Printf("leseplass: %v", err)
		}
	}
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
// akt», «Håvamål, strofe 76», «§ 10 · Lydlære», «I · 4, side 24».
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
}

// sisteBøker gjev dei n bøkene lesaren sist hadde oppe.
func (b *Bibliotek) sisteBøker(n int) []sistlese {
	var ut []sistlese
	for _, bk := range b.hylla().bøker {
		if s := b.plass.hent(bk.Id); s != nil {
			ut = append(ut, sistlese{bk, s})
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
		lagra(w, b.plass.endra(func() {
			b.plass.Bok[bk.Id] = lesestad{Del: del, Merke: merke,
				Blokk: blokk, Brok: brok, Nr: max(0, nr),
				Tid: time.Now()}
		}))
	})
	// Korleis hylla syner seg: hylle eller liste, og rekkjefylgja.
	mux.HandleFunc("POST /hylla", func(w http.ResponseWriter,
		r *http.Request) {
		s := r.FormValue("sort")
		if !gildSort(s) {
			http.Error(w, "ukjend rekkjefylgja",
				http.StatusBadRequest)
			return
		}
		lagra(w, b.plass.endra(func() {
			b.plass.Liste = r.FormValue("vis") == "liste"
			b.plass.Sort = s
		}))
	})
}
