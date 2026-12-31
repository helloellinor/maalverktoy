package main

// The marks and notes in all the books, on one page: by kind, by book, as
// they stand there, or by the day they were made. The page filters, searches
// and picks in the browser (allmarks.js); what is picked is sent as
// SPEC.md says, under Excerpts.

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"aasen/internal/bok"
	"aasen/internal/drill"
)

// The user chose these names.
const (
	marksName   = "Merke"
	excerptName = "Sitat"
)

func init() {
	bibliotekFunc["marksName"] = func() string { return marksName }
	bibliotekFunc["excerptName"] = func() string { return excerptName }
	bibliotekFunc["pencils"] = func() []int { return []int{1, 2, 3, 4} }
}

// shownMark is a mark as the page shows it, with all that is needed to
// send it on.
type shownMark struct {
	mark
	Book   string
	Title  string
	Author string
	Lang   string
	Place  string // «Kapittel 1, s. 9»
	Number string // «s. 9», what the book counts by
	Link   string // to the block; "": the book is gone
	URL    string // an article's own address
	Made   time.Time

	set *setMarkEvent // nil for a bookmark
}

// setMarkEvent is the mark.set of a mark as it stands in the log, so that
// the page can write it again with another kind or done, and change
// nothing else.
type setMarkEvent struct {
	Type  string `json:"type"`
	Mark  string `json:"mark"`
	Book  string `json:"book"`
	Part  string `json:"part"`
	Block string `json:"block"`
	From  int    `json:"from,omitempty"`
	Last  string `json:"last,omitempty"`
	To    int    `json:"to"`
	N     int    `json:"n"`
	Text  string `json:"text"`
}

func setMarkOf(m drill.Mark) *setMarkEvent {
	part := m.Part
	if part == "" {
		part = "a1"
	}
	return &setMarkEvent{drill.MarkSet, m.Mark, m.Book, part, m.Block,
		m.From, m.Last, m.To, m.N, m.Text}
}

// markButton is what the reader can do with a mark in its list. Kind and
// Done are what is written; a button without Kind shares the words.
type markButton struct {
	Name string
	Kind string
	Done bool
	Set  string // the event to write again, as JSON
}

// Button is nil when there is nothing to do.
func (m shownMark) Button() (*markButton, error) {
	if m.set == nil {
		return nil, nil
	}
	b := &markButton{}
	k := kindOf(m.Kind)
	switch {
	case k == nil:
		k = kindOfLine(m.N)
		b.Name, b.Kind = "Legg i "+k.Name, k.Kind
	case k.Kind == drill.Quote:
		return &markButton{Name: "Del"}, nil
	case k.Settle == "":
		return nil, nil
	default:
		b.Name, b.Kind, b.Done = k.Settle, k.Kind, true
	}
	set, err := json.Marshal(m.set)
	b.Set = string(set)
	return b, err
}

// Quoted is the words, with the round s.
func (m shownMark) Quoted() string { return rundS(m.Text) }

// Source is the line under the words when they are sent.
func (m shownMark) Source() string {
	return strings.Join(slices.DeleteFunc(
		[]string{m.Author, m.Title, m.Number},
		func(s string) bool { return s == "" }), ", ")
}

// From is Source without the author, for the page by day.
func (m shownMark) From() string {
	if m.Number == "" {
		return m.Title
	}
	return m.Title + ", " + m.Number
}

// goneBook heads the marks in books the reader no longer has. The words
// are in the log, so they are not lost.
const goneBook = "Bøker som er borte"

func (b *Bibliotek) hasMarks() (any bool) {
	b.kort.Look(func(s *drill.State) {
		any = len(s.Marks)+len(s.Bookmarks) > 0
	})
	return any
}

