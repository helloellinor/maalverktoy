package main

// /api/v1: bøkene og loggen som data, til telefonen og til denne lesaren
// naar han hev vore utan nett. Vegane stend i b.ruter, so ein ven fær
// sine eigne bøker og sin eigen logg, og ikkje meir. Porten (auth.go)
// slepper lyklane til telefonane inn her og ingen annan stad.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"aasen/internal/drill"
)

type bokpost struct {
	Id     string `json:"id"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	Author string `json:"author"`
	Lang   string `json:"lang"`
	Year   int    `json:"year,omitempty"`
	Rev    string `json:"rev"`
	Bytes  int    `json:"bytes"`
}

const (
	storstSending = 1 << 20        // byte i éi sending av hendingar
	klokkeslark   = 48 * time.Hour // kor langt fram ei klokka fær gaa
)

func (b *Bibliotek) apiruter(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/library", func(w http.ResponseWriter,
		r *http.Request) {
		ut := []bokpost{}
		for _, h := range b.hylla().bøker {
			m := b.modell[h.Id]
			p, err := b.pakka(h.Id)
			if err != nil || p == nil {
				log.Printf("pakke %s: %v", h.Id, err)
				continue
			}
			ut = append(ut, bokpost{m.Id, m.Slag, h.Rund(), m.Forf,
				m.Maal, m.Aar, p.Rev, len(p.Zip)})
		}
		svarJSON(w, ut)
	})

	mux.HandleFunc("GET /api/v1/books/{fil}", func(
		w http.ResponseWriter, r *http.Request) {
		id, ok := strings.CutSuffix(r.PathValue("fil"), ".zip")
		if !ok {
			http.NotFound(w, r)
			return
		}
		p, err := b.pakka(id)
		if err != nil {
			log.Printf("pakke %s: %v", id, err)
			http.Error(w, "no package",
				http.StatusInternalServerError)
			return
		}
		if p == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("ETag", `"`+p.Rev+`"`)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(p.Zip))
	})

	mux.HandleFunc("GET /api/v1/log", func(w http.ResponseWriter,
		r *http.Request) {
		have, err := lesHave(r.URL.Query().Get("have"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b.samstellPlass()
		dev, err := b.kort.Device()
		if err != nil {
			vartIkkjeLagra(w, err)
			return
		}
		svarJSON(w, map[string]any{"dev": dev,
			"events": b.kort.Since(have)})
	})

	mux.HandleFunc("POST /api/v1/log", b.taImotLogg)
}

// lesHave les «heim:902,phone:184».
func lesHave(s string) (map[string]int, error) {
	ut := map[string]int{}
	for _, d := range strings.Split(s, ",") {
		if d == "" {
			continue
		}
		i := strings.LastIndexByte(d, ':')
		if i < 1 {
			return nil, errors.New("have: want dev:seq,…")
		}
		n, err := strconv.Atoi(d[i+1:])
		if err != nil || n < 0 {
			return nil, errors.New("have: want dev:seq,…")
		}
		ut[d[:i]] = n
	}
	return ut, nil
}

func (b *Bibliotek) taImotLogg(w http.ResponseWriter, r *http.Request) {
	var inn struct {
		Events []json.RawMessage `json:"events"`
	}
	raatt, err := io.ReadAll(http.MaxBytesReader(w, r.Body,
		storstSending))
	if err != nil {
		http.Error(w, "too much at once",
			http.StatusRequestEntityTooLarge)
		return
	}
	if err := json.Unmarshal(raatt, &inn); err != nil {
		http.Error(w, "invalid", http.StatusBadRequest)
		return
	}
	var hendingar []drill.Event
	for i, l := range inn.Events {
		e, err := drill.ParseEvent(l)
		if err != nil {
			http.Error(w, fmt.Sprintf("event %d: %v", i, err),
				http.StatusBadRequest)
			return
		}
		hendingar = append(hendingar, e)
	}
	var ugild *ugildHending
	err = b.kort.Merge(hendingar, sjekkHending)
	svar := map[string]any{"have": b.kort.Have()}
	switch {
	case errors.As(err, &ugild):
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	case errors.Is(err, drill.ErrGap):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(svar)
		return
	case err != nil:
		vartIkkjeLagra(w, err)
		return
	}
	b.samstellPlass()
	svar["progress"] = b.kort.framgangNo(lesartid(r))
	svarJSON(w, svar)
}

type ugildHending struct {
	dev string
	seq int
	kva string
}

func (u *ugildHending) Error() string {
	return fmt.Sprintf("event %s:%d: %s", u.dev, u.seq, u.kva)
}

// sjekkHending er det loggen sjølv ikkje kann vita: at klokka ikkje er
// langt framum, og at kortet heiter det det skal.
func sjekkHending(e drill.Event) error {
	nei := func(kva string) error {
		return &ugildHending{e.Dev, e.Seq, kva}
	}
	if e.T.After(drill.Now().Add(klokkeslark)) {
		return nei("from the future")
	}
	if e.Type != drill.CardAdd || !e.Known() {
		return nil
	}
	id := ordkortId(e.Book, e.Form)
	if e.Kind == drill.Line {
		id = replikkortId(e.Book, e.Block)
	}
	if soundCards[e.Kind] {
		id = soundCardId(e)
	}
	if e.Card != id {
		return nei("the card is called " + id)
	}
	return nil
}

// samstellPlass legg leseplassane her og i loggen i hop: den nyaste
// gjeld, same kvar han kom ifraa. Rullingi vert ikkje loggførd; staden
// gjeng i loggen fyrst naar nokon spyr etter honom.
func (b *Bibliotek) samstellPlass() {
	var ilogg map[string]drill.Event
	b.kort.Look(func(s *drill.State) {
		ilogg = map[string]drill.Event{}
		for id, e := range s.Places {
			ilogg[id] = e
		}
	})
	var nye []drill.Event
	hit := map[string]lesestad{}
	for _, bk := range b.hylla().bøker {
		e, finst := ilogg[bk.Id]
		s := b.plass.hent(bk.Id)
		switch {
		case s != nil && (!finst || s.Tid.After(e.T)):
			nye = append(nye, drill.Event{T: s.Tid,
				Type: drill.Place, Book: bk.Id,
				Part: delId(s.Del), Block: s.Blokk, Frac: s.Brok, N: s.Nr})
		case finst && (s == nil || e.T.After(s.Tid)):
			if ny, ok := b.stadAv(e); ok {
				hit[bk.Id] = ny
			}
		}
	}
	slices.SortFunc(nye, func(x, y drill.Event) int {
		return x.T.Compare(y.T)
	})
	if err := b.kort.Add(nye...); err != nil {
		log.Printf("leseplass til loggen: %v", err)
	}
	if len(hit) == 0 {
		return
	}
	if err := b.plass.endra(func() {
		for id, s := range hit {
			b.plass.Bok[id] = s
		}
	}); err != nil {
		log.Printf("leseplass: %v", err)
	}
}

// stadAv er staden i ei hending. Blokki gjeld framum delen, for delane
// kann verta flytte naar ei bok vert lesi inn paa nytt.
func (b *Bibliotek) stadAv(e drill.Event) (lesestad, bool) {
	s := lesestad{Del: delNr(e.Part), Brok: e.Frac, Nr: max(0, e.N),
		Tid: e.T}
	if st, ok := b.modell.finn(e.Book, e.Block); ok {
		s.Del, s.Blokk, s.Merke = st.Del, e.Block, e.Block
	}
	bk := b.hylla().etter[e.Book]
	return s, bk != nil && s.Del >= 0 && s.Del < len(bk.Delar)
}
