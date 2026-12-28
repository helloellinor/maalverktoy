// Package kaikki reads the Wiktionary extracts from kaikki.org: one JSON
// object per line, one per word and word class. It keeps what slaaupp
// shows, a tenth or so of the download.
package kaikki

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"aasen/internal/ordindex"
)

// Article is a word in one language and one word class.
type Article struct {
	Word string `json:"word"`
	Code string `json:"code"` // Wiktionary's own: non, nn, da, sv, is
	Lang string `json:"lang"` // Old Norse, Norwegian Nynorsk
	Pos  string `json:"pos"`  // as Wiktionary's headings: Noun, Proper noun
	// Gender is the first one the senses have. A Dutch noun may have two,
	// «masculine/neuter», and they decide between «de» and «het».
	Gender string `json:"gender,omitempty"`
	// Etymology is the templates of the etymology, as wikitext:
	// {{der|nn|non|hús}}. The number tells «Etymology 1» from 2.
	Etymology   []string `json:"etymology,omitempty"`
	EtymologyNr int      `json:"etymologyNr,omitempty"`
	Senses      []Sense  `json:"senses,omitempty"`
	Tables      [][]Form `json:"tables,omitempty"`
}

// Sense is one meaning, in English.
type Sense struct {
	Gloss    string   `json:"gloss"`
	Examples []string `json:"examples,omitempty"`
	// FormOf is the word this one is a form or a spelling of. It stands in
	// the gloss too: «plural of hest».
	FormOf string `json:"formOf,omitempty"`
}

// Form is one cell of an inflection table.
type Form struct {
	Form string   `json:"form"`
	Tags []string `json:"tags"`
}

type template struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

type link struct {
	Word string `json:"word"`
}

type entry struct {
	Word       string     `json:"word"`
	Lang       string     `json:"lang"`
	LangCode   string     `json:"lang_code"`
	Pos        string     `json:"pos"`
	Etymology  any        `json:"etymology_number"`
	Etymologys []template `json:"etymology_templates"`
	Inflection []template `json:"inflection_templates"`
	Forms      []struct {
		Form   string   `json:"form"`
		Tags   []string `json:"tags"`
		Source string   `json:"source"`
	} `json:"forms"`
	Senses []struct {
		Glosses  []string `json:"glosses"`
		Tags     []string `json:"tags"`
		Examples []struct {
			Text string `json:"text"`
		} `json:"examples"`
		FormOf []link `json:"form_of"`
		AltOf  []link `json:"alt_of"`
	} `json:"senses"`
}

// headings are Wiktionary's names where a capital letter is not enough.
var headings = map[string]string{
	"adj": "Adjective", "adv": "Adverb", "name": "Proper noun",
	"pron": "Pronoun", "det": "Determiner", "num": "Numeral",
	"prep": "Preposition", "conj": "Conjunction",
	"intj": "Interjection", "character": "Letter",
	"prep_phrase": "Prepositional phrase",
}

var genders = []string{"masculine", "feminine", "neuter"}

// dutchGenders are all the genders of a Dutch noun, in the order of the
// senses. Those of a sense that is only a form of another word count when
// there are no others: «het huisje» is a diminutive and nothing else. A word
// that is always in the plural has none, and says so.
func dutchGenders(e entry) string {
	var own, forms []string
	plural := false
	for _, s := range e.Senses {
		to := &own
		if len(s.FormOf)+len(s.AltOf) > 0 {
			to = &forms
		}
		for _, t := range s.Tags {
			if (t == "common-gender" || slices.Contains(genders, t)) &&
				!slices.Contains(*to, t) {
				*to = append(*to, t)
			}
			plural = plural || t == "plural-only"
		}
	}
	if len(own) == 0 {
		own = forms
	}
	if len(own) == 0 && plural {
		return "plural-only"
	}
	return strings.Join(own, "/")
}

// besideHeading is the plural and the diminutive of a Dutch noun, from the
// line under the heading: it has no table.
func besideHeading(e entry) [][]Form {
	var out []Form
	for _, f := range e.Forms {
		if f.Source != "" || f.Form == "" || f.Form == "-" ||
			len(f.Tags) == 0 {
			continue
		}
		if slices.ContainsFunc(f.Tags, func(t string) bool {
			return t != "plural" && t != "diminutive" && t != "neuter"
		}) || !slices.Contains(f.Tags, "plural") &&
			!slices.Contains(f.Tags, "diminutive") {
			continue // «alternative», «obsolete»
		}
		out = append(out, Form{f.Form, f.Tags})
	}
	if out == nil {
		return nil
	}
	return [][]Form{out}
}

