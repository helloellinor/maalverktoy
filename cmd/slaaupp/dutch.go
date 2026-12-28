package main

// Dutch, from the English Wiktionary on disk. It is a language for looking
// words up in, and not a source for the Norwegian ones: only /wiktionary
// and /kjede with its name answer in it. The file is its own, beside that
// of the Nordic languages, and is made by cmd/tolkwiktionary.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"aasen/internal/kaikki"
)

const (
	dutchCode = "nl"
	dutchFile = "wiktionary-nl.ndjson"
)

func findDutchBase() (islexbase, bool) {
	if s := os.Getenv("SLAAUPP_WIKTIONARY"); s != "" {
		return islexBaseVed(filepath.Join(filepath.Dir(heimStig(s)),
			dutchFile))
	}
	s, ok := finnOppover(filepath.Join(
		filepath.Dir(wiktionaryNedlastingStig), dutchFile))
	if !ok {
		return islexbase{}, false
	}
	return islexBaseVed(s)
}

func dutchNotice() string {
	if b, ok := findDutchBase(); ok {
		return b.ndjson
	}
	return "missing, asks the website; run cmd/tolkwiktionary -berre nl"
}

// formRow is a row in the inflection of a word: «ik ga» in the group
// «presens».
type formRow struct {
	Group string   `json:"group,omitempty"`
	Name  string   `json:"name"`
	Forms []string `json:"forms"`
}

// addDutch gives the answer what only the disk knows: the article, the
// gender, the inflection and the origin of this very entry.
func (w *wiktionaryArtikkel) addDutch(a kaikki.Article) {
	w.Article = dutchArticle(a.Gender)
	w.Gender = dutchGender(a.Gender)
	w.Key, w.Table = dutchRows(a)
	w.Chain = lesKjede(strings.Join(diskMalar(a), " ")).Steg
}

// dutchArticle is «de», «het» or both.
func dutchArticle(gender string) string {
	if gender == "" {
		return ""
	}
	all := strings.Split(gender, "/")
	switch {
	case !slices.Contains(all, "neuter"):
		return "de"
	case len(all) == 1:
		return "het"
	}
	return "de/het"
}

func dutchGender(gender string) string {
	switch gender {
	case "common-gender", "masculine/feminine", "feminine/masculine":
		return "samkjøn"
	}
	return norroentKjoen(gender)
}

// A slotRule says which cells of Wiktionary's table a row has.
type slotRule struct {
	group, name string
	with        []string
	without     []string
}

func rule(group, name, with, without string) slotRule {
	return slotRule{group, name, strings.Fields(with),
		strings.Fields(without)}
}

const (
	marked = "formal archaic colloquial Flanders subjunctive imperative " +
		"participle"
	comparison = "comparative superlative"
)

// The rows of a verb. In the present, «gaat · ga» is «jij gaat» and
// «ga jij»; of a verb in two parts, «staat op · opstaat» is the main
// clause and the subordinate one.
var dutchVerb = []slotRule{
	rule("presens", "ik", "first-person present singular", marked),
	rule("presens", "jij", "second-person present singular", marked),
	rule("presens", "u", "second-person present singular formal",
		"archaic"),
	rule("presens", "hij", "third-person present singular", marked),
	rule("presens", "wij", "plural present", marked),
	rule("presens", "gij", "second-person present singular Flanders", ""),
	rule("preteritum", "ik", "first-person past singular", marked),
	rule("preteritum", "wij", "plural past", marked),
	rule("preteritum", "gij", "second-person past singular Flanders", ""),
	rule("imperativ", "eintal", "imperative singular", "archaic"),
	rule("imperativ", "gamalt fleirtal", "imperative plural", ""),
	rule("gamal konjunktiv", "presens", "subjunctive present singular", ""),
	rule("gamal konjunktiv", "preteritum", "subjunctive past singular", ""),
	rule("partisipp", "presens", "participle present", ""),
	rule("partisipp", "perfektum", "participle past", ""),
}

var dutchVerbKey = []slotRule{
	rule("", "presens", "third-person present singular", marked),
	rule("", "preteritum", "third-person past singular", marked),
	rule("", "perfektum partisipp", "participle past", ""),
}

// The rows of an adjective: «mooi», «een mooie dag», «een mooi huis»,
// «het mooie huis», «iets moois».
var dutchAdjective = slices.Concat(
	degree("positiv", "", comparison),
	degree("komparativ", "comparative", ""),
	degree("superlativ", "superlative", ""))

func degree(name, with, without string) []slotRule {
	return []slotRule{
		rule(name, "åleine", with+" predicative", without),
		rule(name, "de-ord", with+" indefinite masculine", without),
		rule(name, "het-ord", with+" indefinite neuter", without),
		rule(name, "bunde", with+" definite", without),
		rule(name, "etter iets", with+" partitive", without),
	}
}

var dutchAdjectiveKey = []slotRule{
	rule("", "med -e", "definite", comparison),
	rule("", "komparativ", "comparative predicative", ""),
	rule("", "superlativ", "superlative predicative", ""),
}

var dutchNounKey = []slotRule{
	rule("", "fleirtal", "plural", "diminutive"),
	rule("", "diminutiv", "diminutive", "plural"),
}

// dutchRows are the forms one most often needs, with the word itself first,
// and the whole table when it has more than them.
func dutchRows(a kaikki.Article) (key, table []formRow) {
	first, rules, all := "", []slotRule(nil), []slotRule(nil)
	switch lesKlassa(a.Pos) {
	case klasseNamnord:
		first, rules = "eintal", dutchNounKey
		if a.Gender == "plural-only" {
			first = "fleirtal"
		}
	case klasseGjerningord:
		first, rules, all = "infinitiv", dutchVerbKey, dutchVerb
	case klasseKjenneord:
		first, rules, all = "positiv", dutchAdjectiveKey, dutchAdjective
	default:
		return nil, nil
	}
	key = fillRows(rules, a.Tables)
	if len(key) == 0 {
		return nil, nil
	}
	for i := range key {
		if key[i].Name == "superlativ" { // «het mooist» in the table
			key[i].Forms = bareSuperlatives(key[i].Forms)
		}
	}
	key = append([]formRow{{Name: first, Forms: []string{a.Word}}}, key...)
	return key, fillRows(all, a.Tables)
}

func bareSuperlatives(forms []string) (out []string) {
	for _, f := range forms {
		if f = strings.TrimPrefix(f, "het "); !finst(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// fillRows leaves out the rows that have no forms. The form in a main
// clause comes first.
func fillRows(rules []slotRule, tables [][]kaikki.Form) (out []formRow) {
	for _, r := range rules {
		row := formRow{Group: r.group, Name: r.name}
		for _, t := range tables {
			for _, sub := range []bool{false, true} {
				for _, f := range t {
					if r.fits(f.Tags) && !finst(row.Forms, f.Form) &&
						finst(f.Tags, "subordinate-clause") == sub {
						row.Forms = append(row.Forms, f.Form)
					}
				}
			}
		}
		if len(row.Forms) > 0 {
			out = append(out, row)
		}
	}
	return out
}

func (r slotRule) fits(tags []string) bool {
	has := func(t string) bool { return finst(tags, t) }
	return !slices.ContainsFunc(r.with, func(t string) bool {
		return !has(t)
	}) && !slices.ContainsFunc(r.without, has)
}
