package main

// API-et til lesarar som set teksten sjølve (Svar paa telefonen). Same
// bøkene som nettlesaren, men som data: SPEC.md seier korleis.
//
//	GET /api/v1/library          bøkene, med rev og kor mange uppslag
//	GET /api/v1/books/{id}.zip   book.json, parts/*.json, lookup.jsonl
//	GET /api/v1/lookup?book=&form=   eitt uppslag (um det er i minnet)
//
// Bøkene er lesaren sine eigne. Dei gjeng berre til lesaren sjølv, og
// tenaren som ber API-et, lyder berre paa tailnettet.

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"aasen/internal/epub"
	"aasen/internal/tei"
)

// SpecVersjon er utgåva av SPEC.md dette API-et fylgjer.
const SpecVersjon = 0

type apiBok struct {
	Id       string     `json:"id"`
	Kind     string     `json:"kind"` // play, epub
	Title    string     `json:"title"`
	Subtitle string     `json:"subtitle,omitempty"`
	Author   string     `json:"author,omitempty"`
	Year     string     `json:"year,omitempty"`
	Lang     string     `json:"lang"` // da, nb, nn
	Hyph     string     `json:"hyph"` // monsteret til orddelinga
	Source   string     `json:"source,omitempty"`
	Licence  string     `json:"licence,omitempty"`
	Rev      string     `json:"rev"`
	Parts    []apiDelId `json:"parts"`
	Cast     []apiRolle `json:"cast,omitempty"`
}

type apiDelId struct {
	Id    string `json:"id"`
	Title string `json:"title"`
}

type apiRolle struct {
	Id       string `json:"id"`
	Name     string `json:"name"`
	Desc     string `json:"desc,omitempty"`
	Speeches int    `json:"speeches"`
	Words    int    `json:"words"`
}

type apiDel struct {
	Id     string     `json:"id"`
	Title  string     `json:"title"`
	Blocks []apiBlokk `json:"blocks"`
}

// apiBlokk er éi blokk: heading, speech, direction, para, verse, break.
type apiBlokk struct {
	Id      string       `json:"id"`
	Kind    string       `json:"kind"`
	Level   int          `json:"level,omitempty"` // heading: 1, 2
	Who     []string     `json:"who,omitempty"`
	Speaker string       `json:"speaker,omitempty"`
	Quote   bool         `json:"quote,omitempty"`
	Stanza  bool         `json:"stanza,omitempty"` // fyrste verslina
	Paras   []apiAvsnitt `json:"paras,omitempty"`
}

type apiAvsnitt struct {
	Verse bool     `json:"verse,omitempty"`
	Dir   bool     `json:"dir,omitempty"`
	Runs  []apiRun `json:"runs"`
}

type apiRun struct {
	T   string `json:"t"`
	Dir bool   `json:"dir,omitempty"`
	Em  bool   `json:"em,omitempty"`
}

// apiInnslag er eitt bok-innslag i /api/v1/library.
type apiInnslag struct {
	Id      string `json:"id"`
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Author  string `json:"author,omitempty"`
	Year    string `json:"year,omitempty"`
	Lang    string `json:"lang"`
	Rev     string `json:"rev"`
	Forms   int    `json:"forms"`   // ulike ordformer i boki
	Lookups int    `json:"lookups"` // av dei, kor mange er slegne upp
}

const kvitt = " \t\n\r"

// reinRun gjev teksten med kvitt rom slege saman til eitt mellomrom,
// og med eitt mellomrom i kvar ende der det var kvitt rom.
func reinRun(s string) string {
	t := strings.Join(strings.Fields(s), " ")
	if t == "" {
		if s != "" {
			return " "
		}
		return ""
	}
	if strings.TrimLeft(s, kvitt) != s {
		t = " " + t
	}
	if strings.TrimRight(s, kvitt) != s {
		t += " "
	}
	return t
}

