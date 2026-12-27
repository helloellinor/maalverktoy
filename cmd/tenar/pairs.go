package main

// Side by side: a book and its translation, paragraph by paragraph. The
// pairing (internal/pair) takes some seconds for each two books, so it is
// done in the background and saved, in pairs/ in the card folder: block
// ids and places, never text. It is done again when a book changes.
//
// Reading one edition at a time is still how a book opens. saman.js makes
// the columns, and the other language on a phone, from what is here.

import (
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"aasen/internal/bok"
	"aasen/internal/epub"
	"aasen/internal/pair"
)

// pairedWith is the other edition of a book, and how they go together: A
// is the book itself.
type pairedWith struct {
	id   string
	rows []pair.Row
}

// pairs holds what is ready, by book.
type pairs struct {
	sync.Mutex
	of map[string]pairedWith
}

func (p *pairs) get(id string) (pairedWith, bool) {
	p.Lock()
	defer p.Unlock()
	w, ok := p.of[id]
	return w, ok
}

func (p *pairs) set(id string, w pairedWith) {
	p.Lock()
	defer p.Unlock()
	if p.of == nil {
		p.of = map[string]pairedWith{}
	}
	p.of[id] = w
}

// translationOf is the edition to stand beside bk, or nil: another
// language, and the original when there is one.
func (b *Bibliotek) translationOf(bk *hyllebok) (best *hyllebok) {
	if !b.egne.hev(bk.Id) || len(bk.Maal) != 1 {
		return nil
	}
	for _, u := range bk.Utgaavor {
		if u == bk || !b.egne.hev(u.Id) || len(u.Maal) != 1 ||
			u.Maal[0] == bk.Maal[0] || b.sameTongue(bk, u) {
			continue
		}
		if best == nil || best.Original != "" && u.Original == "" {
			best = u
		}
	}
	return best
}

// sameTongue: a Norwegian book in the old Danish spelling is no
// translation of the same book in today's.
func (b *Bibliotek) sameTongue(x, y *hyllebok) bool {
	old := false
	for _, bk := range []*hyllebok{x, y} {
		o := b.egne.syn(bk.Id)
		if o == nil || o.Maal != "nb" && o.Maal != "da" {
			return false
		}
		old = old || o.OldSpelling
	}
	return old
}

// makePairs pairs every book that has a translation, one at a time. The
// saved ones come first, so they are there at once.
func (b *Bibliotek) makePairs() {
	type two [2]string
	var work []two
	seen := map[two]bool{}
	for _, bk := range b.hylla().bøker {
		u := b.translationOf(bk)
		if u == nil {
			continue
		}
		// In the same order from both sides, so it is done once.
		t := two{min(bk.Id, u.Id), max(bk.Id, u.Id)}
		if !seen[t] {
			seen[t] = true
			work = append(work, t)
		}
	}
	// use tells what the rows are to those of the two they are for.
	use := func(t two, rows []pair.Row) {
		if len(rows) == 0 {
			return
		}
		for i, r := range [][]pair.Row{rows, pair.Swap(rows)} {
			bk := b.hylla().etter[t[i]]
			if u := b.translationOf(bk); u != nil &&
				u.Id == t[1-i] {
				b.pairs.set(bk.Id, pairedWith{u.Id, r})
			}
		}
	}
	work = slices.DeleteFunc(work, func(t two) bool {
		rows, ok := b.egne.savedPairs(t)
		use(t, rows)
		return ok
	})
	for _, t := range work {
		x, y := b.egne.les(t[0]), b.egne.les(t[1])
		if x == nil || y == nil {
			continue
		}
		start := time.Now()
		rows := pair.Books(x.Modell, y.Modell)
		log.Printf("pairs: %s, %s: %d rows, %.1f s", t[0], t[1],
			len(rows), time.Since(start).Seconds())
		b.egne.savePairs(t, rows)
		use(t, rows)
	}
	if len(work) > 0 {
		debug.FreeOSMemory()
	}
}

// savedRows is a file in pairs/. No rows: the two don't go together.
type savedRows struct {
	Of   string     `json:"of"` // pairsMark
	Rows []pair.Row `json:"rows"`
}

func (k *katalog) pairsFile(t [2]string) string {
	return filepath.Join(k.mappe, "pairs", t[0]+"+"+t[1]+".json")
}

// pairsMark changes when either book does, or the pairing.
func (k *katalog) pairsMark(t [2]string) string {
	return strconv.Itoa(pair.Version) + " " +
		filmerke(k.etter[t[0]].fil) + " " + filmerke(k.etter[t[1]].fil)
}

func (k *katalog) savedPairs(t [2]string) ([]pair.Row, bool) {
	var s savedRows
	if k.mappe == "" {
		return nil, false
	}
	raw, err := os.ReadFile(k.pairsFile(t))
	if err != nil || json.Unmarshal(raw, &s) != nil ||
		s.Of != k.pairsMark(t) {
		return nil, false
	}
	return s.Rows, true
}

func (k *katalog) savePairs(t [2]string, rows []pair.Row) {
	if k.mappe == "" {
		return
	}
	f := k.pairsFile(t)
	raw, err := json.Marshal(savedRows{k.pairsMark(t), rows})
	if err == nil {
		err = os.MkdirAll(filepath.Dir(f), 0o700)
	}
	if err == nil {
		err = writeAtomic(f, raw)
	}
	if err != nil {
		log.Printf("pairs: %v", err)
	}
}

