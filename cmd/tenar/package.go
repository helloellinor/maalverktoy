package main

// Bokpakka: ei heil bok i éi zip-fil, til ein lesar som er for seg sjølv
// (telefonen) og til aa hava med seg utan nett. Ho held boki i den sams
// modellen og dei uppslagi som alt er gjorde i henne. Forma stend i
// SPEC.md.

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"sort"
	"sync"

	"aasen/internal/bok"
)

// pakke er ei ferdig bokpakke. Rev skifter naar noko i henne gjer det.
type pakke struct {
	Rev  string
	Zip  []byte
	of   *bok.Bok
	utg  int    // kor mykje uppslagsminnet heldt daa ho vart sett
	ord  []byte // lookup.jsonl
	form []ordform
}

// pakkar er sams for alle som les her: ein ven fær berre dei bøkene han
// hev i modellen sin.
type pakkar struct {
	sync.Mutex
	p map[string]*pakke
}

// ordform er ei form som stend i boki, og ordbøkene ho skal til.
type ordform struct{ slag, form string }

func (f ordform) nykel() string { return f.slag + "|" + f.form }

// former gjev kvar form i boki éin gong, slik uppslaget spyr um henne.
func (b *Bibliotek) former(m *bok.Bok) []ordform {
	sett := map[ordform]bool{}
	slaget := map[string]string{} // maal -> ordbøker
	var ut []ordform
	for _, d := range m.Delar {
		for _, bl := range d.Blokker {
			slag, ok := slaget[bl.Maal]
			if !ok {
				// Aa gjeta maalet i ei bok er seint; éin gong.
				slag = b.bokslag(m.Id, bl.Maal)
				slaget[bl.Maal] = slag
			}
			for _, o := range reOrd.FindAllString(bl.Tekst(), -1) {
				f := ordform{slag, rettOrd(o)}
				if !sett[f] {
					sett[f] = true
					ut = append(ut, f)
				}
			}
		}
	}
	sort.Slice(ut, func(i, j int) bool {
		return ut[i].nykel() < ut[j].nykel()
	})
	return ut
}

type uppslagsline struct {
	Dict    string         `json:"dict"`
	Form    string         `json:"form"`
	Hit     string         `json:"hit,omitempty"`
	Miss    bool           `json:"miss,omitempty"`
	Entries []uppslagspost `json:"entries,omitempty"`
	Chain   []uppslagsledd `json:"chain,omitempty"`
}

type uppslagspost struct {
	Src    string   `json:"src"`
	Lemma  string   `json:"lemma,omitempty"`
	Klassa string   `json:"class,omitempty"`
	Kjoen  string   `json:"gender,omitempty"`
	Senses []string `json:"senses,omitempty"`
	Origin []string `json:"origin,omitempty"`
	Lines  []string `json:"lines,omitempty"`
}

type uppslagsledd struct {
	Lang  string `json:"lang"`
	Word  string `json:"word"`
	Sense string `json:"sense,omitempty"`
}

func (f ordform) line(s Ordside) uppslagsline {
	l := uppslagsline{Dict: f.slag, Form: f.form, Hit: s.Form,
		Miss: len(s.Kjelder) == 0 && len(s.Kjede) == 0}
	for _, k := range s.Kjelder {
		if len(k.Linor) > 0 {
			l.Entries = append(l.Entries,
				uppslagspost{Src: k.Kjelde, Lines: k.Linor})
		}
		for _, u := range k.Uppslag {
			l.Entries = append(l.Entries, uppslagspost{
				Src: k.Kjelde, Lemma: u.Lemma, Klassa: u.Klassa,
				Kjoen: u.Kjoen, Senses: u.Tydingar,
				Origin: u.Upphav})
		}
	}
	for _, k := range s.Kjede {
		l.Chain = append(l.Chain, uppslagsledd{k.Maal, k.Ord, k.Tyding})
	}
	return l
}

// uppslagi er lookup.jsonl: det uppslagsminnet alt veit um ordi i boki.
func (b *Bibliotek) uppslagi(former []ordform) []byte {
	var ut bytes.Buffer
	til := json.NewEncoder(&ut)
	til.SetEscapeHTML(false)
	for _, f := range former {
		if s, ok := b.minne.hent(f.nykel()); ok {
			til.Encode(f.line(s))
		}
	}
	return ut.Bytes()
}