// reineRunar slær saman kvitt rom, som rein, og tek burt tomme bitar.
func reineRunar(rr []apiRun) []apiRun {
	var ut []apiRun
	for _, r := range rr {
		t := reinRun(r.T)
		n := len(ut)
		if n > 0 && strings.HasSuffix(ut[n-1].T, " ") &&
			strings.HasPrefix(t, " ") {
			t = t[1:]
		}
		switch {
		case t == "":
		case n > 0 && ut[n-1].Dir == r.Dir && ut[n-1].Em == r.Em:
			ut[n-1].T += t
		default:
			ut = append(ut, apiRun{T: t, Dir: r.Dir, Em: r.Em})
		}
	}
	if n := len(ut); n > 0 {
		ut[0].T = strings.TrimLeft(ut[0].T, " ")
		ut[n-1].T = strings.TrimRight(ut[n-1].T, " ")
	}
	reine := ut[:0]
	for _, r := range ut {
		if r.T != "" {
			reine = append(reine, r)
		}
	}
	return reine
}

// avsnittSomData gjer eitt TEI-avsnitt um til eitt avsnitt med bitar.
// Ein bit med anvisning i eit avsnitt som alt er anvisning, er ikkje
// merkt for seg.
func avsnittSomData(a tei.Avsnitt) apiAvsnitt {
	av := apiAvsnitt{Verse: a.Vers, Dir: a.Anvisning}
	var rr []apiRun
	for _, bit := range a.Bitar {
		dir := bit.Anvisning && !a.Anvisning
		rr = append(rr, apiRun{T: bit.Tekst, Dir: dir, Em: bit.Uthevd})
	}
	av.Runs = reineRunar(rr)
	return av
}

// blokkSomData gjer ei TEI-blokk um; ok er false for ei tom blokk.
func blokkSomData(id string, bl tei.Blokk) (apiBlokk, bool) {
	ab := apiBlokk{Id: id}
	switch bl.Slag {
	case tei.Scene:
		ab.Kind, ab.Level = "heading", 2
		if t := reinRun(bl.Tittel); strings.TrimSpace(t) != "" {
			run := apiRun{T: strings.TrimSpace(t)}
			ab.Paras = []apiAvsnitt{{Runs: []apiRun{run}}}
		}
	case tei.Replikk:
		ab.Kind, ab.Who = "speech", bl.Kven
		ab.Speaker = strings.TrimSpace(bl.Talar)
	default:
		ab.Kind = "direction"
	}
	for _, a := range bl.Avsnitt {
		if av := avsnittSomData(a); len(av.Runs) > 0 {
			ab.Paras = append(ab.Paras, av)
		}
	}
	return ab, len(ab.Paras) > 0 || ab.Kind == "speech"
}

// stykkeSomData gjer eit Ibsen-stykke um til boki i SPEC.md.
func stykkeSomData(s *tei.Stykke) (apiBok, []apiDel) {
	bk := apiBok{Id: s.Id, Kind: "play", Title: s.Tittel,
		Subtitle: s.Undertittel, Author: "Henrik Ibsen", Year: s.Aar,
		Lang: "da", Hyph: "da", Source: s.Kjelde, Licence: s.Lisens}
	for _, r := range s.Roller {
		bk.Cast = append(bk.Cast, apiRolle{Id: r.Id, Name: r.Namn,
			Desc: r.Skildring, Speeches: r.Replikkar, Words: r.Ord})
	}
	var delar []apiDel
	for ai, akt := range s.Akter {
		d := apiDel{Id: fmt.Sprintf("a%d", ai+1), Title: akt.Tittel}
		for bi, bl := range akt.Blokker {
			id := fmt.Sprintf("%s.b%d", d.Id, bi+1)
			if ab, ok := blokkSomData(id, bl); ok {
				d.Blocks = append(d.Blocks, ab)
			}
		}
		delar = append(delar, d)
		bk.Parts = append(bk.Parts, apiDelId{d.Id, d.Title})
	}
	return bk, delar
}

