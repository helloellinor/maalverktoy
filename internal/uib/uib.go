// Package uib reads Nynorskordboka and Bokmålsordboka as the University of
// Bergen publishes them: one JSON object with every article in it. It keeps
// what a reader sees, and leaves out who wrote it and when.
package uib

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// Article is one article, with its abbreviations spelled out.
type Article struct {
	ID     int64    `json:"-"`
	Lemmas []string `json:"lemmas"`
	// Homograph tells «bank» 1 from 2; 0 when there is only one.
	Homograph int     `json:"homograph,omitempty"`
	Class     string  `json:"class,omitempty"`  // namnord, gjerningord
	Gender    string  `json:"gender,omitempty"` // hankjøn, as slaaupp has it
	Say       string  `json:"say,omitempty"`
	Origin    string  `json:"origin,omitempty"`
	Senses    []Sense `json:"senses,omitempty"`
	// Phrases are the fixed expressions, with meanings of their own.
	Phrases []Phrase `json:"phrases,omitempty"`
	Tables  []Table  `json:"tables,omitempty"`
	// Short is the endings beside the word: «-en, -er/-ar, -ene/-ane».
	Short string `json:"short,omitempty"`
	// Old are forms that were allowed before. They find the article, and
	// are not in its tables.
	Old []string `json:"-"`
}

// Sense is one meaning. Text is empty when only those under it say anything.
type Sense struct {
	Text     string   `json:"text,omitempty"`
	Examples []string `json:"examples,omitempty"`
	Under    []Sense  `json:"under,omitempty"`
}

// Phrase is a fixed expression.
type Phrase struct {
	Text   string  `json:"text"`
	Senses []Sense `json:"senses,omitempty"`
}

// Table is one way to inflect one of the lemmas.
type Table struct {
	Lemma  string `json:"lemma"`
	Gender string `json:"gender,omitempty"`
	Forms  []Form `json:"forms"`
	// Marks tell the table from the others of the word, and Short is its
	// own endings (internal/inflection, cmd/tolkuib).
	Marks []string `json:"marks,omitempty"`
	Short string   `json:"short,omitempty"`
	// Default: this is the table for who has not chosen, among those with
	// the same Lemma. Left out when there is only one.
	Default bool `json:"default,omitempty"`
}

// Form has the tags as they come: «Sing Def».
type Form struct {
	Form string `json:"form"`
	Tags string `json:"tags,omitempty"`
	// Mark tells it from another form with the same tags in the table.
	Mark string `json:"mark,omitempty"`
	// Default: and this is the one for who has not chosen.
	Default bool `json:"default,omitempty"`
}

// Concepts are the abbreviations, spelled out: «t_d» is «til dømes».
type Concepts map[string]string

// ReadConcepts reads concepts.json.
func ReadConcepts(r io.Reader) (Concepts, error) {
	var in struct {
		Concepts map[string]struct {
			Expansion string `json:"expansion"`
		} `json:"concepts"`
	}
	if err := json.NewDecoder(r).Decode(&in); err != nil {
		return nil, err
	}
	out := Concepts{}
	for id, c := range in.Concepts {
		// A few are not spelled out: «d_e» is only «d e».
		out[id] = strings.ReplaceAll(c.Expansion, "_", " ")
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no concepts")
	}
	return out, nil
}

// The download. One struct has every kind of element there is.
type element struct {
	Type     string    `json:"type_"`
	Content  words     `json:"content"`
	Items    []element `json:"items"`
	Elements []element `json:"elements"`
	// ID is a number on a definition, and a name on an abbreviation.
	ID          json.RawMessage `json:"id"`
	Text        string          `json:"text"`
	WordForm    string          `json:"word_form"`
	Lemmas      []lemmaRef      `json:"lemmas"`
	Numerator   json.RawMessage `json:"numerator"`
	Denominator json.RawMessage `json:"denominator"`
	Quote       *element        `json:"quote"`
	Explanation *element        `json:"explanation"`
	Article     *subArticle     `json:"article"`
}

// words is a text. One article has an empty list in its place.
type words string

func (w *words) UnmarshalJSON(b []byte) error {
	if string(b) == "[]" {
		return nil
	}
	return json.Unmarshal(b, (*string)(w))
}

// lemmaRef is an object, or only the word.
type lemmaRef struct{ Lemma string }

func (l *lemmaRef) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, &l.Lemma)
	}
	var o struct {
		Lemma string `json:"lemma"`
	}
	err := json.Unmarshal(b, &o)
	l.Lemma = o.Lemma
	return err
}

