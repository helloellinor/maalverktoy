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
	"strconv"
	"strings"
	"time"

	"aasen/internal/bok"
	"aasen/internal/drill"
)

// medliste er alt som skal til for aa lesa ei bok utan nett.
type medliste struct {
	Id    string   `json:"id"`
	Rev   string   `json:"rev"`
	Sidor []string `json:"sidor"`
	// Omveg er adressor som berre sender vidare: /paragraf/12.
	Omveg map[string]string `json:"omveg,omitempty"`
}

// grammarLayout skifter naar sidone i Grammatikken fær eit nytt snid.
const grammarLayout = "-2"

func (b *Bibliotek) medliste(id string) (*medliste, error) {
	p, err := b.bokpost(id)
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
	if bk.Cover != "" {
		m.Sidor = append(m.Sidor, bk.Cover)
	}
	// Er umslaget fyrste kapitlet, kjem biletet med der, um det ikkje er
	// skore.
	if o := b.egne.syn(id); o != nil && o.Hovud.Cover != nil &&
		(bk.Cover != "" || o.Hovud.Trimmed) {
		m.Sidor = append(m.Sidor, coversrc(o))
	}
	if e, ok := b.article(id); ok {
		m.Sidor = append(m.Sidor, pictureLinks(e)...)
	}
	if bk := b.egne.les(id); bk != nil {
		sett := map[string]bool{}
		for _, d := range bk.Modell.Delar {
			for _, bl := range d.Blokker {
				bl.Bilete(func(p *bok.Picture) {
					if sett[p.Src] {
						return
					}
					sett[p.Src] = true
					m.Sidor = append(m.Sidor,
						"/bok/"+id+"/img/"+
							url.PathEscape(p.Src))
				})
			}
		}
	}
	if s := b.etter[id]; s != nil {
		for _, r := range s.Roller {
			m.Sidor = append(m.Sidor, "/rolle/"+id+"/"+
				url.PathEscape(r.Id))
		}
	}
	m.Sidor = append(m.Sidor, b.soundPages(id)...)
	if id == grammatikkId {
		// Sidone fekk eit nytt snid; den som hev boki med, tek henne att.
		m.Rev += grammarLayout
		m.Omveg = map[string]string{}
		last, _ := strconv.Atoi(b.verk.SisteP)
		for n := 1; n <= last; n++ {
			nr := strconv.Itoa(n)
			m.Omveg["/paragraf/"+nr] = b.verk.paragraphLink(nr)
		}
	}
	m.Sidor = append(m.Sidor, "/marks/"+id)
	if links := b.pairPages(id); links != nil {
		// Taken along again when the translation is ready.
		m.Sidor, m.Rev = append(m.Sidor, links...), m.Rev+"-saman"
	}
	return m, nil
}

// under is the list as a browser at g needs it.
func (m *medliste) under(g base) *medliste {
	if m == nil {
		return nil
	}
	ut := &medliste{Id: m.Id, Rev: m.Rev, Sidor: g.vegAll(m.Sidor)}
	if m.Omveg != nil {
		ut.Omveg = map[string]string{}
		for from, to := range m.Omveg {
			ut.Omveg[g.veg(from)] = g.veg(to)
		}
	}
	return ut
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
	boki := b.model(id)
	if boki == nil {
		return nil, nil
	}
	m := &meduppslag{Slag: map[string]string{"": b.bokslag(id, "")},
		Ord: map[string]string{}}
	for maal := range kjeldeRekkje {
		m.Slag[maal] = maal
	}
	var err error
	for _, f := range b.former(boki) {
		s, ok := b.minne.hent(f.nykel())
		if !ok {
			if s, ok = b.ahead.has(f.nykel()); !ok || !s.answers() {
				continue
			}
		}
		s.Rekkja = vanlegRekkja(f.slag, f.form)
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
	lesar, err := b.kort.Reader()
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
			korti = append(korti, b.cardIn(s, id))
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
	return map[string]any{"lesar": lesar, "kort": kort, "tomt": tomt,
		"framgang": b.kort.framgangNo(no)}, err
}

// tenestearbeidar er sw.js med lista yver det som skal med fraa
// /statisk, og eit merke som skifter naar noko der gjer det.
func tenestearbeidar(g base) ([]byte, error) {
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
			filer = append(filer, g.veg("/"+sti))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(filer)
	oppsett, err := json.Marshal(map[string]any{"grunn": g.veg(""),
		"utg": hex.EncodeToString(sum.Sum(nil)[:6]), "filer": filer})
	if err != nil {
		return nil, err
	}
	return append([]byte("var OPPSETT = "+string(oppsett)+";\n"),
		kode...), nil
}

func (b *Bibliotek) fraakoplaruter(mux *http.ServeMux,
	mal *template.Template, g base) {
	set := func(namn string, data any) (string, error) {
		var ut bytes.Buffer
		err := mal.ExecuteTemplate(&ut, namn, data)
		return strings.TrimSpace(ut.String()), err
	}
	arbeidar, err := tenestearbeidar(g)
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
		svar(w, r, m.under(g), m != nil, err)
	})
	mux.HandleFunc("GET /offline/{id}/lookups", func(
		w http.ResponseWriter, r *http.Request) {
		m, err := b.meduppslag(r.PathValue("id"), set)
		svar(w, r, m, m != nil, err)
	})
	// Nettlesaren segjer at boki er med. Han spyr att kvar gong ein opnar
	// henne, so køen toler at tenaren vert starta um att.
	mux.HandleFunc("POST /offline/{id}/lookups", func(
		w http.ResponseWriter, r *http.Request) {
		s := b.takeAhead(r.PathValue("id"))
		svar(w, r, s, s != nil, nil)
	})
	mux.HandleFunc("DELETE /offline/{id}/lookups", func(
		w http.ResponseWriter, r *http.Request) {
		b.leaveAhead(r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /cards/deck", func(w http.ResponseWriter,
		r *http.Request) {
		m, err := b.bunke(lesartid(r), set)
		svar(w, r, m, true, err)
	})
}
