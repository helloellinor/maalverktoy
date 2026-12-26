package main

// Kvar forklaring er knytt til eit anker i teksti hjaa Henrik Ibsens
// skrifter. Teksti fraa DraCor er den same, so eit anker vert funne att
// ved aa telja bokstavar. Merket skal standa etter ordi som vert
// forklara, og ikkje fyre deim som ankeret.

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/net/html"

	"aasen/internal/tei"
)

type anchor struct {
	id string
	at int // so mange bokstavar stend fyre
}

// source er teksti hjaa Henrik Ibsens skrifter.
type source struct {
	letters []rune
	ends    []bool // etter denne bokstaven sluttar ordet
	anchors []anchor
	front   int // ankeri fyre sjølve stykket, som i rollelista
}

func readSource(r io.Reader) (*source, error) {
	d := xml.NewDecoder(r)
	s, body := &source{}, false
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return s, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "body":
				body = true
			case "note":
				if err := d.Skip(); err != nil {
					return nil, err
				}
			case "anchor":
				s.anchor(t, body)
			case "p", "l", "speaker", "head", "hisStage":
				s.end()
			}
		case xml.EndElement:
			if t.Name.Local == "body" {
				body = false
			}
		case xml.CharData:
			if body {
				s.text(string(t))
			}
		}
	}
}

func (s *source) anchor(t xml.StartElement, body bool) {
	id := ""
	for _, a := range t.Attr {
		if a.Name.Local == "type" && a.Value != "lemma" {
			return
		}
		if a.Name.Local == "id" {
			id = a.Value
		}
	}
	if body {
		s.anchors = append(s.anchors, anchor{id, len(s.letters)})
	} else {
		s.front++
	}
}

func (s *source) end() {
	if n := len(s.ends); n > 0 {
		s.ends[n-1] = true
	}
}

func (s *source) text(t string) {
	for _, r := range t {
		if !tei.IsLetter(r) {
			s.end()
			continue
		}
		s.letters = append(s.letters, r)
		s.ends = append(s.ends, false)
	}
}

// lemmaReach er kor langt etter ankeret siste ordet i lemmaet kann standa.
const lemmaReach = 600

// endOf er staden etter ordi lemma nemner, fraa bokstaven at. «hænge …
// paa juletræet» sluttar etter «juletræet». found er false naar ordi
// ikkje stend der; daa er det etter det fyrste ordet.
func (s *source) endOf(at int, lemma string) (end int, found bool) {
	end = at
	near := s.letters[at:min(len(s.letters), at+lemmaReach)]
	low := []rune(strings.ToLower(string(near)))
	from := 0
	for _, part := range strings.Split(lemma, "…") {
		want := tei.Letters(strings.ToLower(part))
		if len(want) == 0 {
			continue
		}
		i := indexRunes(low[min(from, len(low)):], want)
		if i < 0 || from == 0 && i > 0 {
			return s.wordEnd(at), false
		}
		from += i + len(want)
		found = true
	}
	if !found {
		return s.wordEnd(at), false
	}
	return at + from, true
}

func (s *source) wordEnd(at int) int {
	for i := at; i < len(s.ends); i++ {
		if s.ends[i] {
			return i + 1
		}
	}
	return len(s.letters)
}

func indexRunes(in, want []rune) int {
	for i := 0; i+len(want) <= len(in); i++ {
		if slices.Equal(in[i:i+len(want)], want) {
			return i
		}
	}
	return -1
}

// comment er lemmaet og forklaringi paa ei side.
func comment(r io.Reader) (lemma string, runs []tei.Run, err error) {
	root, err := html.Parse(r)
	if err != nil {
		return "", nil, err
	}
	box := find(root, "kommentarFelt")
	if box == nil {
		return "", nil, errors.New("ingen kommentar paa sida")
	}
	var walk func(*html.Node, bool)
	walk = func(n *html.Node, italic bool) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type == html.TextNode:
				// «&amp;eth;» paa sida er «ð»
				add(&runs, html.UnescapeString(c.Data), italic)
			case attr(c, "class") == "kommentarFeltHead":
			case c.Data == "div" && lemma == "":
				lemma = strings.TrimSuffix(strings.Join(
					strings.Fields(text(c)), " "), "]")
			default:
				walk(c, italic || isItalic(c))
			}
		}
	}
	walk(box, false)
	runs = dropEmptyRefs(runs)
	if !slices.ContainsFunc(runs, hasLetters) || lemma == "" {
		return "", nil, errors.New("tom kommentar")
	}
	return lemma, runs, nil
}

func hasLetters(r tei.Run) bool {
	return strings.ContainsFunc(r.Text, func(c rune) bool {
		return unicode.IsLetter(c) || unicode.IsDigit(c)
	})
}

// Sidone segjer «jf. kommentar til» utan aa segja kva for ein.
var (
	reEmptyParens = regexp.MustCompile(
		` *\((?:jf\.|se)(?: også)? kommentar til *\)`)
	reEmptyRef = regexp.MustCompile(
		`[,;]? *(?:(?:[Jj]f\.|[Ss]e)(?: også)? )?` +
			`kommentar til *([.,;)])`)
	reEmptyEnd = regexp.MustCompile(
		`[,;]? *(?:(?:[Jj]f\.|[Ss]e)(?: også)? )?kommentar til *$`)
)

func dropEmptyRefs(runs []tei.Run) (out []tei.Run) {
	for i, r := range runs {
		r.Text = reEmptyParens.ReplaceAllString(r.Text, "")
		r.Text = reEmptyRef.ReplaceAllString(r.Text, "$1")
		if i == len(runs)-1 {
			r.Text = reEmptyEnd.ReplaceAllString(r.Text, "")
			r.Text = strings.TrimRight(r.Text, " ")
		}
		if r.Text != "" {
			out = append(out, r)
		}
	}
	return out
}