type body struct {
	Pronunciation []element `json:"pronunciation"`
	Etymology     []element `json:"etymology"`
	Definitions   []element `json:"definitions"`
}

type subArticle struct {
	Lemmas []lemmaRef `json:"lemmas"`
	Body   body       `json:"body"`
	// Some have no body, and the definitions stand here.
	Definitions []element `json:"definitions"`
}

type entry struct {
	Lemmas []struct {
		Lemma     string `json:"lemma"`
		Homograph int    `json:"hgno"`
		Paradigms []struct {
			Tags       []string        `json:"tags"`
			Group      string          `json:"inflection_group"`
			To         json.RawMessage `json:"to"`
			Inflection []struct {
				Tags []string `json:"tags"`
				Form string   `json:"word_form"`
			} `json:"inflection"`
		} `json:"paradigm_info"`
	} `json:"lemmas"`
	Body body `json:"body"`
}

// Read calls take for each article in the download, in the order it has.
func Read(r io.Reader, c Concepts, take func(Article) error) error {
	d := json.NewDecoder(r)
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return fmt.Errorf("not an object of articles: %v %v", t, err)
	}
	for d.More() {
		t, err := d.Token()
		if err != nil {
			return err
		}
		id, err := strconv.ParseInt(fmt.Sprint(t), 10, 64)
		if err != nil {
			return fmt.Errorf("article id: %w", err)
		}
		var e entry
		if err := d.Decode(&e); err != nil {
			return fmt.Errorf("article %d: %w", id, err)
		}
		a := c.article(id, e)
		if len(a.Lemmas) == 0 {
			continue
		}
		if err := take(a); err != nil {
			return err
		}
	}
	// A file that was cut short must not look like a small dictionary.
	_, err := d.Token()
	return err
}

func (c Concepts) article(id int64, e entry) Article {
	a := Article{ID: id}
	var genders []string
	for _, l := range e.Lemmas {
		word := choice(tidy(l.Lemma))
		if word == "" {
			continue
		}
		if !slices.Contains(a.Lemmas, word) {
			a.Lemmas = append(a.Lemmas, word)
		}
		if a.Homograph == 0 {
			a.Homograph = l.Homograph
		}
		for _, p := range l.Paradigms {
			if a.Class == "" {
				// A few have no tags, only «ADJ_regular».
				g, _, _ := strings.Cut(p.Group, "_")
				a.Class = class(append(p.Tags, g))
			}
			t := Table{Lemma: word, Gender: gender(p.Tags)}
			for _, f := range p.Inflection {
				if w := tidy(f.Form); w != "" {
					t.Forms = append(t.Forms, Form{Form: w,
						Tags: strings.Join(f.Tags, " ")})
				}
			}
			if len(p.To) > 0 && string(p.To) != "null" {
				for _, f := range t.Forms {
					a.Old = append(a.Old, f.Form)
				}
				continue
			}
			if t.Gender != "" && !slices.Contains(genders, t.Gender) {
				genders = append(genders, t.Gender)
			}
			if len(t.Forms) > 0 && !slices.ContainsFunc(a.Tables,
				t.same) {
				a.Tables = append(a.Tables, t)
			}
		}
	}
	a.Gender = genderOf(genders)
	a.Say = c.join(e.Body.Pronunciation, ", ")
	a.Origin = c.join(e.Body.Etymology, "; ")
	a.Senses, a.Phrases = c.senses(e.Body.Definitions)
	return a
}

func (t Table) same(o Table) bool {
	return t.Lemma == o.Lemma && t.Gender == o.Gender &&
		slices.Equal(t.Forms, o.Forms)
}

// senses gives the meanings, and the expressions that stand among them. One
// definition is often only a box round the numbered ones, and is opened.
func (c Concepts) senses(defs []element) (out []Sense, ph []Phrase) {
	for _, d := range defs {
		var s Sense
		var text []string
		for _, e := range d.Elements {
			switch e.Type {
			case "explanation":
				if t := c.text(e); t != "" {
					text = append(text, t)
				}
			case "example":
				if t := c.example(e); t != "" {
					s.Examples = append(s.Examples, t)
				}
			case "definition":
				u, p := c.senses([]element{e})
				s.Under = append(s.Under, u...)
				ph = append(ph, p...)
			case "sub_article":
				p, more := c.phrase(e)
				if p.Text != "" {
					ph = append(ph, p)
				}
				ph = append(ph, more...)
			}
		}
		s.Text = strings.Join(text, "; ")
		switch {
		case s.Text == "" && len(s.Examples) == 0:
			out = append(out, s.Under...)
		default:
			out = append(out, s)
		}
	}
	return out, ph
}