// pagerow is a row on a page, for saman.js.
type pagerow struct {
	pair.Row
	// Page is where the other edition has it, from 1.
	Page int `json:"page,omitempty"`
}

// besides is the other edition of one page.
type besides struct {
	Id, Lang string
	Name     string // its language, as on the button: «Engelsk»
	Own      string // the language of the page itself
	On       bool   // the reader left the columns on
	Url      string // where to fetch it
	Save     string // where to tell that the columns are on or off
	Rows     string // []pagerow
	Text     template.HTML
}

// besides gives the other edition of page nr in a book, or nil. The text
// is there when whole is true.
func (b *Bibliotek) besides(bk *lesiBok, nr int, whole bool) *besides {
	w, ok := b.pairs.get(bk.Id)
	if !ok || nr < 1 || nr > len(bk.Modell.Delar) {
		return nil
	}
	own := b.hylla().etter[bk.Id]
	shelf, o := b.hylla().etter[w.id], b.egne.syn(w.id)
	if own == nil || shelf == nil || o == nil {
		return nil
	}
	s := &besides{Id: w.id, Lang: o.Maal, Name: shelf.Maal[0],
		Own: own.Maal[0], On: b.vising.columns(bk.Id),
		Url:  "/bok/" + bk.Id + "/saman/" + strconv.Itoa(nr),
		Save: "/bok/" + bk.Id + "/vising"}
	here := map[string]bool{}
	for _, bl := range bk.Modell.Delar[nr-1].Blokker {
		here[bl.Id] = true
	}
	if !slices.ContainsFunc(w.rows, func(r pair.Row) bool {
		return len(r.A) > 0 && len(r.B) > 0 && here[r.A[0]]
	}) {
		return nil
	}
	if !whole {
		return s
	}
	other := b.egne.les(w.id)
	if other == nil {
		return nil
	}
	page, block := map[string]int{}, map[string]*bok.Blokk{}
	for i, d := range other.Modell.Delar {
		for _, bl := range d.Blokker {
			page[bl.Id], block[bl.Id] = i+1, bl
		}
	}
	rows := onPage(w.rows, here, page)
	var text []*bok.Blokk
	for _, r := range rows {
		for _, id := range r.B {
			if bl := block[id]; bl != nil {
				text = append(text, bl)
			}
		}
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return nil
	}
	s.Rows, s.Text = string(raw), epub.Sats(text, "")
	return s
}

// onPage is the rows that belong to a page: those that start with one of
// its blocks, and what only the other edition has in between. page is
// where the other edition has each block.
func onPage(rows []pair.Row, here map[string]bool,
	page map[string]int) (all []pagerow) {
	var alone []pagerow // only in the other, since the last row
	last, on := 0, false
	for _, r := range rows {
		p := pagerow{Row: r}
		if len(r.B) > 0 {
			p.Page = page[r.B[0]]
		}
		if len(r.A) == 0 {
			alone = append(alone, p)
			continue
		}
		// A block alone goes with the text it follows, or opens the
		// next chapter; a whole chapter alone is left out.
		was := on
		on = here[r.A[0]]
		for _, x := range alone {
			if was && x.Page == last || on && x.Page == p.Page {
				all = append(all, x)
			}
		}
		alone = nil
		if p.Page > 0 {
			last = p.Page
		}
		mine := slices.DeleteFunc(slices.Clone(r.A),
			func(id string) bool { return !here[id] })
		if len(mine) == 0 {
			continue
		}
		if len(mine) < len(r.A) { // over a page break
			p.A, p.Steps = mine, nil
			if !on {
				p.B, p.Page = nil, 0
				on = true
			}
		}
		all = append(all, p)
	}
	for _, x := range alone {
		if on && x.Page == last {
			all = append(all, x)
		}
	}
	return all
}

func (b *Bibliotek) pairRoutes(mux *http.ServeMux,
	show func(http.ResponseWriter, string, any)) {
	mux.HandleFunc("GET /bok/{id}/saman/{nr}", func(w http.ResponseWriter,
		r *http.Request) {
		bk := b.egne.les(r.PathValue("id"))
		nr, err := strconv.Atoi(r.PathValue("nr"))
		if bk == nil || err != nil {
			http.NotFound(w, r)
			return
		}
		s := b.besides(bk, nr, true)
		if s == nil {
			http.NotFound(w, r)
			return
		}
		show(w, "besides", s)
	})
}

// pairPages is what a book needs without a connection to stand beside
// its translation.
func (b *Bibliotek) pairPages(id string) (links []string) {
	bk := b.egne.les(id)
	if bk == nil {
		return nil
	}
	for i := range bk.Modell.Delar {
		if s := b.besides(bk, i+1, false); s != nil {
			links = append(links, s.Url)
		}
	}
	return links
}

// columns says whether the reader left the columns on in a book with a
// translation. Unlike a bilingual poem it opens without them.
func (v *visingar) columns(id string) bool {
	v.Lock()
	defer v.Unlock()
	return v.bok[id] == visSaman
}

// Wide is what the button gives on a wide screen: the columns, or the way
// back from them.
func (s *besides) Wide() string {
	if s.On {
		return s.Own
	}
	return "Saman"
}

// Class is the drawing on the button: two columns, or one.
func (s *besides) Class() string {
	return strings.TrimSpace("pair-button " +
		map[bool]string{true: "one"}[s.On])
}
