// Package islex turns the ISLEX download into the two files slaaupp looks
// words up in: one article per line (NDJSON), and a sorted index of byte
// offsets into it.
//
// The download is LMF XML. An entry has one outer Sense. When that Sense
// holds equivalents of its own, it is the meaning, and the ones inside it
// are narrower uses. When it holds none, each Sense inside is a meaning.
package islex

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Article is one Icelandic headword.
type Article struct {
	Flid      int      `json:"flid"`
	Ord       string   `json:"ord"`
	Ordklasse string   `json:"ordklasse,omitempty"`
	Kjoen     string   `json:"kjoen,omitempty"`
	Former    []string `json:"former,omitempty"`
	Tydingar  []Sense  `json:"tydingar,omitempty"`
	// Bruk counts the examples and fixed phrases in the entry. Everyday
	// words have many and poetic ones none, so it tells «hestur» from
	// the ten other words for a horse.
	Bruk int `json:"bruk,omitempty"`
}

// Sense is one meaning with its equivalents, by ISO 639-3 code.
type Sense struct {
	Tekst     string              `json:"tekst,omitempty"`
	Merke     string              `json:"merke,omitempty"`
	Jamningar map[string][]string `json:"jamningar,omitempty"`
	Doeme     []Example           `json:"doeme,omitempty"`
	Under     []Sense             `json:"under,omitempty"`
}

// Example is one sentence, and the same sentence in the other languages.
type Example struct {
	Isl       string            `json:"isl,omitempty"`
	Jamningar map[string]string `json:"jamningar,omitempty"`
}

// node is any element. LMF puts everything in attributes and nesting, so
// one type is enough.
type node struct {
	XMLName  xml.Name
	ID       string `xml:"id,attr"`
	Att      string `xml:"att,attr"`
	Val      string `xml:"val,attr"`
	Language string `xml:"language,attr"`
	Written  string `xml:"writtenForm,attr"`
	Text     string `xml:",chardata"`
	Kids     []node `xml:",any"`
}

func (n node) all(name string) []node {
	var out []node
	for _, k := range n.Kids {
		if k.XMLName.Local == name {
			out = append(out, k)
		}
	}
	return out
}

func (n node) feat(att string) string {
	for _, f := range n.all("feat") {
		if f.Att == att {
			return clean(f.Val)
		}
	}
	return ""
}

// text gives the notes in Icelandic, or in any language when there are
// none: a narrower use often has its note only in the other language.
func (n node) text() string {
	var isl, other []string
	for _, t := range n.all("text") {
		s := clean(t.Text)
		switch {
		case s == "":
		case t.Language == "isl":
			isl = append(isl, s)
		default:
			other = append(other, s)
		}
	}
	if len(isl) == 0 {
		isl = other
	}
	return strings.Join(isl, "; ")
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

// Read calls each for every article in the XML, in the order they stand.
func Read(in io.Reader, each func(Article) error) error {
	d := xml.NewDecoder(in)
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		start, ok := t.(xml.StartElement)
		if !ok || start.Name.Local != "LexicalEntry" {
			continue
		}
		var n node
		if err := d.DecodeElement(&n, &start); err != nil {
			return err
		}
		a, err := article(n)
		if err != nil {
			return err
		}
		if err := each(a); err != nil {
			return err
		}
	}
}

func article(n node) (Article, error) {
	id, err := strconv.Atoi(strings.TrimPrefix(n.ID, "islex_"))
	if err != nil {
		return Article{}, fmt.Errorf("entry id %q: %w", n.ID, err)
	}
	a := Article{Flid: id, Ordklasse: n.feat("partOfSpeech")}
	for _, l := range n.all("Lemma") {
		a.Ord = l.feat("writtenForm")
	}
	if a.Ord == "" {
		return Article{}, fmt.Errorf("entry %s has no headword", n.ID)
	}
	for _, w := range n.all("WordForm") {
		if a.Kjoen == "" {
			a.Kjoen = w.feat("grammaticalGender")
		}
		if f := w.feat("writtenForm"); f != "" && f != a.Ord {
			a.Former = append(a.Former, f)
		}
	}
	for _, s := range n.all("Sense") {
		a.Tydingar = append(a.Tydingar, meanings(s)...)
		a.Bruk += uses(s)
	}
	return a, nil
}

func uses(n node) int {
	count := 0
	for _, k := range n.Kids {
		switch k.XMLName.Local {
		case "SenseExample", "VerbPhrase", "SemanticCollocation",
			"SemanticIdiomaticity":
			count++
		}
		count += uses(k)
	}
	return count
}

// meanings splits the outer Sense. Fixed phrases (VerbPhrase,
// SemanticCollocation, SemanticIdiomaticity) are left out: they translate
// the phrase and not the word, and «falla i unåde» is not what «hús» is
// called in Nynorsk. An entry with nothing but phrases has no meanings.
func meanings(n node) []Sense {
	inner := n.all("Sense")
	if len(n.all("Equivalent")) > 0 || len(inner) == 0 {
		return kept(sense(n))
	}
	var out []Sense
	for _, k := range inner {
		out = append(out, kept(sense(k))...)
	}
	return out
}

func kept(s Sense) []Sense {
	if s.Tekst == "" && len(s.Jamningar) == 0 && len(s.Under) == 0 &&
		len(s.Doeme) == 0 {
		return nil
	}
	return []Sense{s}
}

func sense(n node) Sense {
	s := Sense{Tekst: n.text(), Jamningar: equivalents(n)}
	for _, f := range n.all("feature") {
		if f.Att == "subjectField" && s.Merke == "" {
			s.Merke = f.text()
		}
	}
	for _, e := range n.all("SenseExample") {
		x := Example{Isl: e.text()}
		for lang, forms := range equivalents(e) {
			if x.Jamningar == nil {
				x.Jamningar = map[string]string{}
			}
			x.Jamningar[lang] = forms[0]
		}
		s.Doeme = append(s.Doeme, x)
	}
	for _, k := range n.all("Sense") {
		s.Under = append(s.Under, kept(sense(k))...)
	}
	return s
}

func equivalents(n node) map[string][]string {
	var out map[string][]string
	seen := map[string]bool{}
	for _, e := range n.all("Equivalent") {
		form := clean(e.Written)
		key := e.Language + "\t" + form
		if form == "" || e.Language == "" || seen[key] {
			continue
		}
		seen[key] = true
		if out == nil {
			out = map[string][]string{}
		}
		out[e.Language] = append(out[e.Language], form)
	}
	return out
}