// allMarks are the reader's marks and bookmarks in every book: the book with the
// newest mark first, and in it the order of the book.
func (b *Bibliotek) allMarks() []shownMark {
	made, newest := map[string]time.Time{}, map[string]time.Time{}
	gone := map[string][]mark{}
	sets := map[string]*setMarkEvent{}
	b.kort.Look(func(s *drill.State) {
		for id, m := range s.Marks {
			made[id], sets[id] = m.Made, setMarkOf(m)
			if m.Made.After(newest[m.Book]) {
				newest[m.Book] = m.Made
			}
			if !b.hasBook(m.Book) {
				_, card := s.Info[markCardId(m)]
				gone[m.Book] = append(gone[m.Book],
					markOf(m, card))
			}
		}
		for spot, e := range s.Bookmarks {
			m := bookmarkOf(e)
			made[m.Id] = e.T
			if e.T.After(newest[spot.Book]) {
				newest[spot.Book] = e.T
			}
			if !b.hasBook(spot.Book) {
				gone[spot.Book] = append(gone[spot.Book], m)
			}
		}
	})
	books := make([]string, 0, len(newest))
	for id := range newest {
		books = append(books, id)
	}
	slices.SortFunc(books, func(x, y string) int {
		if len(gone[x]) > 0 != (len(gone[y]) > 0) {
			if len(gone[x]) > 0 {
				return 1
			}
			return -1
		}
		if c := newest[y].Compare(newest[x]); c != 0 {
			return c
		}
		return strings.Compare(x, y)
	})
	var all []shownMark
	for _, id := range books {
		if l, _ := b.marksInOrder(id); l != nil {
			all = append(all, b.showMarks(id, l.Marks, made)...)
			continue
		}
		slices.SortFunc(gone[id], func(x, y mark) int {
			if c := made[x.Id].Compare(made[y.Id]); c != 0 {
				return c
			}
			return strings.Compare(x.Id, y.Id)
		})
		for _, m := range gone[id] {
			all = append(all, shownMark{mark: m, Book: id,
				Made: made[m.Id]})
		}
	}
	for i := range all {
		all[i].set = sets[all[i].Id]
	}
	return all
}

// showMarks sets the marks in one book in its frame: the title, and
// where each one stands.
func (b *Bibliotek) showMarks(id string, marks []mark,
	made map[string]time.Time) []shownMark {
	boki, bk := b.model(id), b.anyBook(id)
	if boki == nil || bk == nil { // it went away just now
		return nil
	}
	var url string
	if e, ok := b.article(id); ok {
		url = e.URL()
	}
	out := make([]shownMark, 0, len(marks))
	for _, m := range marks {
		s := shownMark{mark: m, Book: id, Title: bk.Rund(),
			Author: bk.Forfattar, Lang: boki.Maal,
			Link: bk.Lenkja, URL: url, Made: made[m.Id]}
		if m.Part < len(boki.Delar) && m.Part < len(bk.Delar) {
			d := &boki.Delar[m.Part]
			i := slices.IndexFunc(d.Blokker,
				func(bl *bok.Blokk) bool {
					return bl.Id == m.Block
				})
			s.Link = bk.Delar[m.Part].Lenkja
			if i >= 0 {
				s.Link += "#" + m.Block
				s.Number = numberAt(d, i, m.From)
				if l := d.Blokker[i].Maal; l != "" {
					s.Lang = l
				}
			}
			s.Place = placeIn(bk, m.Part, s.Number)
		}
		out = append(out, s)
	}
	return out
}

// placeIn is the chapter and the number. A book in one part has no
// chapter to name.
func placeIn(bk *hyllebok, part int, number string) string {
	if len(bk.Delar) < 2 {
		return number
	}
	name := bk.Delar[part].Namn
	if _, last, ok := strings.Cut(name, " · "); ok &&
		bk.Id == grammatikkId {
		name = last
	}
	if number == "" {
		return name
	}
	return name + ", " + number
}

var (
	reParagraph = regexp.MustCompile(`§\s*(\d+)`)
	reDigits    = regexp.MustCompile(`\d+`)
)

// numberAt is the number the book itself counts by at a place: the
// printed page, the paragraph or the stanza, or "" when it has none. The
// phone has the same rule (BookNumber in Book.kt).
func numberAt(d *bok.Del, block, offset int) string {
	first, last := 0, 0
	for i, bl := range d.Blokker {
		at := 0
		for _, r := range bl.Bitar {
			if r.Side > 0 {
				if first == 0 {
					first = r.Side
				}
				if i < block || i == block && at <= offset {
					last = r.Side
				}
			}
			at += bok.Lengd(r.T)
		}
	}
	if first > 0 {
		if last == 0 {
			last = max(1, first-1)
		}
		return "s. " + strconv.Itoa(last)
	}
	for i := block; i >= 0; i-- {
		bl := d.Blokker[i]
		if m := reParagraph.FindStringSubmatch(bl.Nr); m != nil {
			return "§ " + m[1]
		}
		if bl.Slag != bok.Yverskrift || bl.Nivaa != 4 {
			continue
		}
		s := bl.Nr
		if s == "" {
			s = bl.Tekst()
		}
		if n := reDigits.FindString(s); n != "" {
			return "strofe " + n
		}
	}
	return ""
}

