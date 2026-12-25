// Package spraakbanken reads three Swedish resources from Språkbanken
// Text (CC BY 4.0), all in LMF XML: the dictionaries of Dalin (1850–53)
// and Söderwall (Old Swedish, 1884–1918), and SALDO's morphology, which
// knows the base form of every inflected form.
package spraakbanken

import (
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"slices"
	"strings"
	"unicode"

	"aasen/internal/ordindex"
)

// The languages of the index: each dictionary, and the inflected forms.
const (
	Dalin      = "dalin"
	Soederwall = "soederwall"
	Forms      = "form"
)

// Article is one entry. An entry from SALDO has only Word and Pos.
type Article struct {
	Word   string  `json:"word"`
	Pos    string  `json:"pos,omitempty"`  // in Swedish: «substantiv»
	Gram   string  `json:"gram,omitempty"` // as printed: «n. 5.»
	Usage  string  `json:"usage,omitempty"`
	Etym   string  `json:"etym,omitempty"`
	Senses []Sense `json:"senses,omitempty"`
}

type Sense struct {
	Text     string   `json:"text,omitempty"`
	Examples []string `json:"examples,omitempty"`
}

// ProperNoun is the class of names in SALDO.
const ProperNoun = "egennamn"

var classes = map[string]string{
	"nn": "substantiv", "vb": "verb", "av": "adjektiv", "ab": "adverb",
	"pp": "preposition", "pn": "pronomen", "kn": "konjunktion",
	"sn": "subjunktion", "in": "interjektion", "nl": "räkneord",
	"al": "artikel", "ie": "infinitivmärke", "pm": ProperNoun,
}

// Write reads the three files, and writes the articles and the index.
func Write(saldo, dalin, soederwall io.Reader,
	articles, index io.Writer) (count map[string]int, err error) {
	w := ordindex.New(articles)
	count = map[string]int{}
	modern := words{heads: map[string]map[string][]string{},
		verbs: map[string]string{}}
	put := func(lang string, a Article, forms []string) error {
		for _, f := range forms {
			w.Add(lang, f)
		}
		count[lang]++
		return w.Article(a)
	}
	err = entries(saldo, func(e *node) error {
		a, forms := readSaldo(e)
		if len(forms) == 0 {
			return nil
		}
		modern.add(a, forms)
		return put(Forms, a, forms)
	})
	if err != nil {
		return nil, fmt.Errorf("saldom: %w", err)
	}
	err = entries(dalin, func(e *node) error {
		a := readDalin(e)
		if a.Word == "" {
			return nil
		}
		forms, inflected := headForms(a.Word), dalinForms(e)
		base := Article{Word: a.Word, Pos: a.Pos}
		if m, head := modern.spelling(a); m != "" {
			forms = append(forms, m, head)
			base.Word = head
			inflected = append(inflected, a.Word)
			for pos, all := range modern.heads[head] {
				if pos != a.Pos && modern.has(head, a.Pos) {
					continue
				}
				for _, f := range all {
					inflected = append(inflected, respell(f, m,
						strings.ToLower(a.Word)))
				}
			}
		}
		if err := put(Dalin, a, forms); err != nil ||
			len(inflected) == 0 || strings.Contains(a.Word, " ") {
			return err
		}
		return put(Forms, base, inflected)
	})
	if err != nil {
		return nil, fmt.Errorf("dalin: %w", err)
	}
	err = entries(soederwall, func(e *node) error {
		a, forms := readSoederwall(e)
		if a.Word == "" {
			return nil
		}
		return put(Soederwall, a, forms)
	})
	if err != nil {
		return nil, fmt.Errorf("soederwall: %w", err)
	}
	return count, w.Finish(index)
}

// ---- the XML ----

type feat struct{ att, val string }

type node struct {
	name, id, targets string
	feats             []feat
	kids              []*node
}

// entries gives every LexicalEntry as a tree.
func entries(r io.Reader, each func(*node) error) error {
	d := xml.NewDecoder(r)
	var stack []*node
	for {
		t, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := t.(type) {
		case xml.StartElement:
			name := t.Name.Local
			if len(stack) == 0 && name != "LexicalEntry" {
				continue
			}
			var att, val, id, targets string
			for _, a := range t.Attr {
				switch a.Name.Local {
				case "att":
					att = a.Value
				case "val":
					val = a.Value
				case "id":
					id = a.Value
				case "targets":
					targets = a.Value
				}
			}
			n := &node{name: name, id: id, targets: targets}
			if len(stack) > 0 {
				up := stack[len(stack)-1]
				if name == "feat" {
					up.feats = append(up.feats, feat{att, val})
				} else {
					up.kids = append(up.kids, n)
				}
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 {
				continue
			}
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				if err := each(n); err != nil {
					return err
				}
			}
		}
	}
}

