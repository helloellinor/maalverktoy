// tolkuib downloads Nynorskordboka and Bokmålsordboka, and writes the
// dictionary files the phone reads; see README.md.
//
//	go run ./cmd/tolkuib
//	go run ./cmd/tolkuib -maal nn
package main

import (
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"aasen/internal/endings"
	"aasen/internal/inflection"
	"aasen/internal/nedlasting"
	"aasen/internal/ordstore"
	"aasen/internal/uib"
)

const (
	defaultDir = "bøker/nedlasta/uib"
	source     = "https://ord.uib.no/"
	// Each of the two has about 90,000. A file with far fewer is broken,
	// and must not take the place of a good one.
	fewest = 60_000
)

// UiB's names for the languages; ours are nn and nb.
var theirs = map[string]string{"nn": "nn", "nb": "bm"}

func main() {
	dir := flag.String("mappa", defaultDir,
		"where the downloads are, and the finished files")
	langs := flag.String("maal", "nn,nb", "the languages")
	offline := flag.Bool("utan-nett", false,
		"use the downloads that are there")
	flag.Parse()
	for _, l := range strings.Split(*langs, ",") {
		n, out, err := run(*dir, l, *offline, fewest)
		if err != nil {
			fmt.Fprintf(os.Stderr, "tolkuib: %s: %v\n", l, err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "%6d articles in %s\n", n, out)
	}
}

func run(dir, lang string, offline bool, least int) (int, string, error) {
	name, ok := theirs[lang]
	if !ok {
		return 0, "", fmt.Errorf("no such language here")
	}
	articles := filepath.Join(dir, name+"-article.json.gz")
	concepts := filepath.Join(dir, name+"-concepts.json")
	if !offline {
		for _, f := range [][2]string{
			{source + name + "/fil/article.json.gz", articles},
			{source + name + "/concepts.json", concepts},
		} {
			if err := nedlasting.Refresh(f[0], f[1]); err != nil {
				return 0, "", err
			}
		}
	}
	s, err := read(lang, articles, concepts)
	if err != nil {
		return 0, "", err
	}
	if s.Len() < least {
		return 0, "", fmt.Errorf("only %d articles, so nothing was "+
			"written", s.Len())
	}
	st, err := os.Stat(articles)
	if err != nil {
		return 0, "", err
	}
	choices, err := json.Marshal(map[string]any{
		"default": inflection.Default(lang),
		"rows":    inflection.Rows(lang)})
	if err != nil {
		return 0, "", err
	}
	out := filepath.Join(dir, "ordbok-"+lang+".db")
	return s.Len(), out, s.Write(out, map[string]string{
		"lang":       lang,
		"source":     "ord.uib.no",
		"date":       st.ModTime().UTC().Format("2006-01-02"),
		"inflection": string(choices),
	})
}

func read(lang, articles, concepts string) (*ordstore.Store, error) {
	cf, err := os.Open(concepts)
	if err != nil {
		return nil, err
	}
	defer cf.Close()
	c, err := uib.ReadConcepts(cf)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", concepts, err)
	}
	f, err := os.Open(articles)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", articles, err)
	}
	s := ordstore.New()
	err = uib.Read(z, c, func(a uib.Article) error { return add(s, lang, a) })
	if err != nil {
		return nil, fmt.Errorf("%s: %w", articles, err)
	}
	return s, nil
}

// shown are the forms that stand beside a word: of a noun, a verb, an
// adjective and an adverb. An adverb has one superlative, a plain «Sup».
var shown = []string{"Sing Def", "Plur Ind", "Plur Def",
	"Pres", "Past", "<PerfPart>",
	"Pos Neuter Ind Sing", "Pos Plur", "Cmp", "Sup Ind", "Sup"}