// ---- The page --------------------------------------------------------

// markGroup is a kind, a book, or a day.
type markGroup struct {
	Name, By string
	Book     string
	Lang     string
	Kind     string // in the list by kind; the page filters by it
	N        int    // the line of the kind, or 0
	Marks    []shownMark
}

type allMarksPage struct {
	Kinds  bool // by kind: the first view
	Days   bool // by day; neither: by book
	Titles bool // more than one book, so each mark says which
	Groups []markGroup
	Books  []markGroup // for the column beside the list
	Count  int
	Home   []*hyllebok
	Due    int
	Owner  bool // sees every page that is out, and whose it is
}

// byKind has the kinds in their order, then the marks from before, and
// last the bookmarks. A mark the reader is done with is left out here; it
// is still in the book and in the two other views.
func byKind(all []shownMark) []markGroup {
	gg := make([]markGroup, 0, len(markKinds)+2)
	for _, k := range markKinds {
		gg = append(gg, markGroup{Name: k.Name, Kind: k.Kind, N: k.N})
	}
	gg = append(gg, markGroup{Name: unsortedName, Kind: drill.Unsorted},
		markGroup{Name: "Bokmerke", Kind: "bookmark"})
	for _, m := range all {
		kind := m.Kind
		switch {
		case m.Bookmark():
			kind = "bookmark"
		case kind == "":
			kind = drill.Unsorted
		case m.Done:
			continue
		}
		i := slices.IndexFunc(gg, func(g markGroup) bool {
			return g.Kind == kind
		})
		gg[i].Marks = append(gg[i].Marks, m)
	}
	return slices.DeleteFunc(gg, func(g markGroup) bool {
		return len(g.Marks) == 0
	})
}

func byBook(all []shownMark) []markGroup {
	var gg []markGroup
	for _, m := range all {
		g := markGroup{Name: m.Title, By: m.Author, Book: m.Book,
			Lang: m.Lang}
		if m.Link == "" {
			g = markGroup{Name: goneBook, Book: "-"}
		}
		if n := len(gg); n == 0 || gg[n-1].Book != g.Book {
			gg = append(gg, g)
		}
		last := &gg[len(gg)-1]
		last.Marks = append(last.Marks, m)
	}
	return gg
}

// byDay has the newest day first, and in each day the order the marks
// were made in. A day is the date where the reader was then.
func byDay(all []shownMark, now time.Time) []markGroup {
	all = slices.Clone(all)
	day := func(m shownMark) string { return m.Made.Format(time.DateOnly) }
	slices.SortStableFunc(all, func(x, y shownMark) int {
		if c := strings.Compare(day(y), day(x)); c != 0 {
			return c
		}
		return x.Made.Compare(y.Made)
	})
	var gg []markGroup
	for _, m := range all {
		name := dayName(m.Made, now)
		if n := len(gg); n == 0 || gg[n-1].Name != name {
			gg = append(gg, markGroup{Name: name})
		}
		last := &gg[len(gg)-1]
		last.Marks = append(last.Marks, m)
	}
	return gg
}

// dayName is «I dag», «I går», «20. desember», or with the year when it
// is another.
func dayName(t, now time.Time) string {
	d := t.Format(time.DateOnly)
	switch d {
	case now.Format(time.DateOnly):
		return "I dag"
	case now.AddDate(0, 0, -1).Format(time.DateOnly):
		return "I går"
	}
	name := nynorskDay(d)
	if t.Year() == now.Year() {
		name = strings.TrimSuffix(name, " "+strconv.Itoa(t.Year()))
	}
	return name
}

func (b *Bibliotek) allMarksRoutes(mux *http.ServeMux,
	show func(http.ResponseWriter, string, any), g base) {
	mux.HandleFunc("GET /marks", func(w http.ResponseWriter,
		r *http.Request) {
		all := b.allMarks()
		p := allMarksPage{Books: byBook(all), Count: len(all),
			Home: b.homeSpines(), Due: b.kort.forfalne(),
			Owner: b.isOwner()}
		p.Titles = len(p.Books) > 1
		switch r.FormValue("view") {
		case "days":
			p.Days, p.Groups = true, byDay(all, lesartid(r))
		case "books":
			p.Groups = p.Books
		default:
			p.Kinds, p.Groups, p.Count = true, byKind(all), 0
			for _, g := range p.Groups {
				p.Count += len(g.Marks)
			}
		}
		show(w, "allmarks.html", p)
	})
}
