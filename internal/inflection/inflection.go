// Package inflection picks one of the ways a word may be inflected. The
// dictionaries allow several: «gjester, gjestene» and «gjestar, gjestane».
// Each way is a whole table, and the choice is always among whole tables:
// «blokk» is «-a, -er, -ene» or «-en, -ar, -ane», and never a mix.
//
// Every table gets marks that say what sets it apart from the others of the
// same word, and a reader's choice is a list of marks. The library and the
// phone's dictionary files (cmd/tolkuib) get theirs here, so a reader sees
// the same with a network and without. SPEC.md, Inflection, has the shape.
package inflection

import (
	"slices"
	"strings"
)

// Nynorsk and Bokmaal are the languages with a choice.
const (
	Nynorsk = "nn"
	Bokmaal = "nb"
)

// Way is one of the choices in a row, and words that show what it does.
type Way struct {
	Mark  string `json:"mark"`
	Words string `json:"words"`
}

// Row is one thing to choose. The first way is ours.
type Row struct {
	Name string `json:"name"`
	Ways []Way  `json:"ways"`
}

// The rows as the reader sees them.
var rows = map[string][]Row{
	Nynorsk: {
		{"fleirtal", []Way{{"norse", "gjester, reimar"},
			{"ar", "gjestar, reimar"}, {"er", "gjester, reimer"}}},
		{"hokjøn", []Way{{"f", "blokka"}, {"m", "blokken"}}},
		{"infinitiv", []Way{{"inf-a", "å kasta"}, {"inf-e", "å kaste"}}},
		{"preteritum", []Way{{"norse-past", "bruka"},
			{"e-past", "brukte"}}},
		{"perfektum partisipp", []Way{{"strong", "teke"},
			{"weak", "tatt"}}},
		{"inkjekjøn", []Way{{"short-neuter", "ope"},
			{"t-neuter", "opent"}}},
		{"omlyd", []Way{{"umlaut", "born, lyser"},
			{"no-umlaut", "barn, lus"}}},
	},
	Bokmaal: {
		{"hokjøn", []Way{{"usual-f", "jenta, klassen"},
			{"f", "jenta, klassa"}, {"m", "jenten, klassen"}}},
		{"preteritum", []Way{{"et", "kastet"}, {"a", "kasta"}}},
		{"fleirtal bunde", []Way{{"usual-def", "husene, barna"},
			{"def-a", "husa, barna"}, {"def-ene", "husene, barnene"}}},
	},
}

// defaults has our way in each row. The order is the one Choose goes by:
// the gender decides before the plural, for «blokka» has only «blokker».
var defaults = map[string][]string{
	Nynorsk: {"f", "umlaut", "norse", "strong", "norse-past",
		"short-neuter", "inf-a"},
	Bokmaal: {"usual-f", "et", "usual-def"},
}

// Rows are the choices in a language.
func Rows(lang string) []Row { return rows[lang] }

// Default is our choice.
func Default(lang string) []string { return slices.Clone(defaults[lang]) }

// Valid is one mark for each row, in the right order: the first in want
// that belongs there, and otherwise ours.
func Valid(lang string, want []string) []string {
	out := Default(lang)
	for i, d := range out {
		for _, r := range rows[lang] {
			if r.has(d) {
				if j := slices.IndexFunc(want, r.has); j >= 0 {
					out[i] = want[j]
				}
			}
		}
	}
	return out
}

func (r Row) has(mark string) bool {
	return slices.ContainsFunc(r.Ways, func(w Way) bool {
		return w.Mark == mark
	})
}

// Table is what tells one way to inflect a word from another. An empty
// form is one the table does not have.
type Table struct {
	Lemma                     string
	Def, Plural, PluralDef    string
	Present, Past, Participle string
	Neuter                    string // of an adjective: «ope»
}

// gender is seen from the form, since that is all the library has: then the
// phone's files, which could know better, never say another thing. A word
// that is only in the plural has none.
func (t Table) gender() string {
	switch {
	case t.Def == "":
		return ""
	case strings.HasSuffix(t.Def, "a"):
		return "hokjøn"
	case strings.HasSuffix(t.Def, "et"):
		return "inkjekjøn"
	}
	return "hankjøn"
}

// Marks are the marks of each of the tables of one word. A mark that all
// of them have says nothing, and is left out.
func Marks(lang, class string, tables []Table) [][]string {
	all := make([][]string, len(tables))
	for i, t := range tables {
		switch {
		case class == "namnord" && lang == Nynorsk:
			all[i] = append(genders(tables, t), nynorskNoun(t)...)
		case class == "namnord" && lang == Bokmaal:
			all[i] = append(genders(tables, t), bokmaalNoun(tables, t)...)
		case class == "gjerningord" && lang == Nynorsk:
			all[i] = nynorskVerb(t)
		case class == "gjerningord" && lang == Bokmaal:
			all[i] = mark(nil, strings.HasSuffix(t.Past, "et"), "et")
			all[i] = mark(all[i], strings.HasSuffix(t.Past, "a"), "a")
		case class == "kjenneord" && lang == Nynorsk &&
			strings.HasSuffix(t.Lemma, "en") && t.Neuter != "":
			long := strings.HasSuffix(t.Neuter, "nt")
			all[i] = either(nil, long, "t-neuter", "short-neuter")
		}
	}
	out := make([][]string, len(all))
	for i, marks := range all {
		for _, m := range marks {
			if slices.ContainsFunc(all, func(o []string) bool {
				return !slices.Contains(o, m)
			}) {
				out[i] = append(out[i], m)
			}
		}
	}
	return out
}