// all gives the values of one feature, tidied, without the empty ones.
func (n *node) all(att string) []string {
	var out []string
	if n == nil {
		return nil
	}
	for _, f := range n.feats {
		if f.att == att {
			if v := tidy(f.val); v != "" {
				out = append(out, v)
			}
		}
	}
	return out
}

func (n *node) first(att string) string {
	if v := n.all(att); len(v) > 0 {
		return v[0]
	}
	return ""
}

func (n *node) children(name string) []*node {
	var out []*node
	for _, k := range n.kids {
		if k.name == name {
			out = append(out, k)
		}
	}
	return out
}

// head is the FormRepresentation inside the Lemma.
func (n *node) head() *node {
	for _, l := range n.children("Lemma") {
		for _, f := range l.children("FormRepresentation") {
			return f
		}
	}
	return nil
}

var tidier = strings.NewReplacer("!UDDA_TECKEN?", "[?]",
	" . . . .", " …", " . . .", " …", ". . .", "…", " ,", ",", " .", ".", " ;", ";")

// tidy decodes what the files encode twice (&amp;quot;), and mends spaces.
func tidy(s string) string {
	s = strings.Join(strings.Fields(html.UnescapeString(s)), " ")
	return strings.TrimSpace(tidier.Replace(s))
}

// class reads the word class from the lemgram: «dalinm--hus..nn.1».
func class(lemgram string) string {
	_, tail, _ := strings.Cut(lemgram, "..")
	code, _, _ := strings.Cut(tail, ".")
	return classes[code]
}

// word tidies a headword: Dalin has «absentera_sig», Söderwall «abskons?».
func word(s string) string {
	return strings.TrimRight(tidy(strings.ReplaceAll(s, "_", " ")), " ?*")
}

// headForms are the ways to find a headword of several words: «absentera
// sig» is under «absentera» too, and «aker tegher» under «akertegher».
func headForms(w string) []string {
	if first, ok := strings.CutSuffix(w, " sig"); ok {
		return []string{w, first}
	}
	if strings.Contains(w, " ") {
		return []string{w, strings.ReplaceAll(w, " ", "")}
	}
	return []string{w}
}

// ---- SALDO ----

// readSaldo gives the base form, and every form that can stand alone.
// Expressions of several words are left out: «flytta på sig».
func readSaldo(e *node) (Article, []string) {
	h := e.head()
	a := Article{Word: h.first("writtenForm"),
		Pos: class(h.first("lemgram"))}
	if a.Word == "" || a.Pos == "" || strings.Contains(a.Word, " ") {
		return Article{}, nil
	}
	forms := []string{a.Word}
	for _, w := range e.children("WordForm") {
		switch msd := w.first("msd"); {
		// The first part of a compound: «flytt-».
		case msd == "c", msd == "ci", msd == "cm", msd == "sms":
			continue
		// One word of several: «inf aktiv 1:2-2».
		case strings.Contains(msd, ":"):
			continue
		}
		f := w.first("writtenForm")
		if f != "" && !strings.Contains(f, " ") {
			forms = append(forms, f)
		}
	}
	return a, forms
}

// words knows the base forms of today, with their forms in each class.
type words struct {
	heads map[string]map[string][]string
	verbs map[string]string // from a verb form to its base form
}

func (w words) add(a Article, forms []string) {
	k := strings.ToLower(a.Word)
	if w.heads[k] == nil {
		w.heads[k] = map[string][]string{}
	}
	w.heads[k][a.Pos] = append(w.heads[k][a.Pos], forms...)
	if a.Pos != "verb" {
		return
	}
	for _, f := range forms {
		if f = strings.ToLower(f); w.verbs[f] == "" {
			w.verbs[f] = k
		}
	}
}

func (w words) has(s, pos string) bool {
	_, there := w.heads[s][pos]
	return there
}

var always = strings.NewReplacer("qv", "kv", "hv", "v", "fv", "v")

