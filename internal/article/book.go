// Package article saves web articles as books for the reader: one part,
// made of blocks, in the shared block model (SPEC.md §2). A saved
// article is a frozen copy. It never changes when the site does, so a
// place in it (block id and offset) stays the same place.
package article

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
)

// Block kinds. heading, para and break are in SPEC.md already; figure,
// quote and list are new with articles.
const (
	Heading = "heading" // level 1 or 2
	Para    = "para"    // one para per line, more than one after <br>
	Break   = "break"   // a scene break, no text
	Figure  = "figure"  // src, alt, width, height; paras: the caption
	Quote   = "quote"   // one para per paragraph
	List    = "list"    // one para per item; ordered: numbered
)

// How much of the article came through.
const (
	Whole   = "whole"
	Opening = "opening" // only the start: the rest is behind a paywall
	Unsure  = "unsure"  // the paper says "not free", and no length
)

// partId is the one part of an article.
const partId = "a1"

// Book is book.json: what the article is, without its text.
type Book struct {
	Id        string    `json:"id"`
	Kind      string    `json:"kind"` // always "article"
	Title     string    `json:"title"`
	Author    string    `json:"author,omitempty"`
	Site      string    `json:"site"`
	URL       string    `json:"url"`
	Published string    `json:"published,omitempty"` // 2006-01-02
	Lang      string    `json:"lang"`
	Hyph      string    `json:"hyph"`
	Extent    string    `json:"extent"`
	Words     int       `json:"words"`
	Stated    int       `json:"statedWords,omitempty"`
	Rev       string    `json:"rev"`
	Saved     time.Time `json:"saved"`
	Parts     []PartRef `json:"parts"`
}

// PartRef names a part in book.json.
type PartRef struct {
	Id    string `json:"id"`
	Title string `json:"title"`
}

// Part is parts/a1.json: the text.
type Part struct {
	Id     string  `json:"id"`
	Title  string  `json:"title"`
	Blocks []Block `json:"blocks"`
}

// Block is one piece of the text.
type Block struct {
	Id      string `json:"id"`
	Kind    string `json:"kind"`
	Level   int    `json:"level,omitempty"`
	Ordered bool   `json:"ordered,omitempty"`
	Src     string `json:"src,omitempty"` // file name in img/
	Alt     string `json:"alt,omitempty"`
	Width   int    `json:"width,omitempty"`
	Height  int    `json:"height,omitempty"`
	Paras   []Line `json:"paras,omitempty"`

	group  int    // blocks set from the same element
	remote string // where the picture is on the web
}

// Line is a para in SPEC.md: a run of text on its own line.
type Line struct {
	Runs []Run `json:"runs"`
}

// Run is a piece of text set one way.
type Run struct {
	T      string `json:"t"`
	Em     bool   `json:"em,omitempty"`
	Strong bool   `json:"strong,omitempty"`
	Href   string `json:"href,omitempty"`
}

// Text is the para as plain text.
func (l Line) Text() string {
	var b strings.Builder
	for _, r := range l.Runs {
		b.WriteString(r.T)
	}
	return b.String()
}

// Text is the block as plain text, the paras joined with \n.
func (b Block) Text() string {
	lines := make([]string, len(b.Paras))
	for i, l := range b.Paras {
		lines[i] = l.Text()
	}
	return strings.Join(lines, "\n")
}

// words counts the words of the body; captions are not the article.
func words(blocks []Block) int {
	n := 0
	for _, b := range blocks {
		if b.Kind != Figure {
			n += len(strings.Fields(b.Text()))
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

// Text is the whole part as plain text, one block per line.
func (p Part) Text() string {
	var b strings.Builder
	for _, bl := range p.Blocks {
		if bl.Kind != Break {
			b.WriteString(bl.Text() + "\n")
		}
	}
	return strings.TrimSpace(b.String())
}

// WordsFrom counts the words from block id to the end.
func (p Part) WordsFrom(id string) int {
	for i, b := range p.Blocks {
		if b.Id == id {
			return words(p.Blocks[i:])
		}
	}
	return words(p.Blocks)
}

// Has says whether the part has a block with this id.
func (p Part) Has(id string) bool {
	for _, b := range p.Blocks {
		if b.Id == id {
			return true
		}
	}
	return false
}

// revOf is the first 12 hex digits of sha256 over the text.
func revOf(p Part) string {
	raw, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])[:12]
}
