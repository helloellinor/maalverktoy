package main

// Help with reading Old Norse aloud: the word tile, the key of sounds,
// the beats and stave rhyme of a stanza, and the practice cards. The
// rules are in internal/norront; the page side is statisk/pronounce.js
// and .css, and malar/pronounce.html.
//
// The rest of the reader reaches this file through a few hooks: the
// routes in Bibliotek.ruter, soundQuestion in Bibliotek.spursmaal, the
// kinds and names of the cards in kortAv and sjekkHending, and
// soundPages in what a book takes along offline.
//
// The page is given each card as the event that adds it, and sends it
// to the log itself (fraakopla.js), so it works without a network too.

import (
	"encoding/json"
	"html"
	"math/rand"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"aasen/internal/drill"
	"aasen/internal/norront"
)

// soundCards are the kinds of card that are made here.
var soundCards = map[string]bool{drill.Sound: true, drill.Rhyme: true,
	drill.Aloud: true}

// soundCardId is what the card is called (SPEC.md).
func soundCardId(e drill.Event) string {
	id := e.Kind + ":" + e.Book + ":"
	switch e.Kind {
	case drill.Sound:
		return id + e.Text + ":" + strconv.Itoa(e.N)
	case drill.Rhyme:
		id += e.Block + ":"
	}
	return id + strings.ToLower(e.Form)
}

// addCard is the event that adds a card. The page puts in the device and
// the time, and for a word also where it stands.
func addCard(e drill.Event) *drill.Event {
	e.Type = drill.CardAdd
	e.Card = soundCardId(e)
	return &e
}

// asJSON is the event as an attribute on the button that adds the card.
func asJSON(e *drill.Event) string {
	data, _ := json.Marshal(e) // strings and numbers only
	return string(data)
}

// soundbit is one letter group in the tile.
type soundbit struct {
	norront.Sound
	norront.Entry
	Nr   int    // its place in the word
	Card string // the event that adds a card, if it is worth one
	Open bool   // its rule is shown when the tile opens
}

type soundSyllable struct {
	Stress string // "main", "side" or ""
	Bits   []soundbit
}

type soundWord struct {
	Word      string
	IPA       string
	Syllables []soundSyllable
	Open      soundbit
	Card      string // the event that adds the card to say it aloud
}

// norwegianTraps are the letters a Norwegian most easily reads wrong. The
// tile opens on the first of them.
var norwegianTraps = map[string]bool{"-g-": true, "gt": true,
	"ng": true, "-f-": true, "þ": true, "ð": true, "hv": true, "v": true,
	"ǫ": true, "ó": true, "ú": true, "u": true, "au": true, "x": true,
	"z": true}

// readAloud reads a word in the book.
func readAloud(book, word string) (sw soundWord, ok bool) {
	w, ok := norront.Read(word)
	if !ok {
		return sw, false
	}
	sw.Word, sw.IPA = w.Spelling, w.IPA()
	sw.Card = asJSON(addCard(drill.Event{Kind: drill.Aloud,
		Book: book, Form: sw.Word, Text: sw.Word, Answer: said}))
	open, trap, at := -1, false, 0
	for _, s := range w.Syllables {
		out := soundSyllable{Stress: map[norront.Stress]string{
			norront.Primary: "main", norront.Secondary: "side"}[s.Stress]}
		for _, x := range s.Sounds {
			b := soundbit{Sound: x, Entry: x.Entry(), Nr: countBits(sw) +
				len(out.Bits)}
			if norront.Choices(x) != nil {
				b.Card = asJSON(addCard(drill.Event{Kind: drill.Sound,
					Book: book, Form: x.Letters, Text: sw.Word,
					Answer: x.IPA, N: at}))
			}
			at += letters(x)
			if isTrap := norwegianTraps[x.Key]; b.Card != "" &&
				(open < 0 || isTrap && !trap) {
				open, trap, sw.Open = b.Nr, isTrap, b
			}
			out.Bits = append(out.Bits, b)
		}
		sw.Syllables = append(sw.Syllables, out)
	}
	if open < 0 {
		open, sw.Open = 0, sw.Syllables[0].Bits[0]
	}
	for i := range sw.Syllables {
		for j := range sw.Syllables[i].Bits {
			b := &sw.Syllables[i].Bits[j]
			b.Open = b.Nr == open
		}
	}
	return sw, true
}

func countBits(sw soundWord) (n int) {
	for _, s := range sw.Syllables {
		n += len(s.Bits)
	}
	return n
}