func article(e entry) Article {
	a := Article{Word: e.Word, Code: e.LangCode, Lang: e.Lang,
		Pos: headings[e.Pos], EtymologyNr: number(e.Etymology)}
	if a.Pos == "" && e.Pos != "" {
		a.Pos = strings.ToUpper(e.Pos[:1]) + e.Pos[1:]
	}
	for _, t := range e.Etymologys {
		a.Etymology = append(a.Etymology, wikitext(t.Name, t.Args))
	}
	for _, s := range e.Senses {
		for _, t := range s.Tags {
			if a.Gender == "" && e.Pos == "noun" &&
				slices.Contains(genders, t) {
				a.Gender = t
			}
		}
		if len(s.Glosses) == 0 {
			continue
		}
		out := Sense{Gloss: strings.Join(s.Glosses, " ")}
		for _, x := range s.Examples {
			if x.Text != "" {
				out.Examples = append(out.Examples, x.Text)
			}
		}
		if of := append(s.FormOf, s.AltOf...); len(of) > 0 {
			out.FormOf = of[0].Word
		}
		a.Senses = append(a.Senses, out)
	}
	for _, f := range e.Forms {
		switch {
		case f.Source != "declension" && f.Source != "conjugation":
		case slices.Contains(f.Tags, "table-tags"):
			a.Tables = append(a.Tables, nil) // a new table begins
		case slices.Contains(f.Tags, "inflection-template"),
			slices.Contains(f.Tags, "class"), len(a.Tables) == 0,
			f.Form == "", f.Form == "-":
		default:
			t := &a.Tables[len(a.Tables)-1]
			*t = append(*t, Form{f.Form, f.Tags})
		}
	}
	if a.Code == "nl" && e.Pos == "noun" {
		a.Gender = dutchGenders(e)
	}
	switch {
	case unused[a.Code]:
		a.Tables = nil
	case a.Code == "nl" && e.Pos == "noun":
		a.Tables = besideHeading(e)
	case a.Code == "is" && e.Pos == "verb" && !finite(a.Tables):
		a.Tables = headForms(e)
	}
	if len(a.Tables) == 0 {
		if t := cells(e.Inflection); len(t) > 0 {
			a.Tables = [][]Form{t}
		}
	}
	return a
}

// unused are the languages slaaupp shows no Wiktionary table for.
var unused = map[string]bool{"da": true, "sv": true}

func finite(tables [][]Form) bool {
	for _, t := range tables {
		for _, f := range t {
			if slices.Contains(f.Tags, "indicative") {
				return true
			}
		}
	}
	return false
}

// headForms are the principal parts of an Icelandic verb, from the line
// under the heading. The extract has lost what the cells of nearly every
// such table mean, so the present is not known.
func headForms(e entry) [][]Form {
	out := []Form{{e.Word, []string{"infinitive"}}}
	for _, f := range e.Forms {
		if f.Source == "" && f.Form != "" && f.Form != "-" &&
			(slices.Contains(f.Tags, "past") ||
				slices.Contains(f.Tags, "supine")) &&
			!slices.Contains(f.Tags, "alternative") {
			out = append(out, Form{f.Form, f.Tags})
		}
	}
	if len(out) == 1 {
		return nil
	}
	return [][]Form{out}
}

var cellTags = map[byte]string{'n': "nominative", 'a': "accusative",
	'd': "dative", 'g': "genitive"}

// cells reads the strong forms of an Old Norse adjective from the cells
// its table is made of, {{non-decl-cell|góðan|asm|str}}: the extract has
// no table for most of them.
func cells(templates []template) []Form {
	var out []Form
	for _, t := range templates {
		at, _ := t.Args["2"].(string)
		if t.Name != "non-decl-cell" || t.Args["3"] != "str" ||
			len(at) < 2 || cellTags[at[0]] == "" {
			continue
		}
		tags := []string{cellTags[at[0]], "singular"}
		if at[1] == 'p' {
			tags[1] = "plural"
		}
		switch at[2:] {
		case "m":
			tags = append(tags, "masculine")
		case "f":
			tags = append(tags, "feminine")
		case "n":
			tags = append(tags, "neuter")
		}
		for _, f := range strings.Split(fmt.Sprint(t.Args["1"]), ",") {
			if f = strings.TrimSpace(f); f != "" && f != "-" {
				out = append(out, Form{f, tags})
			}
		}
	}
	return out
}

// number reads «1», 1 or «2.1» as the whole number in front.
func number(v any) int {
	s, _, _ := strings.Cut(fmt.Sprint(v), ".")
	n, _ := strconv.Atoi(s)
	return n
}

// wikitext writes a template with its numbered fields.
func wikitext(name string, args map[string]any) string {
	fields := []string{name}
	for i := 1; ; i++ {
		v, ok := args[strconv.Itoa(i)]
		if !ok {
			break
		}
		fields = append(fields, fmt.Sprint(v))
	}
	return "{{" + strings.Join(fields, "|") + "}}"
}

// Read calls each for every article.
func Read(in io.Reader, each func(Article) error) error {
	r := bufio.NewReaderSize(in, 1<<20)
	for n := 1; ; n++ {
		line, err := r.ReadBytes('\n')
		if len(strings.TrimSpace(string(line))) > 0 {
			var e entry
			if err := json.Unmarshal(line, &e); err != nil {
				return fmt.Errorf("line %d: %w", n, err)
			}
			if e.Word != "" && e.LangCode != "" {
				if err := each(article(e)); err != nil {
					return err
				}
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// Write reads the downloads one after another, and writes the articles
// and the index. It gives the number of articles per language.
func Write(in []io.Reader, articles, index io.Writer) (map[string]int,
	error) {
	w := ordindex.New(articles)
	count := map[string]int{}
	for _, r := range in {
		err := Read(r, func(a Article) error {
			count[a.Lang]++
			w.Add(a.Code, a.Word)
			return w.Article(a)
		})
		if err != nil {
			return nil, err
		}
	}
	return count, w.Finish(index)
}