// epubBlokk gjer ei EPUB-blokk um; ok er false for ei tom blokk.
func epubBlokk(id string, bl epub.Blokk) (apiBlokk, bool) {
	ab := apiBlokk{Id: id, Quote: bl.Inn, Stanza: bl.Strofe}
	switch {
	case bl.Slag == "hr":
		ab.Kind = "break"
	case bl.Slag == "h2":
		ab.Kind, ab.Level = "heading", 1
	case bl.Slag == "h3":
		ab.Kind, ab.Level = "heading", 2
	case bl.Vers:
		ab.Kind = "verse"
	default:
		ab.Kind = "para"
	}
	var rr []apiRun
	for _, b := range bl.Bitar {
		rr = append(rr, apiRun{T: b.Tekst, Em: b.Uthevd})
	}
	if rr = reineRunar(rr); len(rr) > 0 {
		ab.Paras = []apiAvsnitt{{Verse: bl.Vers, Runs: rr}}
	}
	return ab, len(ab.Paras) > 0 || ab.Kind == "break"
}

// bokSomData gjer ei EPUB-bok um til boki i SPEC.md.
func bokSomData(bk *epub.Bok) (apiBok, []apiDel) {
	maal := maalAv(bk)
	ut := apiBok{Id: bk.Id, Kind: "epub", Title: bk.Tittel,
		Author: namnFram(bk.Forfattar), Lang: maal, Hyph: maal}
	var delar []apiDel
	for ki, k := range bk.Kapittel {
		d := apiDel{Id: fmt.Sprintf("k%d", ki+1), Title: k.Tittel}
		for bi, bl := range k.Blokker {
			id := fmt.Sprintf("%s.b%d", d.Id, bi+1)
			if ab, ok := epubBlokk(id, bl); ok {
				d.Blocks = append(d.Blocks, ab)
			}
		}
		delar = append(delar, d)
		ut.Parts = append(ut.Parts, apiDelId{d.Id, d.Title})
	}
	return ut, delar
}

// apiData er éi bok som data, med ordformene hennar.
type apiData struct {
	bok    apiBok
	delar  []apiDel
	former []string // rettOrd-formene, sorterte
	slag   string   // bokslag: nykelen i uppslagsminnet
}

// formerI legg rettOrd-formene i teksten i sett.
func formerI(tekst string, sett map[string]bool) {
	for _, o := range reOrd.FindAllString(tekst, -1) {
		if f := rettOrd(o); f != "" {
			sett[f] = true
		}
	}
}

// ordformer gjev dei ulike formene i boki, slik uppslaget ser deim.
func ordformer(delar []apiDel) []string {
	sett := map[string]bool{}
	for _, d := range delar {
		for _, b := range d.Blocks {
			for _, a := range b.Paras {
				for _, r := range a.Runs {
					formerI(r.T, sett)
				}
			}
		}
	}
	ut := make([]string, 0, len(sett))
	for f := range sett {
		ut = append(ut, f)
	}
	sort.Strings(ut)
	return ut
}

// apiLager held bøkene som data, rekna ut éin gong.
type apiLager struct {
	sync.Mutex
	data map[string]*apiData
	rekk []string // id-ane i rekkjefylgja til biblioteket
	zip  map[string]apiZip
}

type apiZip struct {
	etag string
	data []byte
}

// rev er dei fyrste 12 hex-teikni av sha256 yver boki som data.
func rev(bk apiBok, delar []apiDel) string {
	h := sha256.New()
	json.NewEncoder(h).Encode(bk)
	json.NewEncoder(h).Encode(delar)
	return hex.EncodeToString(h.Sum(nil))[:12]
}

func (b *Bibliotek) apiData() *apiLager {
	l := &apiLager{data: map[string]*apiData{}, zip: map[string]apiZip{}}
	legg := func(bk apiBok, delar []apiDel) {
		bk.Rev = rev(bk, delar)
		l.data[bk.Id] = &apiData{bok: bk, delar: delar,
			former: ordformer(delar), slag: b.bokslag(bk.Id)}
		l.rekk = append(l.rekk, bk.Id)
	}
	for _, s := range b.stykke {
		legg(stykkeSomData(s))
	}
	for _, bk := range b.bøker {
		legg(bokSomData(bk))
	}
	return l
}

// slegne tel formene i boki som er i uppslagsminnet.
func (b *Bibliotek) slegne(d *apiData) int {
	b.minne.Lock()
	defer b.minne.Unlock()
	n := 0
	for _, f := range d.former {
		if _, ok := b.minne.ord[d.slag+"|"+f]; ok {
			n++
		}
	}
	return n
}

