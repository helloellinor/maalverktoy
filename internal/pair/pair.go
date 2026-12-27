// Package pair finds which paragraphs say the same in two editions of a
// book in different languages, so they can stand side by side.
//
// It needs no dictionary. Numbers, names and words that look alike show
// which chapters belong together, and the rest is learnt from the two
// texts. What comes out is block ids and places, never text.
package pair

import (
	"slices"
	"strings"
	"sync"

	"aasen/internal/bok"
)

// Version goes up when the same two books would be paired otherwise.
const Version = 1

// Row is blocks that say the same, in reading order. One side is empty
// when the other edition has nothing there.
type Row struct {
	A []string `json:"a,omitempty"`
	B []string `json:"b,omitempty"`
	// Steps are the places in the row where both sides start on the
	// same again. The first is the start of the row, and is left out.
	Steps []Step `json:"steps,omitempty"`
}

// Step is a place on each side: which block of the row, from 0, and the
// offset in its text in UTF-16 units; first for A, then for B.
type Step [4]int

// Swap is the rows seen from the other edition.
func Swap(rows []Row) []Row {
	all := make([]Row, len(rows))
	for i, r := range rows {
		all[i] = Row{A: r.B, B: r.A}
		for _, s := range r.Steps {
			all[i].Steps = append(all[i].Steps,
				Step{s[2], s[3], s[0], s[1]})
		}
	}
	return all
}

// unit is a chapter, a block or a sentence.
type unit struct {
	id    string
	at    int // where in the block it starts, in UTF-16 units
	text  string
	size  int
	prose bool // may be cut into sentences
	words []string
	ix    []int // the words, as numbers in the vocabulary
}

type row struct{ a, b []*unit }

func (r row) both() bool { return len(r.a) > 0 && len(r.b) > 0 }

func numbers(uu []*unit) (ix []int) {
	for _, u := range uu {
		ix = append(ix, u.ix...)
	}
	return ix
}

func reverse[T any](s []T) { slices.Reverse(s) }

// figure is the one word a picture has.
const figure = "§figure"

// read is the chapters of a book, without the pages before and after the
// text, and without notes.
func read(b *bok.Bok) (parts [][]*unit) {
	for _, d := range b.Delar {
		if d.Slag != "" {
			continue
		}
		var part []*unit
		for _, bl := range d.Blokker {
			t := bl.Tekst()
			u := &unit{id: bl.Id, text: t, size: len([]rune(t)),
				prose: bl.Slag == bok.Avsnitt, words: wordsOf(t)}
			switch {
			case bl.Slag == bok.Note || bl.Slag == bok.Skil:
				continue
			case bl.Slag == bok.Figure:
				u.text, u.size, u.words = "", 0, []string{figure}
			case strings.TrimSpace(t) == "":
				continue
			case len(u.words) == 0: // «…» or «* * *»
				u.words = []string{strings.TrimSpace(t)}
			}
			part = append(part, u)
		}
		if part != nil {
			parts = append(parts, part)
		}
	}
	return parts
}

func whole(parts [][]*unit) (all []*unit) {
	for _, p := range parts {
		all = append(all, &unit{size: int(sizeOf(p)), ix: numbers(p)})
	}
	return all
}

const (
	rounds = 3
	// tooBig is how many pairs of blocks one chapter may have. A book in
	// one piece would take all the memory there is.
	tooBig = 400_000
	// enough is the share of the text that must have a partner. With less
	// the two are not the same book after all.
	enough = 0.6
)

// Books pairs two editions, or gives nil when they don't go together.
func Books(one, two *bok.Bok) []Row {
	x, y := read(one), read(two)
	a, b := slices.Concat(x...), slices.Concat(y...)
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	l := newLexicon(a, b)
	ratio := sizeOf(b) / max(sizeOf(a), 1)
	c := cutter{a: whole(x), b: whole(y), l: l, ratio: ratio}
	c.like = l.likeness(c.a, c.b)
	chapters := c.cut(4, 1)
	cutters := make([]*cutter, len(chapters))
	for i, p := range chapters {
		k := &cutter{a: slices.Concat(x[p.a : p.a+p.na]...),
			b: slices.Concat(y[p.b : p.b+p.nb]...),
			l: l, ratio: ratio}
		if len(k.a)*len(k.b) > tooBig {
			return nil
		}
		cutters[i] = k
	}
	var rows [][]row
	for n := range rounds {
		rows = inChapters(cutters, func(k *cutter) []row {
			k.doubt = doubt
			if n == 0 {
				k.doubt = firstDoubt
			}
			return k.rows()
		})
		if n < rounds-1 {
			l.learn(slices.Concat(rows...))
		}
	}
	paired, all := 0., sizeOf(a)+sizeOf(b)
	for _, r := range slices.Concat(rows...) {
		if r.both() {
			paired += sizeOf(r.a) + sizeOf(r.b)
		}
	}
	if paired < enough*all {
		return nil
	}
	at := map[*cutter]int{}
	for i, k := range cutters {
		at[k] = i
	}
	return slices.Concat(inChapters(cutters, func(k *cutter) (out []Row) {
		for _, r := range l.joinCrossed(rows[at[k]], ratio) {
			out = append(out, Row{ids(r.a), ids(r.b),
				l.steps(r, ratio)})
		}
		return out
	})...)
}

// rows cuts one chapter. Without a partner each block stands alone.
func (c *cutter) rows() (all []row) {
	if len(c.a)*len(c.b) == 0 {
		for _, u := range c.a {
			all = append(all, row{a: []*unit{u}})
		}
		for _, u := range c.b {
			all = append(all, row{b: []*unit{u}})
		}
		return all
	}
	for _, p := range c.cut(14, 9) {
		all = append(all, row{c.a[p.a : p.a+p.na], c.b[p.b : p.b+p.nb]})
	}
	return all
}

func ids(uu []*unit) (all []string) {
	for _, u := range uu {
		all = append(all, u.id)
	}
	return all
}

// inChapters does the chapters two at a time: people read on the same
// machine meanwhile.
func inChapters[T any](cc []*cutter, do func(*cutter) []T) [][]T {
	all := make([][]T, len(cc))
	var wait sync.WaitGroup
	slots := make(chan bool, 2)
	for i, c := range cc {
		wait.Add(1)
		slots <- true
		go func() {
			defer wait.Done()
			defer func() { <-slots }()
			all[i] = do(c)
			c.ab, c.ba, c.near = nil, nil, nearby{}
		}()
	}
	wait.Wait()
	return all
}
