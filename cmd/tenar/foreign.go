package main

// Lookup in languages the Norwegian dictionaries do not know: an article
// in English must not be read as Bokmål. The word goes to the English
// Wiktionary, which explains words of any language in English, and to
// /kjede for the origin. A language with a dictionary of its own in
// slaaupp gets that one first. Nothing Norwegian is asked. Wiktionary is
// asked by slaaupp, which keeps every answer and waits when it is told to.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const wiktionaryPage = "https://en.wiktionary.org/wiki/"

// foreignChains is what /kjede calls the language, for the origin. It is
// also the list of the foreign languages a word can be looked up in: a new
// one is a line here, one in KNOWN (safari/rift/background.js), and its
// marks in internal/epub/maal.go and safari/rift/language.js.
var foreignChains = map[string][]string{
	"en": {"engelsk", "English"},
	"sv": {"svensk", "Swedish"},
	"de": {"tysk", "German"},
	"fr": {"fransk", "French"},
	"nl": {"nederlandsk", "Dutch"},
}

// ownDictionary is the source in slaaupp that explains the language in the
// language itself: Svensk ordbok and SAOL.
var ownDictionary = map[string]string{"sv": "svenska"}

// olderDictionary explains it as it was: Dalin, 1850–53. It lies on
// slaaupp's own disk, so it answers when the other does not.
var olderDictionary = map[string]string{"sv": "dalin"}

// fullDictionary explains every word. SAOL is a spelling list, and has a
// meaning only where the word is rare.
const fullDictionary = "Svensk ordbok"

// wordClasses are the names slaaupp uses.
var wordClasses = map[string]string{
	"Noun": "namnord", "Verb": "gjerningord",
	"Adjective": "kjenneord", "Proper noun": "eigennamn",
	"Adverb": "biord", "Pronoun": "pronomen",
	"Preposition": "preposisjon", "Conjunction": "konjunksjon",
	"Interjection": "utropsord", "Determiner": "determinativ",
	"Numeral": "talord", "Article": "artikkel", "Phrase": "uttrykk",
}

// isForeign: bokslag gives the language itself when no Norwegian or
// Danish order of sources fits it.
func isForeign(kind string) bool { return kjeldeRekkje[kind] == nil }

type wiktionaryEntry struct {
	PartOfSpeech string `json:"partOfSpeech"`
	Definitions  []struct {
		Definition string `json:"definition"`
		Examples   []struct {
			Example string `json:"example"`
		} `json:"parsedExamples"`
	} `json:"definitions"`
	// Only for Dutch (dutch.go).
	Article string      `json:"article"`
	Gender  string      `json:"gender"`
	Key     []formRow   `json:"key"`
	Table   []formRow   `json:"table"`
	Chain   []Kjedeledd `json:"chain"`
}

// foreignForms are the ways to look for a word: as it is, without the
// genitive 's, and with a capital, for names.
func foreignForms(word string) []string {
	word = strings.ReplaceAll(word, "’", "'")
	bare := strings.TrimSuffix(word, "'s")
	low := strings.ToLower(bare)
	name := []rune(low)
	if len(name) > 0 {
		name[0] = unicode.ToUpper(name[0])
	}
	var forms []string
	for _, f := range []string{word, bare, low, string(name)} {
		if f != "" && !slices.Contains(forms, f) {
			forms = append(forms, f)
		}
	}
	return forms
}

const noAnswer = "Ordboki svarar ikkje."

func (b *Bibliotek) lookUpForeign(ctx context.Context, word,
	lang string) Ordside {
	key := lang + "|" + word
	old, there := b.minne.hent(key)
	if there && old.enough(ctx) {
		return old
	}
	page := Ordside{Ord: word, Utg: ordutgaave}
	var failed error
	forms := foreignForms(word)
	if isPrefetch(ctx) { // Wiktionary waits for a touch
		forms = nil
	}
	for _, form := range forms {
		found, lemma, err := b.foreignEntry(ctx, form, lang)
		if err != nil {
			failed = err
			if lemma != word {
				page.Form = lemma
			}
			break
		}
		if len(found.Uppslag) == 0 {
			continue
		}
		page.Kjelder = ordna([]Ordkjelda{found}, nil)
		if lemma != word {
			page.Form = lemma
		}
		var late atomic.Bool
		page.Kjede, page.Chains = chainsOf(found)
		if page.Chains == nil {
			page.Kjede = b.foreignChain(ctx, lemma, lang, &late)
		}
		page.Late, page.Missing = late.Load(), late.Load()
		break
	}
	b.askOwn(ctx, &page, lang)
	if failed != nil {
		if len(page.Kjelder) == 0 {
			if there {
				return old
			}
			return Ordside{Ord: word, Utg: ordutgaave, Feil: noAnswer}
		}
		page.Late, page.Missing = true, true
	}
	return b.remember(ctx, key, page)
}

// askOwn puts the language's own dictionary first on the page. It knows
// base forms only, so Wiktionary's lemma is asked for before the word.
func (b *Bibliotek) askOwn(ctx context.Context, page *Ordside,
	lang string) {
	source, older := ownDictionary[lang], olderDictionary[lang]
	if source == "" {
		return
	}
	sources := source
	if older != "" {
		sources += "," + older
	}
	forms := foreignForms(page.Ord)
	if page.Form != "" {
		forms = append([]string{page.Form}, forms...)
	}
	var late atomic.Bool
	for _, form := range forms {
		found, err := b.tydingar(ctx, form, sources, &late)
		if err != nil {
			late.Store(true)
			break
		}
		if len(found) == 0 {
			continue
		}
		for _, k := range found {
			slices.SortStableFunc(k.Uppslag, func(a, b Uppslag) int {
				return bookRank(a) - bookRank(b)
			})
		}
		page.Kjelder = ordna(append(found, page.Kjelder...),
			[]string{source, older, "wiktionary"})
		break
	}
	if late.Load() {
		page.Late, page.Missing = true, true
	}
}

