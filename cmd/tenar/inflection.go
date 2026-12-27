package main

// The reference inflection: which of the allowed forms a reader sees, in
// Nynorsk and in Bokmål (SPEC.md, Inflection). The lookups are the same for
// all readers, and keep every form. The choice is made when a card or an
// answer is sent. internal/inflection has the rules.

import (
	"encoding/json"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"aasen/internal/endings"
	"aasen/internal/inflection"
)

// inflectionLang is the language of a column in the tables.
var inflectionLang = map[string]string{
	"nynorsk": inflection.Nynorsk, "bokmål": inflection.Bokmaal}

var inflectionLangs = []string{inflection.Nynorsk, inflection.Bokmaal}

// wanted has a reader's marks for each language, one for each row.
type wanted map[string][]string

// inflectionChoice is what a reader sends and what the file has. T is when
// they chose, for each language, so that the newest choice stands also when
// a phone has been without a network.
type inflectionChoice struct {
	NN []string             `json:"nn,omitempty"`
	NB []string             `json:"nb,omitempty"`
	T  map[string]time.Time `json:"t,omitempty"`
}

func (c inflectionChoice) marks() wanted {
	return wanted{inflection.Nynorsk: c.NN, inflection.Bokmaal: c.NB}
}

// inflections is what one reader has chosen, in their own folder.
type inflections struct {
	sync.Mutex
	path string
	has  inflectionChoice
}

func readInflections(dir string) *inflections {
	c := &inflections{path: filepath.Join(dir, "inflection.json")}
	raw, err := os.ReadFile(c.path)
	if err == nil {
		err = json.Unmarshal(raw, &c.has)
	}
	if err != nil && !os.IsNotExist(err) {
		log.Printf("inflection: %v", err)
		c.has = inflectionChoice{}
	}
	return c
}

// get is always whole: what the reader has not chosen, is ours.
func (c *inflections) get() wanted {
	want, _ := c.read()
	return want
}

// read is get, and when each language was chosen. One that never was, has
// no time.
func (c *inflections) read() (wanted, map[string]time.Time) {
	var has inflectionChoice
	if c != nil {
		c.Lock()
		defer c.Unlock()
		has = c.has
	}
	out, at := has.marks(), map[string]time.Time{}
	for _, l := range inflectionLangs {
		out[l] = inflection.Valid(l, out[l])
		if t, ok := has.T[l]; ok {
			at[l] = t
		}
	}
	return out, at
}

// set changes the languages that are in want, and leaves the others. A
// choice older than the one that is there is passed over. Without a time it
// is from now, and so is one from a clock that is ahead.
func (c *inflections) set(want inflectionChoice, now time.Time) error {
	c.Lock()
	defer c.Unlock()
	next := c.has
	next.T = maps.Clone(next.T)
	if next.T == nil {
		next.T = map[string]time.Time{}
	}
	changed := false
	for l, marks := range want.marks() {
		t, ok := want.T[l]
		if !ok || t.After(now) {
			t = now
		}
		if marks == nil || t.Before(next.T[l]) {
			continue
		}
		marks = inflection.Valid(l, marks)
		if l == inflection.Nynorsk {
			next.NN = marks
		} else {
			next.NB = marks
		}
		next.T[l], changed = t, true
	}
	if !changed {
		return nil
	}
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomic(c.path, raw); err != nil {
		return err
	}
	c.has = next
	return nil
}

func (b *Bibliotek) inflectionRoutes(mux *http.ServeMux) {
	answer := func(w http.ResponseWriter) {
		ours, rows := wanted{}, map[string][]inflection.Row{}
		for _, l := range inflectionLangs {
			ours[l], rows[l] = inflection.Default(l), inflection.Rows(l)
		}
		chosen, at := b.inflections.read()
		w.Header().Set("Cache-Control", "no-store")
		svarJSON(w, map[string]any{"chosen": chosen, "t": at,
			"default": ours, "rows": rows})
	}
	mux.HandleFunc("GET /api/v1/inflection", func(w http.ResponseWriter,
		_ *http.Request) {
		answer(w)
	})
	mux.HandleFunc("PUT /api/v1/inflection", func(w http.ResponseWriter,
		r *http.Request) {
		var want *inflectionChoice
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).
			Decode(&want)
		if err != nil || want == nil {
			http.Error(w, "want the marks for nn, nb or both",
				http.StatusBadRequest)
			return
		}
		if err := b.inflections.set(*want, time.Now()); err != nil {
			vartIkkjeLagra(w, err)
			return
		}
		answer(w)
	})
}

// inflectionSheet is the choices as the library page shows them.
type inflectionSheet struct {
	Lang, Name string
	Rows       []inflection.Row
	Chosen     []string
}

func (s inflectionSheet) Has(mark string) bool {
	return slices.Contains(s.Chosen, mark)
}

func (b *Bibliotek) inflectionSheets() (out []inflectionSheet) {
	want := b.inflections.get()
	for _, l := range inflectionLangs {
		out = append(out, inflectionSheet{l, maalnamnet(l),
			inflection.Rows(l), want[l]})
	}
	return out
}

// wholeTable is one way to inflect the word, as slaaupp has it: the forms
// by the names of the rows.
type wholeTable struct {
	Lemma string              `json:"lemma"`
	Forms map[string][]string `json:"forms"`
}

func (t wholeTable) first(row string) string {
	if f := t.Forms[row]; len(f) > 0 {
		return f[0]
	}
	return ""
}

