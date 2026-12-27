package main

// /api/v1: bøkene og loggen som data, til telefonen og til denne lesaren
// naar han hev vore utan nett. Vegane stend i b.ruter, so ein ven fær
// sine eigne bøker og sin eigen logg, og ikkje meir. Porten (auth.go)
// slepper lyklane til telefonane inn her og ingen annan stad.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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
	// Hylla boki stend paa, og det ho kallar seg sjølv («Roman»).
	Collection string `json:"collection,omitempty"`
	Genre      string `json:"genre,omitempty"`
	// Verket, det same for alle utgaavone, og namnet paa denne utgaava
	// naar verket hev fleire (editions.go).
	Work    string `json:"work,omitempty"`
	Edition string `json:"edition,omitempty"`

	// OldSpelling: teksti er i eldre rettskriving enn den i dag
	// (oldspelling.go).
	OldSpelling bool `json:"oldSpelling,omitempty"`

	Rev   string `json:"rev"`
	Bytes int    `json:"bytes"` // um lag
}

const (
	storstSending = 1 << 20        // byte i éi sending av hendingar
	klokkeslark   = 48 * time.Hour // kor langt fram ei klokka fær gaa
)

// iHyllerekkja set bøkene som paa hyllone, so telefonen fær samlingane i
// same rekkjefylgja. Artiklane hev inga samling, og kjem sist.
func iHyllerekkja(alle []*hyllebok) []*hyllebok {
	var rader []*hyllerad
	var ut, utan []*hyllebok
	for _, bk := range alle {
		if bk.Samling == "" {
			utan = append(utan, bk)
		} else {
			rader = append(rader, &hyllerad{hyllebok: bk})
		}
	}
	sorter(rader, etterSamling, false)
	for _, r := range rader {
		ut = append(ut, r.hyllebok)
	}
	return append(ut, utan...)
}

func (b *Bibliotek) apiruter(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/library", func(w http.ResponseWriter,
		r *http.Request) {
		b.egne.vent()
		b.samstellPlass() // det telefonen las, tel òg
		ut, read := []libraryBook{}, b.readMarks()
		shown := b.shownIds()
		for _, h := range iHyllerekkja(b.allBooks()) {
			p, err := b.bokpost(h.Id)
			if err != nil || p == nil {
				log.Printf("pakke %s: %v", h.Id, err)
				continue
			}
			l := read.post(*p)
			l.Shown = shown[h.Id]
			ut = append(ut, l)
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
		p, err := b.bokpost(id)
		if err == nil && p == nil {
			http.NotFound(w, r)
			return
		}
		var raatt []byte
		if err == nil {
			merke := `"` + p.Rev + `"`
			w.Header().Set("ETag", merke)
			if r.Header.Get("If-None-Match") == merke {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			raatt, err = b.pakka(b.model(id), p)
		}
		if err != nil {
			log.Printf("pakke %s: %v", id, err)
			http.Error(w, "no package",
				http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(raatt))
	})
	mux.HandleFunc("GET /api/v1/books/{id}/img/{name}", b.bilete)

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
		// dev er berre namnet paa tenaren, og kann skifta. lesar er
		// den same, og segjer kven loggen høyrer til.
		reader, err := b.kort.Reader()
		if err != nil {
			vartIkkjeLagra(w, err)
			return
		}
		svarJSON(w, map[string]any{"dev": dev, "lesar": reader,
			"events": b.kort.Since(have)})
	})

	mux.HandleFunc("POST /api/v1/log", b.taImotLogg)
	mux.HandleFunc("POST /api/v1/lookup", b.lookUpWord)
	mux.HandleFunc("GET /api/v1/dictionaries/{lang}", b.sendDictionary)
	b.inflectionRoutes(mux)
	b.aheadRoutes(mux)
}