// spelling gives the spelling of today when it differs from Dalin's:
// «hvit» is «vit», «menniska» is «människa». A guess counts only when
// SALDO has it with the same word class, and lacks Dalin's own spelling.
// Only «hv», «qv» and «fv» are sure enough to do without the class.
//
// The head is where SALDO has the word: «hafva» is «hava», under «ha».
func (w words) spelling(a Article) (modern, head string) {
	old := strings.ToLower(a.Word)
	if a.Pos == "" || w.has(old, a.Pos) {
		return "", ""
	}
	guesses := []string{always.Replace(old)}
	if rest, ok := strings.CutPrefix(old, "afv"); ok {
		guesses[0] = "avv" + always.Replace(rest) // af + visa
	}
	add := func(change func(string) []string) {
		for _, g := range slices.Clone(guesses) {
			for _, n := range change(g) {
				if !slices.Contains(guesses, n) {
					guesses = append(guesses, n)
				}
			}
		}
	}
	add(func(s string) []string { // «haf», «bref»
		r := []rune(s)
		return []string{string(r[:1]) +
			strings.ReplaceAll(string(r[1:]), "f", "v")}
	})
	add(func(s string) []string { // «godt», «sändt»
		return []string{strings.ReplaceAll(s, "dt", "tt"),
			strings.ReplaceAll(s, "dt", "t")}
	})
	add(func(s string) []string { // «jern», «verld»
		var out []string
		for i := range s {
			if s[i] == 'e' {
				out = append(out, s[:i]+"ä"+s[i+1:])
			}
		}
		return out
	})
	for _, g := range guesses {
		if g != old && w.has(g, a.Pos) {
			return g, g
		}
	}
	if g := guesses[0]; g != old && w.heads[g] != nil {
		return g, g
	}
	if a.Pos == "verb" {
		for _, g := range guesses {
			if h := w.verbs[g]; g != old && h != "" {
				return g, h
			}
		}
	}
	return "", ""
}

// respell puts the old spelling back into a form of today: «kvinnor» is
// «qvinnor» when «kvinna» is «qvinna».
func respell(form, modern, old string) string {
	change := func(s string) string {
		s = strings.ToLower(s)
		if strings.Contains(old, "qv") {
			s = strings.ReplaceAll(s, "kv", "qv")
		}
		if strings.HasPrefix(old, "hv") && strings.HasPrefix(s, "v") {
			s = "h" + s
		}
		if strings.Count(old, "f") > strings.Count(modern, "f") {
			s = oldV(s)
		}
		return s
	}
	// What is left is a vowel: «värld», «verld».
	m, o := []rune(change(modern)), []rune(old)
	for len(m) > 0 && len(o) > 0 && m[len(m)-1] == o[len(o)-1] {
		m, o = m[:len(m)-1], o[:len(o)-1]
	}
	form = change(form)
	if rest, ok := strings.CutPrefix(form, string(m)); ok {
		return string(o) + rest
	}
	return form
}

// oldV writes a «v» after a vowel as before 1906: «hafvet», but «haf» and
// «lefde».
func oldV(s string) string {
	const vowels = "aeiouyåäö"
	r := []rune(s)
	var out strings.Builder
	for i, c := range r {
		switch {
		case c != 'v' || i == 0 || !strings.ContainsRune(vowels, r[i-1]):
			out.WriteRune(c)
		case i+1 < len(r) && strings.ContainsRune(vowels, r[i+1]):
			out.WriteString("fv")
		default:
			out.WriteByte('f')
		}
	}
	return out.String()
}

// ---- Dalin ----

// dalinForms are the inflected forms Dalin prints, mostly of irregular
// words: «Äro», «Voro ; pl.». They come in today's spelling too. SALDO
// lacks the old plurals of verbs.
func dalinForms(e *node) []string {
	var out []string
	var walk func(*node)
	walk = func(n *node) {
		for _, f := range n.feats {
			if f.att != "inflected" {
				continue
			}
			v := printedForm(f.val)
			if v == "" {
				continue
			}
			out = append(out, v)
			if m := always.Replace(v); m != v {
				out = append(out, m)
			}
		}
		for _, k := range n.kids {
			walk(k)
		}
	}
	walk(e)
	return out
}

// printedForm reads the form before its remarks. In lower case with a word
// after it, it is running text: «har i folkspråket Vurtit».
func printedForm(s string) string {
	f := strings.Fields(html.UnescapeString(s))
	if len(f) == 0 {
		return ""
	}
	v := strings.TrimRight(f[0], ".,:;)")
	r := []rune(v)
	if len(r) < 2 || slices.ContainsFunc(r, func(r rune) bool {
		return !unicode.IsLetter(r)
	}) {
		return ""
	}
	if unicode.IsLower(r[0]) && len(f) > 1 &&
		unicode.IsLetter([]rune(f[1])[0]) {
		return ""
	}
	return strings.ToLower(v)
}

