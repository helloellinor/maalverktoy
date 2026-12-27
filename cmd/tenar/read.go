package main

// «Lesen»: the books the reader has marked as read. The mark is a line in
// the log (read.set, read.clear), so the phone has it too, and it can be
// made without a net. When it was made is known, but that is not when the
// book was read, so no page shows it.

import (
	"net/url"
	"strings"
	"time"

	"aasen/internal/drill"
)

// readMarks is when each marked book was marked, by the book's id.
type readMarks map[string]time.Time

func (b *Bibliotek) readMarks() readMarks {
	m := readMarks{}
	b.kort.Look(func(s *drill.State) {
		for id, t := range s.Read {
			m[id] = t
		}
	})
	return m
}

// libraryBook is a book in /api/v1/library. Read and Shown, the edition
// the shelf shows (shownIds), are kept out of bokpost, for rev is made of
// that: a mark or a choice must not send the phone after the whole
// book again.
type libraryBook struct {
	bokpost
	Read  string `json:"read,omitempty"`
	Shown bool   `json:"shown,omitempty"`
}

func (m readMarks) post(p bokpost) libraryBook {
	l := libraryBook{bokpost: p}
	if t, ok := m[p.Id]; ok {
		l.Read = t.Format(time.RFC3339)
	}
	return l
}

// readable is what read.js needs to know about a book on the shelf. The
// ids are escaped, with a space between them.
type readable struct {
	Editions string // all editions of the work
	Marked   string // those that are marked; empty: none
}

func (m readMarks) of(bk *hyllebok) readable {
	all := bk.Utgaavor
	if len(all) == 0 {
		all = []*hyllebok{bk}
	}
	var ids, marked []string
	for _, e := range all {
		id := url.PathEscape(e.Id)
		ids = append(ids, id)
		if _, ok := m[e.Id]; ok {
			marked = append(marked, id)
		}
	}
	return readable{strings.Join(ids, " "), strings.Join(marked, " ")}
}

// edition is the same for one edition alone, as under «Sist lese».
func (m readMarks) edition(bk *hyllebok) readable {
	one := *bk
	one.Utgaavor = nil
	return m.of(&one)
}