func (c Concepts) example(e element) string {
	if e.Quote == nil {
		return ""
	}
	t := c.text(*e.Quote)
	if e.Explanation != nil {
		if x := c.text(*e.Explanation); x != "" && t != "" {
			t += " (" + x + ")"
		}
	}
	return t
}

func (c Concepts) phrase(e element) (Phrase, []Phrase) {
	lemmas := e.Lemmas
	var defs []element
	if a := e.Article; a != nil {
		if len(a.Lemmas) > 0 {
			lemmas = a.Lemmas
		}
		defs = append(a.Body.Definitions, a.Definitions...)
	}
	if len(lemmas) == 0 {
		return Phrase{}, nil
	}
	var p Phrase
	p.Text = choice(tidy(lemmas[0].Lemma))
	var more []Phrase
	p.Senses, more = c.senses(defs)
	return p, more
}

// choice writes «[helle|kaste]» as «helle/kaste».
func choice(s string) string {
	return strings.NewReplacer("[", "", "]", "", "|", "/").Replace(s)
}

func (c Concepts) join(all []element, by string) string {
	var out []string
	for _, e := range all {
		if t := c.text(e); t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, by)
}

// text puts the items in where the content has a «$».
func (c Concepts) text(e element) string {
	return tidy(c.fill(string(e.Content), e.Items))
}

// fill leaves a «$» that has no item: that one is the money.
func (c Concepts) fill(content string, items []element) string {
	var b strings.Builder
	for _, r := range content {
		if r != '$' || len(items) == 0 {
			b.WriteRune(r)
			continue
		}
		b.WriteString(c.item(items[0]))
		items = items[1:]
	}
	return b.String()
}

func (c Concepts) item(e element) string {
	switch {
	case e.Type == "article_ref":
		if e.WordForm != "" {
			return e.WordForm
		}
		if len(e.Lemmas) > 0 {
			return e.Lemmas[0].Lemma
		}
		return ""
	case e.Type == "fraction":
		return number(e.Numerator) + "/" + number(e.Denominator)
	case e.Text != "":
		return c.fill(e.Text, e.Items) // «CO$», with a small 2
	case e.Content != "":
		return c.fill(string(e.Content), e.Items)
	}
	id := number(e.ID)
	if x, ok := c[id]; ok {
		return x
	}
	return id
}

// number is a number or a string, as text.
func number(b json.RawMessage) string {
	if string(b) == "null" {
		return ""
	}
	return strings.Trim(string(b), `"`)
}

func tidy(s string) string { return strings.Join(strings.Fields(s), " ") }

// The classes and genders have the names slaaupp gives them, for the reader
// puts what the two say on the same card.
var classes = map[string]string{
	"NOUN": "namnord", "PROPN": "namnord", "VERB": "gjerningord",
	"ADJ": "kjenneord", "ADV": "biord", "PRON": "pronomen",
	"ADP": "preposisjon", "CCONJ": "bindeord", "SCONJ": "bindeord",
	"INFM": "bindeord", "DET": "determinativ", "NUM": "determinativ",
	"INTJ": "interjeksjon", "ABBR": "forkorting", "SYM": "symbol",
	"PFX": "prefiks", "COMPPFX": "prefiks", "EXPR": "uttrykk",
}

func class(tags []string) string {
	for _, t := range tags {
		if c := classes[t]; c != "" {
			return c
		}
	}
	return ""
}

func gender(tags []string) string {
	if !slices.Contains(tags, "NOUN") && !slices.Contains(tags, "ABBR") {
		return ""
	}
	for _, t := range tags {
		switch t {
		case "Masc":
			return "hankjøn"
		case "Fem":
			return "hokjøn"
		case "Neuter":
			return "inkjekjøn"
		}
	}
	return ""
}

// genderOf is the gender of a word that can have more than one.
func genderOf(all []string) string {
	var out []string
	for _, g := range []string{"hankjøn", "hokjøn", "inkjekjøn"} {
		if slices.Contains(all, g) {
			out = append(out, g)
		}
	}
	if slices.Equal(out, []string{"hankjøn", "hokjøn"}) {
		return "samkjøn"
	}
	return strings.Join(out, "/")
}
