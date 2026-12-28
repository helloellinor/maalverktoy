package main

// Visingi: korleis ei bok vert synt. Ei tvimaalt bok stend saman (par
// ved par), eller med berre det eine maalet. Valet høyrer til boki og
// ligg hjaa tenaren, so telefonen og datamaskina syner det same.

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// Dei tri visingane av ei tvimaalt bok.
const (
	visSaman  = "saman"
	visFyrste = "fyrste"
	visAndre  = "andre"
)

type visingar struct {
	sync.Mutex
	sti string
	bok map[string]string // bokid -> vising
}

func lesVisingar(mappe string) *visingar {
	v := &visingar{sti: filepath.Join(mappe, "vising.json"),
		bok: map[string]string{}}
	if raatt, err := os.ReadFile(v.sti); err == nil {
		if err := json.Unmarshal(raatt, &v.bok); err != nil {
			log.Printf("vising: %v", err)
		}
	}
	if v.bok == nil {
		v.bok = map[string]string{}
	}
	return v
}

func (v *visingar) hent(bok string) string {
	v.Lock()
	defer v.Unlock()
	if s := v.bok[bok]; s != "" {
		return s
	}
	return visSaman
}

func (v *visingar) set(bok, vising string) error {
	v.Lock()
	defer v.Unlock()
	v.bok[bok] = vising
	raatt, err := json.MarshalIndent(v.bok, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(v.sti, raatt)
}

// visval er ein knapp i veljaren.
type visval struct {
	Verdi, Namn string
	Vald        bool
}

var maalnamn = map[string]string{"non": "Norrønt", "nn": "Nynorsk",
	"nb": "Bokmål", "en": "Engelsk", "de": "Tysk", "la": "Latin",
	"grc": "Gresk", "da": "Dansk", "sv": "Svensk", "fr": "Fransk",
	"nl": "Nederlandsk"}

// maalnamnet gjev koden sjølv for eit maal me ikkje hev namn paa.
func maalnamnet(maal string) string {
	if n := maalnamn[maal]; n != "" {
		return n
	}
	return maal
}

func visval3(maal [2]string, no string) []visval {
	return []visval{
		{visSaman, "Saman", no == visSaman},
		{visFyrste, maalnamn[maal[0]], no == visFyrste},
		{visAndre, maalnamn[maal[1]], no == visAndre},
	}
}

// POST /bok/{id}/vising med vising=saman|fyrste|andre. Skjemaet verkar
// utan skript òg: daa kjem lesaren attende til kapitlet.
func (b *Bibliotek) visingrute(mux *http.ServeMux, g base) {
	mux.HandleFunc("POST /bok/{id}/vising", func(w http.ResponseWriter,
		r *http.Request) {
		id := r.PathValue("id")
		if !b.egne.hev(id) {
			http.NotFound(w, r)
			return
		}
		val := r.FormValue("vising")
		switch val {
		case visSaman, visFyrste, visAndre:
		default:
			http.Error(w, "ukjend vising", http.StatusBadRequest)
			return
		}
		if err := b.vising.set(id, val); err != nil {
			log.Printf("vising: %v", err)
			http.Error(w, "vart ikkje lagra",
				http.StatusInternalServerError)
			return
		}
		sti := "/bok/" + id
		if nr := r.FormValue("nr"); erTal(nr) {
			sti += "/" + nr
		}
		http.Redirect(w, r, g.veg(sti), http.StatusSeeOther)
	})
}

func erTal(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}
