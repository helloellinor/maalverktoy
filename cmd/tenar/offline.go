package main

// Lesing utan nett. Nettlesaren tek vare paa sidone sjølv (sw.js); her
// er det han lyt spyrja tenaren um: kva sidor ei bok hev, uppslagi i
// henne ferdig sette, og korti som fell til medan ein er borte.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html/template"
	"io/fs"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"aasen/internal/drill"
)

// medliste er alt som skal til for aa lesa ei bok utan nett.
type medliste struct {
	Id    string   `json:"id"`
	Rev   string   `json:"rev"`
	Sidor []string `json:"sidor"`
	// Hx er sidone htmx hentar som brotstykke (Grammatikken).
	Hx []string `json:"hx,omitempty"`
	// Omveg er adressor som berre sender vidare: /paragraf/12.
	Omveg map[string]string `json:"omveg,omitempty"`
}

func (b *Bibliotek) medliste(id string) (*medliste, error) {
	p, err := b.pakka(id)
	bk := b.anyBook(id)
	if err != nil || p == nil || bk == nil {
		return nil, err
	}
	m := &medliste{Id: id, Rev: p.Rev, Sidor: []string{bk.Lenkja}}
	for _, d := range bk.Delar {
		if d.Lenkja != bk.Lenkja {
			m.Sidor = append(m.Sidor, d.Lenkja)
		}
	}
	if e, ok := b.article(id); ok {
		m.Sidor = append(m.Sidor, pictureLinks(e)...)
	}
	if s := b.etter[id]; s != nil {
		for _, r := range s.Roller {
			m.Sidor = append(m.Sidor, veg("/rolle/%s/%s", id,
				url.PathEscape(r.Id)))
		}
	}
	m.Sidor = append(m.Sidor, b.soundPages(id)...)
	if id == grammatikkId {
		m.Hx = m.Sidor
		m.Omveg = map[string]string{}
		for nr, del := range b.verk.Paragraf {
			m.Omveg[veg("/paragraf/%s", nr)] =
				veg("/del/%d#p%s", del, nr)
		}
	}
	return m, nil
}

// ordplass stend i staden for ordet i svaret naar uppslaget vantar.
const ordplass = "\u0001"

// meduppslag er uppslagi i ei bok, ferdig sette. Slag segjer kva
// ordbøker kvart maal gjeng til, so sw.js finn same nykelen som her.
type meduppslag struct {
	Slag   map[string]string `json:"slag"`
	Ord    map[string]string `json:"ord"`
	Vantar string            `json:"vantar"`
}

func (b *Bibliotek) meduppslag(id string,
	set func(string, any) (string, error)) (*meduppslag, error) {
	p, err := b.pakka(id)
	if err != nil || p == nil {
		return nil, err
	}
	m := &meduppslag{Slag: map[string]string{"": b.bokslag(id, "")},
		Ord: map[string]string{}}
	for maal := range kjeldeRekkje {
		m.Slag[maal] = maal
	}
	for _, f := range p.form {
		s, ok := b.minne.hent(f.nykel())
		if !ok {
			continue
		}
		if m.Ord[f.nykel()], err = set("ord.html", s); err != nil {
			return nil, err
		}
	}
	m.Vantar, err = set("ord.html",
		Ordside{Ord: ordplass, Feil: "Ikkje i boka"})
	return m, err
}

// Bunken er korti ein kann øva paa utan nett: dei som er forfalne, og
// dei som vert det um ikkje lenge.
const (
	bunkefrist = 48 * time.Hour
	bunkemest  = 80
)

type bunkekort struct {
	Id   string    `json:"id"`
	Fell time.Time `json:"fell"`
	Html string    `json:"html"`
}

func (b *Bibliotek) bunke(no time.Time,
	set func(string, any) (string, error)) (any, error) {
	dev, err := b.kort.Device()
	if err != nil {
		return nil, err
	}
	kort := []bunkekort{}
	var korti []Kort
	b.kort.Look(func(s *drill.State) {
		ids := s.Due(no.Add(bunkefrist), b.kort.brukeleg)
		for _, id := range ids[:min(len(ids), bunkemest)] {
			kort = append(kort, bunkekort{Id: id,
				Fell: s.Cards[id].Due})
			korti = append(korti, b.kortAv(s.Info[id]))
		}
	})
	rnd := rand.New(rand.NewSource(no.UnixNano()))
	for i, c := range korti {
		kort[i].Html, err = set("spursmaal.html", b.spursmaal(c, rnd))
		if err != nil {
			return nil, err
		}
	}
	tomt, err := set("spursmaal.html",
		Spursmaal{Neste: "når du er på nett att"})
	return map[string]any{"lesar": dev, "kort": kort, "tomt": tomt,
		"framgang": b.kort.framgangNo(no)}, err
}

// tenestearbeidar er sw.js med lista yver det som skal med fraa
// /statisk, og eit merke som skifter naar noko der gjer det.
func tenestearbeidar() ([]byte, error) {
	kode, err := statisk.ReadFile("statisk/sw.js")
	if err != nil {
		return nil, err
	}
	sum := sha256.New()
	var filer []string
	err = fs.WalkDir(statisk, "statisk", func(sti string,
		d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raatt, err := statisk.ReadFile(sti)
		sum.Write([]byte(sti))
		sum.Write(raatt)
		if sti != "statisk/sw.js" {
			filer = append(filer, veg("/"+sti))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(filer)
	oppsett, err := json.Marshal(map[string]any{"grunn": veg(""),
		"utg": hex.EncodeToString(sum.Sum(nil)[:6]), "filer": filer})
	if err != nil {
		return nil, err
	}
	return append([]byte("var OPPSETT = "+string(oppsett)+";\n"),
		kode...), nil
}

func (b *Bibliotek) fraakoplaruter(mux *http.ServeMux,
	mal *template.Template) {
	set := func(namn string, data any) (string, error) {
		var ut bytes.Buffer
		err := mal.ExecuteTemplate(&ut, namn, data)
		return strings.TrimSpace(ut.String()), err
	}
	arbeidar, err := tenestearbeidar()
	if err != nil {
		log.Printf("sw.js: %v", err)
	}
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter,
		r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(arbeidar)
	})
	svar := func(w http.ResponseWriter, r *http.Request, v any,
		finst bool, err error) {
		switch {
		case err != nil:
			log.Printf("offline: %v", err)
			http.Error(w, "gjekk ikkje",
				http.StatusInternalServerError)
		case !finst:
			http.NotFound(w, r)
		default:
			svarJSON(w, v)
		}
	}
	mux.HandleFunc("GET /offline/{id}", func(w http.ResponseWriter,
		r *http.Request) {
		m, err := b.medliste(r.PathValue("id"))
		svar(w, r, m, m != nil, err)
	})
	mux.HandleFunc("GET /offline/{id}/lookups", func(
		w http.ResponseWriter, r *http.Request) {
		m, err := b.meduppslag(r.PathValue("id"), set)
		svar(w, r, m, m != nil, err)
	})
	mux.HandleFunc("GET /cards/deck", func(w http.ResponseWriter,
		r *http.Request) {
		m, err := b.bunke(lesartid(r), set)
		svar(w, r, m, true, err)
	})
}
