// Package article saves web articles as books for the reader, in the
// shared model (internal/bok, SPEC.md): one part, made of blocks. A
// saved article is a frozen copy. It never changes when the site does,
// so a place in it stays the same place.
package article

import (
	"strings"
	"time"

	"aasen/internal/bok"
)

// Kind is the kind of book an article is.
const Kind = "article"

// How much of the article came through.
const (
	Whole   = "whole"
	Opening = "opening" // only the start: the rest is behind a paywall
	Unsure  = "unsure"  // the paper says "not free", and no length
)

// partId is the one part of an article.
const partId = "a1"

// Meta is what is known of an article that no other book has.
type Meta struct {
	Site      string    `json:"site"`
	Published string    `json:"published,omitempty"` // 2006-01-02
	Words     int       `json:"words"`
	Stated    int       `json:"statedWords,omitempty"`
	Saved     time.Time `json:"saved"`
}

// Entry is one saved article. The model is never changed, only
// exchanged for another, so it can be read without a lock.
type Entry struct {
	Meta
	State State
	Model *bok.Bok // with the author as the reader corrected it

	frozen *bok.Bok // as it was saved
}

func (e *Entry) Id() string    { return e.Model.Id }
func (e *Entry) Title() string { return e.Model.Tittel }
func (e *Entry) Lang() string  { return e.Model.Maal }
func (e *Entry) URL() string   { return e.Model.Kjelde }

// Byline is the author, as the reader corrected it if they did.
func (e *Entry) Byline() string { return e.Model.Forf }

// Blocks is the article itself.
func (e *Entry) Blocks() []*bok.Blokk { return e.Model.Delar[0].Blokker }

// Text is the article as plain text, one block a line.
func (e *Entry) Text() string { return textOf(e.Blocks()) }

// Extent says how much of the article is here.
func (e *Entry) Extent() string { return first(e.Model.Extent, Whole) }

// Partial says that this may not be the whole article.
func (e *Entry) Partial() bool { return e.Extent() != Whole }

// Minutes is the reading time of the whole article.
func (e *Entry) Minutes() int { return Minutes(e.Words) }

// MinutesLeft is the reading time from a block on, or 0 when that is
// no less than the whole article.
func (e *Entry) MinutesLeft(block string) int {
	for i, b := range e.Blocks() {
		if b.Id != block {
			continue
		}
		left := Minutes(words(e.Blocks()[i:]))
		if left < e.Minutes() {
			return left
		}
	}
	return 0
}

// setModel puts the reader's own author in the model.
func (e *Entry) setModel() {
	e.Model = e.frozen
	if e.State.Author != "" {
		c := *e.frozen
		c.Forf = e.State.Author
		e.Model = &c
	}
}

func textOf(blocks []*bok.Blokk) string {
	var b strings.Builder
	for _, bl := range blocks {
		if bl.Slag != bok.Skil {
			b.WriteString(bl.Tekst() + "\n")
		}
	}
	return strings.TrimSpace(b.String())
}

// words counts the words of the body; captions are not the article.
func words(blocks []*bok.Blokk) int {
	n := 0
	for _, b := range blocks {
		if b.Slag != bok.Figure {
			n += len(strings.Fields(b.Tekst()))
		}
	}
	return n
}

// wordsPerMinute is an ordinary reading speed.
const wordsPerMinute = 220

// Minutes is the reading time for so many words, at least one minute.
func Minutes(words int) int {
	return max(1, (words+wordsPerMinute/2)/wordsPerMinute)
}