// ways are the whole tables of the word in column i, and their marks.
// Another way to write the word («take» beside «ta») is not among them.
func (t SogaTabell) ways(i int) ([]wholeTable, [][]string) {
	all := t.Tables[t.Spaltor[i]]
	if len(all) == 0 {
		return nil, nil
	}
	lemma := all[0].Lemma
	if r := t.Radar[0]; r.hasBase() && i < len(r.Ruter) &&
		len(r.Ruter[i]) > 0 {
		lemma = endings.Bare(r.Ruter[i][0])
	}
	var out []wholeTable
	var tables []inflection.Table
	for _, w := range all {
		if !strings.EqualFold(w.Lemma, lemma) {
			continue
		}
		out = append(out, w)
		tables = append(tables, inflection.Table{Lemma: w.Lemma,
			Def: w.first("eintal bunde"), Plural: w.first("fleirtal ubunde"),
			PluralDef: w.first("fleirtal bunde"),
			Present:   w.first("presens"), Past: w.first("preteritum"),
			Participle: w.first("perfektum partisipp"),
			Neuter:     w.first("inkjekjøn")})
	}
	class, _ := splitClass(t.Klassa)
	return out, inflection.Marks(inflectionLang[t.Spaltor[i]], class, tables)
}

// single is column i with one form in each row, from the table way when
// there is one. want is for the infinitive.
func (t SogaTabell) single(i int, way *wholeTable, want []string) SogaTabell {
	t.Radar = slices.Clone(t.Radar)
	for n, r := range t.Radar {
		if i >= len(r.Ruter) || len(r.Ruter[i]) == 0 {
			continue
		}
		cell := r.Ruter[i]
		forms := make([]string, len(cell))
		for j, f := range cell {
			forms[j] = endings.Bare(f)
		}
		if way != nil && len(way.Forms[r.Namn]) > 0 {
			forms = way.Forms[r.Namn]
		}
		f := forms[0]
		if r.Namn == "infinitiv" || r.Namn == "imperativ" {
			f = inflection.ChooseForm(forms, want)
		}
		for _, c := range cell { // with its «å»
			if strings.EqualFold(endings.Bare(c), f) {
				f = c
				break
			}
		}
		r.Ruter = slices.Clone(r.Ruter)
		r.Ruter[i] = []string{f}
		t.Radar[n] = r
	}
	return t
}

// chosen is the table with only the forms the reader has chosen, and in the
// languages without a choice the first form in each row.
func (t SogaTabell) chosen(want wanted) SogaTabell {
	out := t
	out.Heads = map[string]string{}
	for i, name := range t.Spaltor {
		lang := inflectionLang[name]
		if len(t.Radar) == 0 {
			continue
		}
		if lang == "" {
			out = out.single(i, nil, nil)
			if name == t.Lang {
				out.Alt = nil
			}
			continue
		}
		if r := t.Radar[0]; r.Namn == "infinitiv" && i < len(r.Ruter) &&
			len(r.Ruter[i]) > 0 {
			out.Heads[name] = endings.Bare(r.Ruter[i][0])
		}
		ways, marks := t.ways(i)
		var way *wholeTable
		if len(ways) > 0 {
			way = &ways[inflection.Choose(marks, want[lang],
				inflection.Ours(lang, marks))]
		}
		out = out.single(i, way, want[lang])
		if name == t.Lang {
			out.Former, out.Alt = out.beside(i, t.Former), nil
		}
	}
	return out
}

// beside is the forms of column i that stand beside the word. The word
// itself is the one on the card: «kaste», also for who wants «å kasta».
func (t SogaTabell) beside(i int, now []string) []string {
	forms, _ := formsOf(t.besideRows(), i)
	if len(forms) > 0 && len(now) > 0 {
		forms[0] = now[0]
	}
	return forms
}

func (s Soga) chosen(want wanted) Soga {
	s.Boygning = slices.Clone(s.Boygning)
	for i, t := range s.Boygning {
		s.Boygning[i] = t.chosen(want)
	}
	return s
}

// endingTable is one of the whole ways to inflect the word.
type endingTable struct {
	Marks []string `json:"marks"`
	// Default: this is the one for who has not chosen.
	Default bool     `json:"default,omitempty"`
	Text    string   `json:"text"`
	Forms   []string `json:"forms"`
}

// endingTables are the ways for the language of Former; nil when there is
// only one.
func (t SogaTabell) endingTables() (out []endingTable) {
	i := slices.Index(t.Spaltor, t.Lang)
	if i < 0 || inflectionLang[t.Lang] == "" || len(t.Radar) == 0 {
		return nil
	}
	ways, marks := t.ways(i)
	if len(ways) < 2 {
		return nil
	}
	ours := inflection.Ours(inflectionLang[t.Lang], marks)
	for n := range ways {
		forms := t.single(i, &ways[n], nil).beside(i, t.Former)
		if marks[n] == nil {
			marks[n] = []string{} // [] and not null
		}
		out = append(out, endingTable{marks[n], n == ours,
			endings.Three(t.Klassa, forms, nil), forms})
	}
	return out
}

// chosenEnding is the forms this reader wants, and nothing beside them.
type chosenEnding struct {
	Text  string   `json:"text"`
	Forms []string `json:"forms"`
}

// withChosen adds the reader's forms to an answer. The rows are shared by
// all readers, and are not touched.
func (want wanted) withChosen(all []lineEnding) []lineEnding {
	all = slices.Clone(all)
	for i, e := range all {
		lang := inflectionLang[e.Lang]
		if lang == "" {
			continue
		}
		c := chosenEnding{endings.Three(e.Class, e.Forms, nil), e.Forms}
		if len(e.Tables) > 0 {
			marks := make([][]string, len(e.Tables))
			for n, t := range e.Tables {
				marks[n] = t.Marks
			}
			t := e.Tables[inflection.Choose(marks, want[lang],
				inflection.Ours(lang, marks))]
			c = chosenEnding{t.Text, t.Forms}
		}
		all[i].Chosen = &c
	}
	return all
}