// lookUpWord slær upp eit ord for telefonen, som paa vevsida, og svarar
// med lina ordet fær i lookup.jsonl. Ordet kjem i kroppen, so det stend
// ikkje i nokon logg. Hev nokon trykt paa ordet, kjem svaret so snart det
// er ei tyding, som paa lappen, og resten vert henta i bakgrunnen.
// X-Late: noko vantar, spyr att.
func (b *Bibliotek) lookUpWord(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Book string `json:"book"`
		Lang string `json:"lang"` // maalet til blokki, um ho hev noko
		Form string `json:"form"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).
		Decode(&q)
	if err != nil || reOrd.FindString(q.Form) != q.Form ||
		q.Form == "" {
		http.Error(w, "want book, lang and one word",
			http.StatusBadRequest)
		return
	}
	ctx := markPrefetch(r)
	f := ordform{b.bokslag(q.Book, q.Lang), rettOrd(q.Form)}
	var s Ordside
	if isPrefetch(ctx) { // ingen ventar, og det skal ikkje standa i vegen
		s = b.slaaUpp(ctx, f.form, q.Book, q.Lang)
	} else {
		s = b.lookUpNow(ctx, f.form, q.Book, q.Lang, 0)
	}
	if s.Feil != "" {
		http.Error(w, "no answer from the dictionaries",
			http.StatusBadGateway)
		return
	}
	s, whole := b.withHistory(ctx, s, q.Book, q.Lang)
	if s.Late || !whole {
		w.Header().Set("X-Late", "1")
	}
	line := f.line(s)
	line.Endings = b.inflections.get().withChosen(line.Endings)
	body, err := json.Marshal(line)
	if err != nil {
		http.Error(w, "no answer", http.StatusInternalServerError)
		return
	}
	// Merket er av dette svaret aaleine, so telefonen kann spyrja um
	// eit gøymt ord hev vorte annleis.
	sum := sha256.Sum256(body)
	tag := `"` + hex.EncodeToString(sum[:12]) + `"`
	// Veikt: det er det same um svaret er pakka eller ei. Telefonen kann
	// hava eit sterkt eitt fraa fyrr.
	w.Header().Set("ETag", "W/"+tag)
	if strings.TrimPrefix(r.Header.Get("If-None-Match"), "W/") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	writeJSON(w, append(body, '\n'))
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
	// Ein nyare stad fraa telefonen tek plassen til den som er sett her.
	// Er han ikkje i loggen fyrr det, er han burte.
	b.samstellPlass()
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
	if e.Kind == drill.Passage {
		id = passageCardId(e.Book, e.Mark)
	}
	if e.Card != id {
		return nei("the card is called " + id)
	}
	return nil
}

// samstellPlass legg leseplassane her og i loggen i hop: den nyaste
// gjeld, same kvar han kom ifraa. Rullingi vert ikkje loggførd; staden
// gjeng i loggen fyrst naar nokon spyr etter honom, eller sender noko.
func (b *Bibliotek) samstellPlass() {
	b.egne.vent() // stader i bøker som ikkje er komne enno, lyt òg med
	var ilogg map[string]drill.Event
	b.kort.Look(func(s *drill.State) {
		ilogg = map[string]drill.Event{}
		for id, e := range s.Places {
			ilogg[id] = e
		}
	})
	var nye []drill.Event
	hit := map[string]lesestad{}
	for _, bk := range b.allBooks() {
		e, finst := ilogg[bk.Id]
		s := b.place(bk)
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
			// Lesaren kann hava rulla vidare imedan.
			if !b.plass.Bok[id].Tid.After(s.Tid) {
				b.plass.Bok[id] = s
			}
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
	if st, ok := b.findBlock(e.Book, e.Block); ok {
		s.Del, s.Blokk, s.Merke = st.Del, e.Block, e.Block
	}
	bk := b.anyBook(e.Book)
	if bk == nil {
		return s, false
	}
	s.Parts = len(bk.Delar)
	return s, s.Del >= 0 && s.Del < s.Parts
}