func mark(to []string, ok bool, name string) []string {
	if ok {
		return append(to, name)
	}
	return to
}

func either(to []string, ok bool, yes, no string) []string {
	if ok {
		return append(to, yes)
	}
	return append(to, no)
}

// genders marks a word that may be both feminine and masculine. When the
// choice is with the neuter, the dictionary's own order stands.
func genders(all []Table, t Table) []string {
	has := func(g string) bool {
		return slices.ContainsFunc(all, func(o Table) bool {
			return o.gender() == g
		})
	}
	if !has("hokjøn") || !has("hankjøn") {
		return nil
	}
	out := mark(nil, t.gender() == "hokjøn", "f")
	return mark(out, t.gender() == "hankjøn", "m")
}

func nynorskNoun(t Table) []string {
	if t.Plural == "" {
		return nil
	}
	out := either(nil, umlaut(t.Lemma, t.Plural), "umlaut", "no-umlaut")
	end := ""
	for _, e := range []string{"ar", "er"} {
		if strings.HasSuffix(t.Plural, e) && t.Plural != t.Lemma {
			end = e
		}
	}
	if end == "" {
		return out
	}
	want := lastPart(plurals, t.Lemma, 2)
	if want == "" {
		want = "er"
		if t.gender() == "hankjøn" {
			want = "ar"
		}
	}
	return mark(append(out, end), end == want, "norse")
}

func bokmaalNoun(all []Table, t Table) []string {
	var out []string
	if g := t.gender(); g == "hokjøn" || g == "hankjøn" {
		return mark(out, (g == "hokjøn") == Feminine(t.Lemma), "usual-f")
	} else if t.PluralDef == "" {
		return nil
	}
	eyes := func(o Table) bool { return strings.HasSuffix(o.Plural, "øyne") }
	ene := strings.HasSuffix(t.PluralDef, "ne")
	if ene && !eyes(t) && slices.ContainsFunc(all, eyes) {
		return nil // «øyer, øyene» is allowed, and nobody has such eyes
	}
	out = either(out, ene, "def-ene", "def-a")
	return mark(out, ene != strings.HasSuffix(t.Lemma, "barn"), "usual-def")
}

func nynorskVerb(t Table) []string {
	var out []string
	if t.Participle != "" {
		out = either(out, strings.HasSuffix(t.Participle, "e"),
			"strong", "weak")
	}
	if t.Past == "" {
		return out
	}
	a := strings.HasSuffix(t.Present, "ar") && strings.HasSuffix(t.Past, "a")
	if !a {
		out = append(out, "e-past")
	}
	if lastPart(eVerbs, t.Lemma, 3) != "" {
		// «flytter, flytte», and not «flyttar, flytte»
		return mark(out, !a && !strings.HasSuffix(t.Present, "ar"),
			"norse-past")
	}
	return mark(out, a, "norse-past")
}

// vowelShift has the vowels that change in a plural: «kraft, krefter»,
// «lus, lyser», «barn, born». «konto, konti» is something else.
var vowelShift = map[string]bool{"ae": true, "ao": true, "aø": true,
	"oø": true, "uy": true, "åæ": true, "åe": true}

func umlaut(lemma, plural string) bool {
	a, b := vowels(strings.TrimSuffix(lemma, "e")), vowels(plural)
	n := len(a) - 1
	return n >= 0 && len(b) > n && slices.Equal(a[:n], b[:n]) &&
		vowelShift[string(a[n])+string(b[n])]
}

func vowels(s string) (out []rune) {
	for _, r := range s {
		if strings.ContainsRune("aeiouyæøåé", r) {
			out = append(out, r)
		}
	}
	return out
}

// Ours is the number of our table, the one with "default" in the files and
// the answers; -1 when there is nothing to choose among.
func Ours(lang string, marks [][]string) int {
	if len(marks) < 2 {
		return -1
	}
	return Choose(marks, defaults[lang], -1)
}

// Choose is the number of the table a reader gets: of those left, keep the
// ones that have the next mark in want, if there are any. Are there several
// in the end, it is ours when that is among them, and else the first.
func Choose(marks [][]string, want []string, ours int) int {
	left := make([]int, len(marks))
	for i := range left {
		left[i] = i
	}
	for _, m := range want {
		var keep []int
		for _, i := range left {
			if slices.Contains(marks[i], m) {
				keep = append(keep, i)
			}
		}
		if len(keep) > 0 {
			left = keep
		}
	}
	if len(left) == 0 {
		return 0
	}
	if slices.Contains(left, ours) {
		return ours
	}
	return left[0]
}

// FormMark is the mark of one form where a table has several in one place:
// the Nynorsk infinitive «kaste, kasta», and the imperative with them.
func FormMark(form string) string {
	switch {
	case strings.HasSuffix(form, "a"):
		return "inf-a"
	case strings.HasSuffix(form, "e"):
		return "inf-e"
	}
	return ""
}

// ChooseForm is the form a reader gets where a table has several. An
// imperative without an ending has no mark, and stands when it is first.
func ChooseForm(forms, want []string) string {
	if len(forms) == 0 {
		return ""
	}
	if FormMark(forms[0]) != "" {
		for _, f := range forms {
			if slices.Contains(want, FormMark(f)) {
				return f
			}
		}
	}
	return forms[0]
}