func readDalin(e *node) Article {
	h := e.head()
	a := Article{Word: word(h.first("writtenForm")),
		Pos:   class(h.first("lemgram")),
		Gram:  h.first("gram"),
		Etym:  strings.Join(h.all("etym"), " "),
		Usage: strings.Join(h.all("usg"), " ")}

	// A sense can hold only a label for the ones it points at.
	senses := e.children("Sense")
	label := map[string]string{}
	for _, s := range senses {
		for _, r := range s.children("SenseRelation") {
			if u := s.first("usg"); u != "" {
				label[r.targets] = u
			}
		}
	}
	for _, s := range senses {
		var n Sense
		parts := []string{}
		add := func(p ...string) {
			for _, t := range p {
				if !slices.Contains(parts, t) {
					parts = append(parts, t)
				}
			}
		}
		if len(s.children("SenseRelation")) == 0 {
			if l := label[s.id]; l != "" {
				add(l)
			}
			add(s.all("usg")...)
		}
		add(s.all("text")...)
		for _, d := range s.children("Definition") {
			for i, t := range d.all("text") {
				if i == 0 {
					add(t)
				} else { // the rest are uses of the word
					n.Examples = append(n.Examples, t)
				}
			}
		}
		if see := s.all("se"); len(see) > 0 {
			add("se " + strings.Join(see, ", "))
		}
		if syn := s.all("syn"); len(syn) > 0 {
			add("syn. " + strings.Join(syn, ", "))
		}
		for _, x := range s.children("SenseExample") {
			n.Examples = append(n.Examples, x.all("text")...)
		}
		n.Text = strings.Join(parts, " ")
		if n.Text != "" || len(n.Examples) > 0 {
			a.Senses = append(a.Senses, n)
		}
	}
	if len(a.Senses) == 0 {
		var see []string
		for _, r := range e.children("RelatedForm") {
			see = append(see, r.all("se")...)
		}
		switch {
		case a.Usage != "": // the whole article stands there
			a.Senses = []Sense{{Text: a.Usage}}
			a.Usage = ""
		case len(see) > 0:
			a.Senses = []Sense{{Text: "se " + strings.Join(see, ", ")}}
		}
	}
	return a
}

// ---- Söderwall ----

func readSoederwall(e *node) (Article, []string) {
	h := e.head()
	a := Article{Word: word(h.first("writtenForm")),
		Pos: class(h.first("lemgram")), Gram: h.first("gram")}
	for _, p := range h.all("partOfSpeech") {
		if a.Pos == "" {
			a.Pos = classes[p]
		}
	}
	if a.Gram == "" {
		a.Gram = h.first("information")
	}
	forms := headForms(a.Word)
	for _, w := range e.children("WordForm") {
		for _, f := range w.feats {
			if f.att == "gram" {
				continue
			}
			if v := variant(f.val); v != "" {
				forms = append(forms, v)
			}
		}
	}
	for _, s := range e.children("Sense") {
		for _, d := range s.children("Definition") {
			for _, f := range d.feats {
				if n := oldSense(f.val); n.Text != "" ||
					len(n.Examples) > 0 {
					a.Senses = append(a.Senses, n)
				}
			}
		}
	}
	return a, forms
}

// variant reads a spelling before its source: «hwss RK 1: 151». Endings
// («-or LB 3: 62») and phrases («husa gärdh ,») are not spellings.
func variant(s string) string {
	f := strings.Fields(html.UnescapeString(s))
	if len(f) == 0 {
		return ""
	}
	v := strings.TrimRight(f[0], ".,:;)")
	for _, r := range v {
		if !unicode.IsLetter(r) || unicode.IsUpper(r) {
			return ""
		}
	}
	if len(f) > 1 && v == f[0] {
		if r := []rune(f[1]); unicode.IsLower(r[0]) {
			return ""
		}
	}
	return v
}

// oldSense parts the meaning from the quotations. The meaning ends at the
// first double space; a quotation stands in quotes with its source after.
func oldSense(s string) Sense {
	parts := strings.Split(html.UnescapeString(s), `"`)
	upTo := func(s, end string) string {
		s, _, _ = strings.Cut(strings.TrimSpace(s), end)
		return s
	}
	out := Sense{Text: strings.TrimLeft(
		tidy(upTo(parts[0], "  ")), " ,")}
	if len([]rune(out.Text)) < 3 { // «L.»: from the laws
		out.Text = ""
	}
	for i := 1; i+1 < len(parts); i += 2 {
		q := tidy(parts[i])
		if q == "" {
			continue
		}
		// «MB 1: 290 . flytos hans ben»: the next quotation has no marks.
		src := tidy(upTo(upTo(parts[i+1], "  "), " ."))
		if src = strings.TrimRight(src, "."); src != "" {
			q += " (" + src + ")"
		}
		out.Examples = append(out.Examples, q)
	}
	return out
}