// apiUppslag er éi line i lookup.jsonl.
type apiUppslag struct {
	Form    string         `json:"form"`
	Miss    bool           `json:"miss,omitempty"`
	Hit     string         `json:"hit,omitempty"`
	Sources []apiKjelda    `json:"sources,omitempty"`
	Chain   []apiKjedeledd `json:"chain,omitempty"`
}

type apiKjelda struct {
	Src     string     `json:"src"`
	Title   string     `json:"title"`
	Entries []apiTreff `json:"entries,omitempty"`
	Lines   []string   `json:"lines,omitempty"`
}

type apiTreff struct {
	Lemma  string   `json:"lemma"`
	Class  string   `json:"class,omitempty"`
	Gender string   `json:"gender,omitempty"`
	Senses []string `json:"senses,omitempty"`
	Origin []string `json:"origin,omitempty"`
}

type apiKjedeledd struct {
	Lang  string `json:"lang"`
	Word  string `json:"word"`
	Sense string `json:"sense,omitempty"`
}

func kjeldaSomData(k Ordkjelda) apiKjelda {
	ak := apiKjelda{Src: k.Kjelde, Title: k.Tittel, Lines: k.Linor}
	for _, t := range k.Uppslag {
		ak.Entries = append(ak.Entries, apiTreff{Lemma: t.Lemma,
			Class: t.Klassa, Gender: t.Kjoen,
			Senses: t.Tydingar, Origin: t.Upphav})
	}
	return ak
}

func uppslagSomData(form string, s Ordside) apiUppslag {
	u := apiUppslag{Form: form, Hit: s.Form}
	for _, k := range s.Kjelder {
		ak := kjeldaSomData(k)
		if len(ak.Entries) > 0 || len(ak.Lines) > 0 {
			u.Sources = append(u.Sources, ak)
		}
	}
	for _, l := range s.Kjede {
		u.Chain = append(u.Chain, apiKjedeledd{l.Maal, l.Ord, l.Tyding})
	}
	u.Miss = len(u.Sources) == 0
	if u.Miss {
		u.Hit, u.Chain = "", nil
	}
	return u
}

// lagZip skriv book.json, parts/<id>.json og lookup.jsonl.
func (b *Bibliotek) lagZip(d *apiData) ([]byte, error) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	skriv := func(namn string, v any) error {
		w, err := z.Create(namn)
		if err != nil {
			return err
		}
		return json.NewEncoder(w).Encode(v)
	}
	if err := skriv("book.json", d.bok); err != nil {
		return nil, err
	}
	for _, del := range d.delar {
		if err := skriv("parts/"+del.Id+".json", del); err != nil {
			return nil, err
		}
	}
	w, err := z.Create("lookup.jsonl")
	if err != nil {
		return nil, err
	}
	enc := json.NewEncoder(w)
	enc.Encode(map[string]any{"book": d.bok.Id, "rev": d.bok.Rev,
		"forms": len(d.former), "spec": SpecVersjon})
	b.minne.Lock()
	for _, f := range d.former {
		if s, ok := b.minne.ord[d.slag+"|"+f]; ok {
			enc.Encode(uppslagSomData(f, s))
		}
	}
	b.minne.Unlock()
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (b *Bibliotek) innslag(d *apiData) apiInnslag {
	return apiInnslag{Id: d.bok.Id, Kind: d.bok.Kind,
		Title: d.bok.Title, Author: d.bok.Author, Year: d.bok.Year,
		Lang: d.bok.Lang, Rev: d.bok.Rev, Forms: len(d.former),
		Lookups: b.slegne(d)}
}

// zipFor gjev zip-fila til boki, ny berre naar etag er ny.
func (b *Bibliotek) zipFor(l *apiLager, d *apiData,
	etag string) (apiZip, error) {
	l.Lock()
	z, ok := l.zip[d.bok.Id]
	l.Unlock()
	if ok && z.etag == etag {
		return z, nil
	}
	data, err := b.lagZip(d)
	if err != nil {
		return z, err
	}
	z = apiZip{etag: etag, data: data}
	l.Lock()
	l.zip[d.bok.Id] = z
	l.Unlock()
	return z, nil
}

