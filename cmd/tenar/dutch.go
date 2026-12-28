package main

// Dutch: a foreign language where slaaupp has more than the meanings, since
// the whole of Wiktionary's Dutch lies on its disk. Each entry comes with
// its article, its inflection and its own origin.

import (
	"context"
	"net/url"
	"strings"
)

const dutch = "nl"

// formRow is a row in the inflection of a word, as slaaupp has it.
type formRow struct {
	Group string   `json:"group,omitempty"` // «presens»
	Name  string   `json:"name"`            // «ik»
	Forms []string `json:"forms"`
}

// dutchSteps is how far a form may be from its word: «huisjes» is the
// plural of «huisje», and that the diminutive of «huis».
const dutchSteps = 3

// dutchEntry looks a word up. Nearly every noun is a form of a verb too:
// «huis» is «ik huis», of «huizen». So the entries come in Wiktionary's
// order, and each form is replaced by its word, in the same class only:
// «was» is of the verb «zijn», and not of «zijn» that means his. The lemma
// is that of the first entry.
func (b *Bibliotek) dutchEntry(ctx context.Context,
	form string) (Ordkjelda, string, error) {
	out := Ordkjelda{Kjelde: "wiktionary", Tittel: "Wiktionary"}
	done := map[string]bool{}
	number := map[string]int{}
	pages := map[string][]wiktionaryEntry{}
	var add func(word, class string, left int) error
	add = func(word, class string, left int) error {
		if left == 0 || done[word+"|"+class] {
			return nil
		}
		done[word+"|"+class] = true
		entries, there := pages[word]
		if !there {
			var err error
			entries, err = b.wiktionary(ctx, word, dutch)
			if err != nil {
				return err
			}
			pages[word] = entries
		}
		for _, e := range entries {
			if class != "" && e.PartOfSpeech != class {
				continue
			}
			one, lemma := foreignSource([]wiktionaryEntry{e}, word)
			for _, u := range one.Uppslag {
				e.fill(&u)
				key := u.Klassa + "|" + u.Lemma
				number[key]++
				u.Homonym = number[key]
				out.Uppslag = append(out.Uppslag, u)
			}
			if lemma != "" {
				if err := add(lemma, e.PartOfSpeech, left-1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	err := add(form, "", dutchSteps)
	if len(out.Uppslag) == 0 {
		return out, form, err
	}
	lemma := out.Uppslag[0].Lemma
	out.Lenkja = wiktionaryPage + url.PathEscape(lemma) + "#Dutch"
	return out, lemma, err
}

// fill gives u what only this kind of entry has.
func (e wiktionaryEntry) fill(u *Uppslag) {
	u.Article, u.Kjoen, u.Key, u.Table = e.Article, e.Gender, e.Key, e.Table
	u.Tal = len(u.Tydingar)
	for _, d := range e.Definitions {
		text, of := readSense(d.Definition)
		if text == "" || of != "" && of != u.Lemma {
			continue // as in foreignSource
		}
		var examples []string
		for _, x := range d.Examples {
			if s, _ := readSense(x.Example); s != "" {
				examples = append(examples, s)
			}
		}
		u.Doeme = append(u.Doeme, examples)
	}
	for _, s := range e.Chain {
		if s.Ord != "" {
			u.chain = append(u.chain, s)
		}
	}
}

// chainsOf is the origin of the first entry in each class, and that of the
// first class of all.
func chainsOf(k Ordkjelda) (first []Kjedeledd,
	all map[string][]Kjedeledd) {
	seen := map[string]bool{}
	for i, u := range k.Uppslag {
		if seen[u.Klassa] {
			continue
		}
		seen[u.Klassa] = true
		if len(u.chain) == 0 {
			continue
		}
		if all == nil {
			all = map[string][]Kjedeledd{}
		}
		all[u.Klassa] = u.chain
		if i == 0 {
			first = u.chain
		}
	}
	return first, all
}

// foreignTables is the inflection of the first entry in each class, which
// is the one on the card.
func foreignTables(page Ordside) (out []SogaTabell) {
	seen := map[string]bool{}
	for _, k := range page.Kjelder {
		for _, u := range k.Uppslag {
			if seen[u.Klassa] {
				continue
			}
			seen[u.Klassa] = true
			if len(u.Key) == 0 {
				continue
			}
			t := SogaTabell{Klassa: u.Klassa, Table: u.Table,
				Spaltor: []string{"nederlandsk"}, Lang: "nederlandsk",
				asIs: true}
			for _, r := range u.Key {
				t.Radar = append(t.Radar, SogaRad{Namn: r.Name,
					Vis: r.Name, Ruter: [][]string{r.Forms}})
			}
			t.Former, t.Alt = formsOf(t.besideRows(), 0)
			out = append(out, t)
		}
	}
	return out
}

// besideWord is «gaat · ging · gegaan»: whole forms, where the Norwegian
// words have endings.
func besideWord(forms []string) string {
	if len(forms) < 2 {
		return ""
	}
	return strings.Join(forms[1:min(4, len(forms))], " · ")
}

// wholeRow is a row in the whole table. Group is there where a new one
// begins.
type wholeRow struct{ Group, Name, Forms string }

func (t SogaTabell) WholeRows() (out []wholeRow) {
	group := ""
	for _, r := range t.Table {
		row := wholeRow{Name: r.Name, Forms: strings.Join(r.Forms, " · ")}
		if r.Group != group {
			group, row.Group = r.Group, r.Group
		}
		out = append(out, row)
	}
	return out
}