func bookRank(u Uppslag) int {
	if u.Ordbok == fullDictionary {
		return 0
	}
	return 1
}

// foreignEntry looks one form up, and the word it is a form of. That word
// is given with an error too, when it is known.
func (b *Bibliotek) foreignEntry(ctx context.Context, form,
	lang string) (Ordkjelda, string, error) {
	if lang == dutch {
		return b.dutchEntry(ctx, form)
	}
	entries, err := b.wiktionary(ctx, form, lang)
	if err != nil {
		return Ordkjelda{}, "", err
	}
	found, lemma := foreignSource(entries, form)
	if lemma == "" {
		lemma = form
	} else {
		entries, err = b.wiktionary(ctx, lemma, lang)
		if err != nil {
			return Ordkjelda{}, lemma, err
		}
		of, _ := foreignSource(entries, lemma)
		found.Uppslag = append(of.Uppslag, found.Uppslag...)
	}
	found.Lenkja = wiktionaryPage + url.PathEscape(lemma)
	return found, lemma, nil
}

// foreignChain is the origin, from the step before the word itself.
func (b *Bibliotek) foreignChain(ctx context.Context, word,
	lang string, late *atomic.Bool) []Kjedeledd {
	names := foreignChains[lang]
	if names == nil {
		return nil
	}
	var chain []Kjedeledd
	for _, l := range b.kjede(ctx, word, names, late) {
		if l.Ord != "" {
			chain = append(chain, l)
		}
	}
	return chain
}

// wiktionary gives the entries in one language; none is no error.
func (b *Bibliotek) wiktionary(ctx context.Context, word,
	lang string) ([]wiktionaryEntry, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet,
		b.ordbok+"/wiktionary?word="+url.QueryEscape(word)+
			"&lang="+url.QueryEscape(lang), nil)
	if err != nil {
		return nil, err
	}
	passPrefetch(r)
	res, err := b.klient.Do(r)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNoContent:
		return nil, nil
	default:
		return nil, errors.New("wiktionary: " + res.Status)
	}
	var all map[string]json.RawMessage
	body := io.LimitReader(res.Body, 16<<20)
	if err := json.NewDecoder(body).Decode(&all); err != nil {
		return nil, fmt.Errorf("wiktionary: %w", err)
	}
	var entries []wiktionaryEntry
	if raw, ok := all[lang]; ok {
		err = json.Unmarshal(raw, &entries)
	}
	return entries, err
}

// foreignSource sets the entries as one source. A sense that only says
// "plural of house" is left out, and house is given as the lemma.
func foreignSource(entries []wiktionaryEntry,
	word string) (Ordkjelda, string) {
	out := Ordkjelda{Kjelde: "wiktionary", Tittel: "Wiktionary"}
	lemma := ""
	for _, e := range entries {
		var senses []string
		for _, d := range e.Definitions {
			text, of := readSense(d.Definition)
			switch {
			case of != "" && of != word:
				if lemma == "" {
					lemma = of
				}
			case text != "":
				senses = append(senses, text)
			}
		}
		if len(senses) == 0 {
			continue
		}
		class := wordClasses[e.PartOfSpeech]
		if class == "" {
			class = strings.ToLower(e.PartOfSpeech)
		}
		n := len(out.Uppslag)
		out.Uppslag = slices.Grow(out.Uppslag, 1)[:n+1]
		u := &out.Uppslag[n]
		u.Lemma, u.Klassa, u.Tydingar = word, class, senses
	}
	return out, lemma
}

// formOf marks the word a sense is a form of.
const formOf = "form-of-definition-link"

// readSense gives a sense as plain text, and the word it is a form of.
func readSense(s string) (text, of string) {
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return "", ""
	}
	var all, link strings.Builder
	var walk func(n *html.Node, inLink bool)
	walk = func(n *html.Node, inLink bool) {
		if n.DataAtom == atom.Style || n.DataAtom == atom.Script {
			return
		}
		if n.Type == html.TextNode {
			all.WriteString(n.Data)
			if inLink {
				link.WriteString(n.Data)
			}
		}
		for _, a := range n.Attr {
			if a.Key == "class" && strings.Contains(a.Val, formOf) {
				inLink = true
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, inLink)
		}
	}
	walk(doc, false)
	return strings.Join(strings.Fields(all.String()), " "),
		strings.TrimSpace(link.String())
}

// foreignSoga is the origin for the tile on the desk. The Norwegian
// inflections and quotations have nothing to say here.
func foreignSoga(page Ordside) Soga {
	s := Soga{Ord: page.Ord, Boygning: foreignTables(page)}
	add := func(class, word string, chain []Kjedeledd) {
		up := SogaUpphav{Klassa: class, Ord: word}
		for _, l := range chain {
			up.Stamme = append(up.Stamme, SogaLedd{Maal: l.Maal,
				Ord: l.Ord, Glose: l.Tyding, Tid: maaltid[l.Maal]})
		}
		s.Upphav = append(s.Upphav, up)
	}
	if page.Chains == nil {
		if len(page.Kjede) > 0 {
			add("", page.grunnform(), page.Kjede)
		}
		return s
	}
	for _, p := range page.alleKlassor() {
		if chain := page.Chains[p.Klassa]; len(chain) > 0 {
			add(p.Klassa, p.Lemma, chain)
		}
	}
	return s
}