func (b *Bibliotek) soundRoutes(mux *http.ServeMux,
	show func(http.ResponseWriter, string, any)) {
	mux.HandleFunc("GET /sound/word", func(w http.ResponseWriter,
		r *http.Request) {
		sw, ok := readAloud(r.FormValue("bok"), r.FormValue("ord"))
		if !ok {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		show(w, "soundword.html", sw)
	})
	mux.HandleFunc("GET /sound/key", func(w http.ResponseWriter,
		r *http.Request) {
		show(w, "soundkey.html", norront.Key())
	})
	mux.HandleFunc("GET /sound/stanza", func(w http.ResponseWriter,
		r *http.Request) {
		s, ok := b.stanza(r)
		if !ok {
			http.NotFound(w, r)
			return
		}
		svarJSON(w, s)
	})
}

// soundPages are the pages a book takes along offline: the key, and
// every stanza. The words come along once they have been looked at, as
// lookups do.
func (b *Bibliotek) soundPages(book string) (out []string) {
	bk := b.bok[book]
	if bk == nil {
		return nil
	}
	for chapter := range bk.Kapittel {
		p, _ := b.poem(book, chapter)
		for i, lines := range p.stanzas {
			if len(lines) > 0 {
				out = append(out, veg("/sound/stanza?bok=%s&del=%d&i=%d",
					url.QueryEscape(book), chapter, i))
			}
		}
	}
	if out != nil {
		out = append(out, veg("/sound/key?bok=%s",
			url.QueryEscape(book)))
	}
	return out
}

// ---- Stanzas --------------------------------------------------------

var (
	tags      = regexp.MustCompile(`<[^>]*>`)
	verseLine = regexp.MustCompile(`(?s)<p[^>]*>(.*?)</p>`)
)

// poem is the Old Norse of one chapter and the beats in it.
type poem struct {
	stanzas [][]string
	beats   [][][]norront.Beat
}

// poems keeps the chapters already scanned; the books never change while
// the server runs.
var poems sync.Map

func (b *Bibliotek) poem(book string, chapter int) (poem, bool) {
	bk := b.bok[book]
	if bk == nil || chapter < 0 || chapter >= len(bk.Kapittel) {
		return poem{}, false
	}
	key := book + "/" + strconv.Itoa(chapter)
	if p, ok := poems.Load(key); ok {
		return p.(poem), true
	}
	var p poem
	for _, bit := range bk.Kapittel[chapter].Bitar {
		if bit.Par == nil {
			continue
		}
		var lines []string
		for _, side := range bit.Par.Side {
			if side.Maal != "non" {
				continue
			}
			for _, l := range verseLine.FindAllStringSubmatch(
				string(side.Liner()), -1) {
				lines = append(lines, html.UnescapeString(
					tags.ReplaceAllString(l[1], "")))
			}
		}
		p.stanzas = append(p.stanzas, lines)
	}
	p.beats = norront.Scan(p.stanzas)
	poems.Store(key, p)
	return p, true
}

// stanzaMarks is what the page draws on a stanza, and the cards of its
// rhymes that are not made yet.
type stanzaMarks struct {
	Beats [][]norront.Beat `json:"beats"`
	Cards []*drill.Event   `json:"cards"`
	Made  int              `json:"made"`
}

// stanza finds the stanza a request asks for: bok, del and i, the place
// of the stanza on the page.
func (b *Bibliotek) stanza(r *http.Request) (out stanzaMarks, ok bool) {
	book := r.FormValue("bok")
	chapter, err := strconv.Atoi(r.FormValue("del"))
	i, err2 := strconv.Atoi(r.FormValue("i"))
	if err != nil || err2 != nil {
		return out, false
	}
	p, ok := b.poem(book, chapter)
	if !ok || i < 0 || i >= len(p.stanzas) || len(p.stanzas[i]) == 0 {
		return out, false
	}
	out.Beats, out.Cards = p.beats[i], []*drill.Event{}
	block := b.stanzaId(book, chapter, i)
	b.kort.Look(func(s *drill.State) {
		sett := map[string]bool{}
		for _, x := range rhymePairs(p.stanzas[i], p.beats[i]) {
			e := addCard(drill.Event{Kind: drill.Rhyme, Book: book,
				Part: delId(chapter), Block: block, Form: x.word,
				Text: x.text, Answer: strings.ToLower(x.rhyme)})
			if _, made := s.Info[e.Card]; made {
				out.Made++
			} else if !sett[e.Card] {
				out.Cards = append(out.Cards, e)
			}
			sett[e.Card] = true
		}
	})
	return out, true
}

// stanzaId is the lasting id of stanza i in the chapter.
func (b *Bibliotek) stanzaId(book string, chapter, i int) string {
	for _, bit := range b.bok[book].Kapittel[chapter].Bitar {
		if bit.Par == nil {
			continue
		}
		if i == 0 {
			return bit.Par.Id()
		}
		i--
	}
	return ""
}

// ---- Cards ----------------------------------------------------------

// said is the right answer on a card read aloud; the other is «no».
const said = "yes"

// letters is how far a sound reaches in the text. Every letter Old Norse
// is written with is one UTF-16 unit, so runes will do.
func letters(s norront.Sound) int { return utf8.RuneCountInString(s.Letters) }

// soundAt finds the sound that begins at this letter, and its number.
func soundAt(w norront.Word, at int) (norront.Sound, int, bool) {
	nr := 0
	for _, s := range w.Syllables {
		for _, x := range s.Sounds {
			if at == 0 {
				return x, nr, true
			}
			at -= letters(x)
			nr++
		}
	}
	return norront.Sound{}, 0, false
}

type rhymePair struct{ word, rhyme, text string }

// rhymePairs takes the first and the last stave of each rhyme: the last
// is the one the others lean on.
func rhymePairs(lines []string, beats [][]norront.Beat) (out []rhymePair) {
	type stave struct {
		word  string
		line  int
		sound string
	}
	var staves []stave
	for i, l := range lines {
		for _, b := range beats[i] {
			if b.StaveEnd > b.StaveStart {
				word := wordAt(l, b.StaveStart)
				staves = append(staves, stave{word, i,
					norront.StaveOf(word)})
			}
		}
	}
	for i := 0; i < len(staves); {
		j := i
		for j+1 < len(staves) && staves[j+1].sound == staves[i].sound &&
			staves[j+1].line-staves[i].line <= 1 {
			j++
		}
		a, z := staves[i], staves[j]
		text := strings.Join(lines[a.line:z.line+1], " / ")
		if j > i && !strings.EqualFold(a.word, z.word) &&
			len(otherWords(text, a.sound)) > 0 {
			out = append(out, rhymePair{a.word, z.word, text})
		}
		i = j + 1
	}
	return out
}

// wordAt gives the word that starts at the rune from.
func wordAt(line string, from int) string {
	rest := string([]rune(line)[from:])
	return reOrd.FindString(rest)
}

// SoundCard is what a card about sounds adds to Spursmaal: the word or
// letters to look at, and either answers to choose from or the word to
// read aloud.
type SoundCard struct {
	Merkt   string
	Answers []Answer
	Aloud   *soundWord
}

// Answer is one answer on a sound card.
type Answer struct {
	Val
	IPA string
	Key string // what the log calls the answer
}

// soundQuestion builds the question for a card about sounds. ok is false
// for the reader's other cards.
func (b *Bibliotek) soundQuestion(c Kort, sp Spursmaal,
	r *rand.Rand) (Spursmaal, bool) {
	switch c.Slag {
	case drill.Sound:
		w, ok := norront.Read(c.Tekst)
		s, nr, found := soundAt(w, c.Nr)
		if !ok || !found {
			return sp, false
		}
		sp.Spurnad = "Kva lyd har " + s.Letters + "?"
		sp.Fyre, sp.Merkt, sp.Etter = around(w, nr)
		for _, ch := range norront.Choices(s) {
			key := ch.IPA
			if ch.Right {
				key = c.Svar // even if the rule has changed since
			}
			sp.Answers = append(sp.Answers, Answer{
				Val{Tekst: ch.Label, Rett: ch.Right}, ch.IPA, key})
		}
	case drill.Rhyme:
		sp.Spurnad = "Kva ord har stavrim med «" +
			strings.ToLower(c.Ord) + "»?"
		sp.Fyre, sp.Etter, _ = hol(c.Tekst, c.Ord)
		sp.Merkt = c.Ord
		add := func(word string, right bool) {
			word = strings.ToLower(word)
			sp.Answers = append(sp.Answers, Answer{Key: word,
				Val: Val{Tekst: word, Rett: right}})
		}
		add(c.Svar, true)
		stave := norront.StaveOf(c.Ord)
		for _, word := range otherWords(c.Tekst, stave) {
			if len(sp.Answers) < 4 {
				add(word, false)
			}
		}
	case drill.Aloud:
		sw, ok := readAloud(c.Bok, c.Ord)
		if !ok {
			return sp, false
		}
		sp.Spurnad = "Sei det høgt"
		sp.Merkt, sp.Aloud = c.Ord, &sw
		return sp, true
	default:
		return sp, false
	}
	stokk(r, sp.Answers)
	return sp, true
}

// otherWords gives the words of a text that do not rhyme on the stave.
func otherWords(text, stave string) (out []string) {
	all := map[string]bool{}
	ordI(text, all)
	for word := range all {
		if s := norront.StaveOf(word); s != "" && s != stave {
			out = append(out, word)
		}
	}
	slices.Sort(out)
	return out
}

// around gives the letters before, in and after one sound of a word.
func around(w norront.Word, nr int) (before, it, after string) {
	n := 0
	for _, s := range w.Syllables {
		for _, x := range s.Sounds {
			switch {
			case n < nr:
				before += x.Letters
			case n == nr:
				it = x.Letters
			default:
				after += x.Letters
			}
			n++
		}
	}
	return before, it, after
}