// short is the first table as the library writes it on its cards, with the
// other ways to inflect the word after a slash: «-en, -er/-ar, -ene/-ane».
func short(a uib.Article) string {
	if len(a.Tables) == 0 {
		return ""
	}
	stems := make([]endings.Stem, len(a.Tables))
	for i, t := range a.Tables {
		var all []string
		for _, f := range t.Forms {
			all = append(all, f.Form)
		}
		stems[i] = endings.Of(a.Class, t.Lemma, all)
	}
	first := a.Tables[0]
	var cells [][]string
	for _, tag := range shown {
		i := slices.IndexFunc(first.Forms, func(f uib.Form) bool {
			return f.Tags == tag
		})
		if i < 0 {
			continue
		}
		usual := stems[0].Short(first.Forms[i].Form)
		cell := []string{usual}
		each := func(own bool, do func(int, string)) {
			for j, t := range a.Tables {
				for _, f := range t.Forms {
					if f.Tags == tag && (t.Lemma == first.Lemma) == own {
						do(j, f.Form)
					}
				}
			}
		}
		each(true, func(_ int, f string) {
			cell = append(cell, stems[0].Another(usual, f))
		})
		// Another way to write the word itself says something new only
		// when its ending does: «veren» beside «vêr, vêret».
		each(false, func(j int, f string) {
			if !slices.Contains(cell, stems[j].Short(f)) {
				cell = append(cell, endings.Bare(f))
			}
		})
		cells = append(cells, cell)
	}
	return endings.Line(cells)
}

// mark says what sets the tables of a word apart, so that the phone can
// show the forms the reader has chosen.
func mark(lang string, a uib.Article) {
	groups := map[string][]int{} // the tables of each way to write the word
	for i, t := range a.Tables {
		groups[t.Lemma] = append(groups[t.Lemma], i)
	}
	for _, at := range groups {
		var tables []inflection.Table
		for _, i := range at {
			t := a.Tables[i]
			form := func(tag string) string {
				for _, f := range t.Forms {
					if f.Tags == tag {
						return f.Form
					}
				}
				return ""
			}
			tables = append(tables, inflection.Table{
				Lemma: t.Lemma, Def: form("Sing Def"), Plural: form("Plur Ind"),
				PluralDef: form("Plur Def"), Present: form("Pres"),
				Past: form("Past"), Participle: form("<PerfPart>"),
				Neuter: form("Pos Neuter Ind Sing")})
		}
		all := inflection.Marks(lang, a.Class, tables)
		for n, marks := range all {
			a.Tables[at[n]].Marks = marks
		}
		if ours := inflection.Ours(lang, all); ours >= 0 {
			a.Tables[at[ours]].Default = true
		}
	}
	for i := range a.Tables {
		t := &a.Tables[i]
		if len(a.Tables) > 1 {
			t.Short = short(uib.Article{Class: a.Class,
				Tables: a.Tables[i : i+1]})
		}
		if lang != inflection.Nynorsk {
			continue
		}
		for _, tag := range []string{"Inf", "Imp"} {
			var same []int
			for j, f := range t.Forms {
				if f.Tags == tag {
					same = append(same, j)
				}
			}
			if len(same) < 2 {
				continue
			}
			var forms []string
			for _, j := range same {
				forms = append(forms, t.Forms[j].Form)
				t.Forms[j].Mark = inflection.FormMark(t.Forms[j].Form)
			}
			ours := inflection.ChooseForm(forms, inflection.Default(lang))
			t.Forms[same[slices.Index(forms, ours)]].Default = true
		}
	}
}

func add(s *ordstore.Store, lang string, a uib.Article) error {
	a.Short = short(a)
	mark(lang, a)
	for _, l := range a.Lemmas {
		s.Form(l, ordstore.Headword, a.ID)
	}
	for _, t := range a.Tables {
		for _, f := range t.Forms {
			s.Form(f.Form, ordstore.Inflected, a.ID)
		}
	}
	for _, f := range a.Old {
		s.Form(f, ordstore.Inflected, a.ID)
	}
	for _, p := range a.Phrases {
		s.Form(p.Text, ordstore.Phrase, a.ID)
	}
	return s.Add(a.ID, a.Lemmas[0], a)
}