func (b *Bibliotek) apiRuter(mux *http.ServeMux) {
	l := b.apiData()
	log.Printf("API: %d bøker som data", len(l.rekk))

	mux.HandleFunc("GET /api/v1/library", func(w http.ResponseWriter,
		r *http.Request) {
		ut := []apiInnslag{}
		for _, id := range l.rekk {
			ut = append(ut, b.innslag(l.data[id]))
		}
		svarJSON(w, map[string]any{"spec": SpecVersjon, "books": ut})
	})

	mux.HandleFunc("GET /api/v1/books/{fil}", func(w http.ResponseWriter,
		r *http.Request) {
		id, ok := strings.CutSuffix(r.PathValue("fil"), ".zip")
		d := l.data[id]
		if !ok || d == nil {
			http.NotFound(w, r)
			return
		}
		etag := fmt.Sprintf(`"%s.%d"`, d.bok.Rev, b.slegne(d))
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		z, err := b.zipFor(l, d, etag)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("ETag", etag)
		w.Write(z.data)
	})

	mux.HandleFunc("GET /api/v1/lookup", func(w http.ResponseWriter,
		r *http.Request) {
		id := r.URL.Query().Get("book")
		form := rettOrd(r.URL.Query().Get("form"))
		if form == "" {
			http.Error(w, "inga form", http.StatusBadRequest)
			return
		}
		s := b.slaaUpp(r.Context(), form, id)
		if s.Feil != "" {
			http.Error(w, s.Feil, http.StatusBadGateway)
			return
		}
		svarJSON(w, uppslagSomData(form, s))
	})
}

type fylljobb struct{ form, bok string }

// fylljobbar gjev formene i bøkene som ikkje er i minnet enno.
func (b *Bibliotek) fylljobbar(l *apiLager, ids []string) []fylljobb {
	var att []fylljobb
	sett := map[string]bool{}
	b.minne.Lock()
	defer b.minne.Unlock()
	for _, id := range ids {
		d := l.data[id]
		if d == nil {
			log.Printf("fyll: inga bok %q", id)
			continue
		}
		for _, f := range d.former {
			k := d.slag + "|" + f
			if _, ok := b.minne.ord[k]; !ok && !sett[k] {
				sett[k] = true
				att = append(att, fylljobb{f, id})
			}
		}
	}
	return att
}

// fyll slær upp alle formene i bøkene som ikkje er i minnet enno, n
// um gongen, og skriv minnet til slutt. id-ane «alle» tek alle bøkene.
func (b *Bibliotek) fyll(ids []string, n int) {
	l := b.apiData()
	if len(ids) == 1 && ids[0] == "alle" {
		ids = l.rekk
	}
	att := b.fylljobbar(l, ids)
	log.Printf("fyll: %d former att i %d bøker", len(att), len(ids))
	jobbar := make(chan fylljobb)
	var vent sync.WaitGroup
	var mu sync.Mutex
	gjort, feil, start := 0, 0, time.Now()
	melde := func(s Ordside) {
		mu.Lock()
		defer mu.Unlock()
		gjort++
		if s.Feil != "" {
			feil++
		}
		if gjort%100 == 0 {
			tid := time.Since(start).Round(time.Second)
			log.Printf("fyll: %d/%d (%d feil, %s)", gjort, len(att),
				feil, tid)
		}
	}
	for i := 0; i < n; i++ {
		vent.Add(1)
		go func() {
			defer vent.Done()
			for j := range jobbar {
				ctx, stogg := context.WithTimeout(
					context.Background(), 40*time.Second)
				melde(b.slaaUpp(ctx, j.form, j.bok))
				stogg()
			}
		}()
	}
	for _, j := range att {
		jobbar <- j
	}
	close(jobbar)
	vent.Wait()
	b.minne.skrivNo()
	log.Printf("fyll: ferdig, %d former, %d feil", gjort, feil)
}

// skrivNo skriv minnet med ein gong.
func (m *uppslagsminne) skrivNo() {
	m.Lock()
	raatt, err := json.Marshal(m.ord)
	m.skitt = false
	m.Unlock()
	if err == nil {
		err = writeAtomic(m.sti, raatt)
	}
	if err != nil {
		log.Printf("uppslag: %v", err)
	}
}