func isItalic(n *html.Node) bool {
	return n.Data == "em" || n.Data == "i" ||
		attr(n, "class") == "kursivTittel" ||
		strings.Contains(attr(n, "style"), "italic")
}

// add legg text til runs, med eitt mellomrom millom ordi.
func add(runs *[]tei.Run, text string, italic bool) {
	words := strings.Join(strings.Fields(text), " ")
	if words == "" {
		words = " "
	} else {
		if strings.TrimLeft(text, " \t\r\n") != text {
			words = " " + words
		}
		if strings.TrimRight(text, " \t\r\n") != text {
			words += " "
		}
	}
	rr := *runs
	if n := len(rr); n == 0 || strings.HasSuffix(rr[n-1].Text, " ") {
		if words = strings.TrimLeft(words, " "); words == "" {
			return
		}
	}
	if n := len(rr); n > 0 && rr[n-1].Italic == italic {
		rr[n-1].Text += words
		return
	}
	*runs = append(rr, tei.Run{Text: words, Italic: italic})
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func find(n *html.Node, class string) *html.Node {
	if attr(n, "class") == class {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := find(c, class); f != nil {
			return f
		}
	}
	return nil
}

func text(n *html.Node) (s string) {
	if n.Type == html.TextNode {
		return n.Data
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		s += text(c)
	}
	return s
}

// gap er ein stad der tekstene skil lag: da bokstavar fraa a i den eine,
// og db bokstavar fraa b i den andre.
type gap struct{ a, da, b, db int }

// gaps er alle stadene der a og b skil lag. Sidone er like, eller mest
// like. Finn ein ikkje att vegen, er resten eitt stort hol.
func gaps(a, b []rune) (out []gap) {
	const same, reach = 16, 2000 // DraCor vantar sume replikkar
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		if a[i] == b[j] {
			i, j = i+1, j+1
			continue
		}
		di, dj, ok := meet(a[i:], b[j:], same, reach)
		if !ok {
			break
		}
		out = append(out, gap{i, di, j, dj})
		i, j = i+di, j+dj
	}
	if i < len(a) || j < len(b) {
		out = append(out, gap{i, len(a) - i, j, len(b) - j})
	}
	return out
}

// align gjev for kvart tal paa bokstavar i a kor mange det er i b, eller
// -1 der tekstene skil lag.
func align(a, b []rune) []int {
	to := make([]int, len(a)+1)
	for i := range to {
		to[i] = i
	}
	for _, g := range gaps(a, b) {
		for i := g.a + 1; i < g.a+g.da; i++ {
			to[i] = -1
		}
		for i := max(g.a+g.da, g.a+1); i <= len(a); i++ {
			to[i] = g.b + g.db + i - g.a - g.da
		}
		if g.da > 0 && g.a+g.da == len(a) {
			to[len(a)] = -1
		}
	}
	return to
}

// meet er den næraste staden der a og b er like att.
func meet(a, b []rune, same, reach int) (di, dj int, ok bool) {
	for sum := 1; sum <= reach; sum++ {
		for di := 0; di <= sum; di++ {
			dj := sum - di
			if di+same <= len(a) && dj+same <= len(b) &&
				slices.Equal(a[di:di+same], b[dj:dj+same]) {
				return di, dj, true
			}
		}
	}
	return 0, 0, false
}

// count er kor det gjekk med forklaringane til eit stykke.
type count struct {
	all, front, missing, broken, unmatched, firstWord, placed int
}

// place skriv fila med notone til stykket.
func place(dir, play, code string) (c count, err error) {
	f, err := os.Open(filepath.Join(dir, "his", code+".xml"))
	if err != nil {
		return c, err
	}
	defer f.Close()
	src, err := readSource(f)
	if err != nil {
		return c, err
	}
	file := filepath.Join(dir, play+".xml")
	out := tei.NotesFile(file)
	s, err := tei.LesFil(file)
	if err != nil {
		return c, err
	}
	ours := s.Letters()
	to := align(src.letters, ours)
	c.all, c.front = len(src.anchors)+src.front, src.front
	var notes []*tei.Note
	for _, a := range src.anchors {
		page, err := os.Open(filepath.Join(dir, "his", code,
			a.id+".html"))
		if errors.Is(err, fs.ErrNotExist) {
			c.missing++
			continue
		}
		if err != nil {
			return c, err
		}
		lemma, runs, err := comment(page)
		page.Close()
		if err != nil {
			c.broken++
			continue
		}
		end, found := src.endOf(a.at, lemma)
		at := to[end]
		if at <= 0 {
			c.unmatched++
			continue
		}
		if !found {
			c.firstWord++
		}
		if tei.IsLetter([]rune(lemma)[len([]rune(lemma))-1]) {
			lemma += ":"
		}
		runs = append([]tei.Run{{Text: lemma, Bold: true},
			{Text: " "}}, runs...)
		notes = append(notes, &tei.Note{At: at,
			Last: tei.Last(ours[:at]), Runs: runs})
	}
	slices.SortStableFunc(notes, func(a, b *tei.Note) int {
		return a.At - b.At
	})
	data, err := json.Marshal(notes)
	if err != nil {
		return c, err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return c, err
	}
	if err := os.WriteFile(out+".new", data, 0o644); err != nil {
		return c, err
	}
	c.placed = len(notes)
	return c, os.Rename(out+".new", out)
}