// pakka gjev pakka med boki, og set henne paa nytt berre naar nye
// uppslag i boki er komne til.
func (b *Bibliotek) pakka(id string) (*pakke, error) {
	m := b.model(id)
	if m == nil {
		return nil, nil
	}
	b.pakkar.Lock()
	defer b.pakkar.Unlock()
	utg := b.minne.utgaava()
	p := b.pakkar.p[id]
	if p != nil && p.of != m {
		p = nil // an article was saved anew, or its author corrected
	}
	if p != nil && p.utg == utg {
		return p, nil
	}
	ny := &pakke{of: m, utg: utg}
	if p != nil {
		ny.form = p.form
	} else {
		ny.form = b.former(m)
	}
	ny.ord = b.uppslagi(ny.form)
	if p != nil && bytes.Equal(p.ord, ny.ord) {
		p.utg = utg
		return p, nil
	}
	if err := ny.set(m); err != nil {
		return nil, err
	}
	b.pakkar.p[id] = ny
	return ny, nil
}

// orddeling er mynsteret ord i boki skal delast etter.
var orddeling = map[string]string{"da": "da", "nn": "nn", "nb": "nb"}

func (p *pakke) set(m *bok.Bok) error {
	type fil struct {
		namn string
		data []byte
	}
	type delhovud struct {
		Id     string `json:"id"`
		Tittel string `json:"title"`
	}
	var filer []fil
	var delar []delhovud
	for _, d := range m.Delar {
		raatt, err := json.Marshal(d)
		if err != nil {
			return err
		}
		filer = append(filer, fil{"parts/" + d.Id + ".json", raatt})
		delar = append(delar, delhovud{d.Id, d.Tittel})
	}
	filer = append(filer, fil{"lookup.jsonl", p.ord})
	hovud := struct {
		*bok.Bok
		Format int        `json:"format"`
		Rev    string     `json:"rev"`
		Hyph   string     `json:"hyph,omitempty"`
		Delar  []delhovud `json:"parts"`
	}{Bok: m, Format: 1, Hyph: orddeling[m.Maal], Delar: delar}
	sum := sha256.New()
	raatt, err := json.Marshal(hovud)
	if err != nil {
		return err
	}
	sum.Write(raatt)
	for _, f := range filer {
		sum.Write([]byte("\x00" + f.namn + "\x00"))
		sum.Write(f.data)
	}
	p.Rev = hex.EncodeToString(sum.Sum(nil)[:8])
	hovud.Rev = p.Rev
	if raatt, err = json.Marshal(hovud); err != nil {
		return err
	}
	var ut bytes.Buffer
	z := zip.NewWriter(&ut)
	for _, f := range append([]fil{{"book.json", raatt}}, filer...) {
		w, err := z.Create(f.namn)
		if err != nil {
			return err
		}
		if _, err := w.Write(f.data); err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	p.Zip = ut.Bytes()
	return nil
}

// fyll slær upp kvart ord i boki som ikkje er slege upp fyrr, tvo um
// gongen, so heile boki kann lesast utan nett. Det er tusentals
// spursmaal til ordbøkene, so det hender berre naar nokon bed um det
// (-fyll).
func (b *Bibliotek) fyll(ctx context.Context, id string) {
	m := b.model(id)
	if m == nil {
		log.Printf("fyll: inga bok heiter %q", id)
		return
	}
	var vantar []ordform
	for _, f := range b.former(m) {
		if _, ok := b.minne.hent(f.nykel()); !ok {
			vantar = append(vantar, f)
		}
	}
	log.Printf("fyll: %d ord vantar i %s", len(vantar), id)
	arbeid := make(chan ordform)
	var vent sync.WaitGroup
	for range 2 {
		vent.Add(1)
		go func() {
			defer vent.Done()
			for f := range arbeid {
				b.slaaUpp(ctx, f.form, id, f.slag)
			}
		}()
	}
	for i, f := range vantar {
		if i > 0 && i%250 == 0 {
			log.Printf("fyll: %d av %d", i, len(vantar))
		}
		arbeid <- f
	}
	close(arbeid)
	vent.Wait()
	log.Printf("fyll: %s er ferdig", id)
}
