// Command eksport turns the Norsk ordbank full-form list into the XML
// source that Apple's Dictionary Development Kit builds a dictionary
// from. Every form of a word is an index key for the word's entry, so
// Look Up on «geipte» shows the entry «geipe» with its forms.
//
//	eksport -klasse verb < ordbank.tsv > Ordbanken.xml
package main

import (
	"bufio"
	"flag"
	"fmt"
	"html"
	"os"
	"strings"
)

// The two XML namespaces of a dictionary source file.
const (
	xhtmlNS = "http://www.w3.org/1999/xhtml"
	dictNS  = "http://www.apple.com/DTDs/" +
		"DictionaryService-1.0.rng"
)

// word is one lemma with its forms, per slot, in file order.
type word struct {
	id, lemma, class, gender string
	slots                    []string
	forms                    map[string][]form
}

// form is one written form; normed tells whether the current norm
// allows it.
type form struct {
	text   string
	normed bool
}

// rows gives, per word class, the slots shown and their labels.
var rows = map[string][][2]string{
	"verb": {
		{"inf", "infinitiv"}, {"pres", "presens"},
		{"pret", "preteritum"},
		{"perf-part", "perfektum partisipp"},
		{"imp", "imperativ"}, {"inf pass", "s-form"},
	},
	"subst": {
		{"eint ub", "eintal ubunde"}, {"eint bu", "eintal bunde"},
		{"fl ub", "fleirtal ubunde"}, {"fl bu", "fleirtal bunde"},
	},
	"adj": {
		{"pos m/f ub eint", "hankjøn og hokjøn"},
		{"pos nøyt ub eint", "inkjekjøn"},
		{"pos bu eint", "bunde"}, {"pos fl", "fleirtal"},
		{"komp", "komparativ"}, {"sup ub", "superlativ"},
	},
}

var classNames = map[string]string{
	"verb": "gjerningsord", "subst": "namnord", "adj": "kjenneord",
}

var genders = map[string]string{
	"mask": "hankjøn", "fem": "hokjøn", "nøyt": "inkjekjøn",
}

// parseTags splits the tag field into word class, gender, slot and
// whether the form is within the norm.
func parseTags(tags string) (class, gender, slot string, normed bool) {
	var rest []string
	for i, t := range strings.Fields(tags) {
		switch {
		case i == 0:
			class = t
		case strings.HasPrefix(t, "<"), t == "appell", t == "prop":
		case t == "normert":
			normed = true
		case t == "unormert":
		case genders[t] != "" && class == "subst":
			gender = genders[t]
		default:
			rest = append(rest, t)
		}
	}
	return class, gender, strings.Join(rest, " "), normed
}

// add records one form of w in slot, keeping the first spelling order.
func (w *word) add(slot, text string, normed bool) {
	fs := w.forms[slot]
	for i := range fs {
		if fs[i].text == text {
			fs[i].normed = fs[i].normed || normed
			return
		}
	}
	if fs == nil {
		w.slots = append(w.slots, slot)
	}
	w.forms[slot] = append(fs, form{text, normed})
}

// keys gives every distinct spelling of w, the lemma first.
func (w *word) keys() []string {
	keys := []string{w.lemma}
	seen := map[string]bool{w.lemma: true}
	for _, slot := range w.slots {
		for _, f := range w.forms[slot] {
			if !seen[f.text] {
				seen[f.text] = true
				keys = append(keys, f.text)
			}
		}
	}
	return keys
}

func main() {
	only := flag.String("klasse", "verb",
		"word class to export: verb, subst, adj or alle")
	max := flag.Int("maks", 0, "stop after this many words (0: all)")
	flag.Parse()

	var order []*word
	byID := map[string]*word{}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	for in.Scan() {
		f := strings.Split(in.Text(), "\t")
		if len(f) < 4 || strings.HasPrefix(f[0], "*") {
			continue
		}
		class, gender, slot, normed := parseTags(f[3])
		w := byID[f[0]]
		if w == nil {
			w = &word{id: f[0], lemma: f[1], class: class,
				gender: gender, forms: map[string][]form{}}
			byID[f[0]] = w
			order = append(order, w)
		}
		if class != w.class || strings.Contains(f[2], " ") {
			continue // participles as adjectives; phrases
		}
		w.add(slot, f[2], normed)
	}
	if err := in.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	fmt.Fprintln(out, `<?xml version="1.0" encoding="UTF-8"?>`)
	fmt.Fprintf(out, "<d:dictionary xmlns=%q xmlns:d=%q>\n",
		xhtmlNS, dictNS)
	n := 0
	for _, w := range order {
		if rows[w.class] == nil ||
			(*only != "alle" && w.class != *only) {
			continue
		}
		writeEntry(out, w)
		if n++; *max > 0 && n == *max {
			break
		}
	}
	fmt.Fprintln(out, "</d:dictionary>")
	fmt.Fprintln(os.Stderr, n, "words")
}

// writeEntry writes one word: an index key per form, then the table.
func writeEntry(out *bufio.Writer, w *word) {
	e := html.EscapeString
	lemma := e(w.lemma)
	fmt.Fprintf(out, "<d:entry id=\"o%s\" d:title=\"%s\">\n",
		e(w.id), lemma)
	for _, k := range w.keys() {
		fmt.Fprintf(out, "<d:index d:value=\"%s\" d:title=\"%s\"/>\n",
			e(k), lemma)
	}
	kind := classNames[w.class]
	if w.gender != "" {
		kind += " · " + w.gender
	}
	fmt.Fprintf(out, "<h1>%s <span class=\"klasse\">%s</span></h1>\n",
		lemma, e(kind))
	fmt.Fprintln(out, "<table>")
	for _, r := range rows[w.class] {
		fs := w.forms[r[0]]
		if len(fs) == 0 {
			continue
		}
		var cells []string
		for _, f := range fs {
			t := e(f.text)
			if w.class == "verb" && r[0] == "inf" {
				t = "å " + t
			}
			if !f.normed {
				t = "<span class=\"eldre\">" + t + "</span>"
			}
			cells = append(cells, t)
		}
		fmt.Fprintf(out, "<tr><th>%s</th><td>%s</td></tr>\n",
			r[1], strings.Join(cells, " · "))
	}
	fmt.Fprintln(out, "</table>\n</d:entry>")
}
