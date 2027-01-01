package main

// «Gamle ord»: short, old words, one at a time. The reader keeps a word or
// lets it pass. What is kept lies in the drawer and comes back later with
// the word hidden. It counts cards, never days. The words are in
// oldwords/, with their sources; what each reader has kept is in
// oldwords.json in their own folder.

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"
)

const oldWordsName = "Gamle ord"

func init() {
	bibliotekFunc["oldWordsName"] = func() string { return oldWordsName }
}

//go:embed oldwords/words.json
var oldWordsFile []byte

type oldWord struct {
	Word     string   `json:"word"`
	ID       string   `json:"id"`
	Class    string   `json:"class"`
	Gender   []string `json:"gender,omitempty"`
	Meaning  string   `json:"meaning"`
	Norse    string   `json:"norse"`
	Theme    string   `json:"theme"`
	Source   string   `json:"source,omitempty"`
	Compared bool     `json:"compared,omitempty"`
}

// key names the word in the drawers, for good.
func (w oldWord) key() string { return w.Word + ":" + w.ID }

// oldThemes is the order the themes are listed in.
var oldThemes = []string{"Lagnad og død", "Vette og trolldom", "Vêr",
	"Eld og ljos", "Hav og strand", "Landskap", "Otte, sorg og lengt",
	"Sinne og strid", "Lyd", "Ætt og folk", "Styrke og lynne",
	"Hug og tale", "Eid og lov", "Kropp", "Dyr", "Det som gror",
	"Rørsle", "Arbeid og hus"}

// oldWordList has the keys of the words, in the order they come up.
type oldWordList struct {
	words []oldWord
	keys  []string
	known map[string]bool
}

var oldWordsAll = sync.OnceValue(func() *oldWordList {
	l := &oldWordList{known: map[string]bool{}}
	if err := json.Unmarshal(oldWordsFile, &l.words); err != nil {
		log.Fatalf("oldwords/words.json: %v", err)
	}
	for _, w := range l.words {
		l.keys = append(l.keys, w.key())
		l.known[w.key()] = true
	}
	return l
})

// keptWord is a word in the drawer.
type keptWord struct {
	Kept  time.Time `json:"kept"`  // when the reader kept it
	Due   int       `json:"due"`   // it is back when so many are turned
	Rests int       `json:"rests"` // times it has rested since last «soon»
}

// oldCard is the card in front. Back: it is from the drawer, and comes
// with the word hidden.
type oldCard struct {
	Word string `json:"word"`
	Back bool   `json:"back,omitempty"`
}

// oldUndo is what the last answer changed.
type oldUndo struct {
	Now    oldCard   `json:"now"`
	Turned int       `json:"turned"`
	Fresh  int       `json:"fresh"`
	Kept   *keptWord `json:"kept,omitempty"` // as it was; nil: not kept
}

// drawer is the file. Words are named by their key everywhere.
type drawer struct {
	Rev    int                 `json:"rev"`    // one more for each change
	Turned int                 `json:"turned"` // cards answered
	Fresh  int                 `json:"fresh"`  // new ones since one came back
	Kept   map[string]keptWord `json:"kept"`
	Seen   []string            `json:"seen"` // not to come as new again
	Now    *oldCard            `json:"now,omitempty"`
	Undo   *oldUndo            `json:"undo,omitempty"`
}

func (d drawer) clone() drawer {
	d.Kept = maps.Clone(d.Kept)
	if d.Kept == nil {
		d.Kept = map[string]keptWord{}
	}
	d.Seen = slices.Clone(d.Seen)
	return d
}

func (d *drawer) see(key string) {
	if !slices.Contains(d.Seen, key) {
		d.Seen = append(d.Seen, key)
	}
}

// How many cards go by before a kept word is back.
const (
	backFirst = 8
	backSoon  = 6
	backRest  = 40 // and three times as many for each rest
	backMost  = 1000
)

func restFor(rests int) int {
	n := backRest
	for ; rests > 0 && n < backMost; rests-- {
		n *= 3
	}
	return min(n, backMost)
}

// next puts the next card in front: a new word, and after two new ones a
// kept one that is due.
func (d *drawer) next() {
	all := oldWordsAll()
	last := ""
	if d.Now != nil {
		last = d.Now.Word
	}
	var mine []string
	for k := range d.Kept {
		if all.known[k] {
			mine = append(mine, k)
		}
	}
	slices.SortFunc(mine, func(a, b string) int {
		if c := d.Kept[a].Due - d.Kept[b].Due; c != 0 {
			return c
		}
		if a < b {
			return -1
		}
		return 1
	})
	seen := map[string]bool{}
	for _, k := range d.Seen {
		seen[k] = true
	}
	fresh := ""
	for _, k := range all.keys {
		if _, kept := d.Kept[k]; !kept && !seen[k] {
			fresh = k
			break
		}
	}
	if fresh == "" && len(mine) == 0 { // all went by: from the top
		d.Seen, d.Undo, fresh = nil, nil, all.keys[0]
	}
	due := len(mine) > 0 && d.Kept[mine[0]].Due <= d.Turned
	if fresh != "" && !(due && d.Fresh >= 2) {
		d.Now = &oldCard{Word: fresh}
		d.Fresh++
		return
	}
	back := mine[0]
	if !due && back == last && len(mine) > 1 {
		back = mine[1]
	}
	d.Now, d.Fresh = &oldCard{Word: back, Back: true}, 0
}

// What a reader can do.
const (
	oldKeep  = "keep" // the new word in front
	oldPass  = "pass"
	oldSoon  = "soon" // the kept word in front
	oldRest  = "rest"
	oldTake  = "take" // any word, from the drawer
	oldDrop  = "drop"
	oldAgain = "undo" // the last answer, if nothing came after
)

var errOldWord = errors.New("no such word, or nothing to do with it")

// apply does it, and tells whether anything was changed. Another device
// may have answered the card already. Then a word is still kept or passed
// by, but the card in front stays, and a kept one does not rest twice.
func (d *drawer) apply(act, key string, rev int, now time.Time) (bool,
	error) {
	if act == oldAgain {
		u := d.Undo
		if u == nil || rev != d.Rev {
			return false, nil
		}
		key = u.Now.Word
		d.Now, d.Turned, d.Fresh, d.Undo = &u.Now, u.Turned, u.Fresh, nil
		if u.Kept != nil {
			d.Kept[key] = *u.Kept
		} else {
			delete(d.Kept, key)
			d.Seen = slices.DeleteFunc(d.Seen,
				func(k string) bool { return k == key })
		}
		return true, nil
	}
	if !oldWordsAll().known[key] {
		return false, errOldWord
	}
	was, kept := d.Kept[key]
	front := d.Now != nil && d.Now.Word == key
	answer := front && d.Now.Back == (act == oldSoon || act == oldRest)
	undo := &oldUndo{Turned: d.Turned, Fresh: d.Fresh}
	if kept {
		old := was // was is changed below
		undo.Kept = &old
	}
	if answer {
		undo.Now = *d.Now
	}
	switch act {
	case oldKeep, oldPass:
		if answer {
			d.Turned++
		} else if kept || act == oldPass && slices.Contains(d.Seen, key) {
			return false, nil
		}
		d.see(key)
		if act == oldKeep {
			d.Kept[key] = keptWord{now, d.Turned + backFirst, 0}
		}
	case oldSoon, oldRest:
		if !answer || !kept {
			return false, nil
		}
		d.Turned++
		if act == oldSoon {
			was.Due, was.Rests = d.Turned+backSoon, 0
		} else {
			was.Due = d.Turned + restFor(was.Rests)
			was.Rests++
		}
		d.Kept[key] = was
	case oldTake, oldDrop:
		if kept == (act == oldTake) {
			return false, nil
		}
		answer = false
		d.see(key)
		if act == oldTake {
			d.Kept[key] = keptWord{now, d.Turned + backFirst, 0}
		} else {
			delete(d.Kept, key)
		}
	default:
		return false, errOldWord
	}
	d.Undo = nil
	if answer {
		d.Undo = undo
	}
	if front {
		d.next()
	}
	return true, nil
}

// drawerFile is the drawer of one reader.
type drawerFile struct {
	mu     sync.Mutex
	path   string
	has    drawer
	broken error // the file could not be read: nothing is written
}

func readDrawer(dir string) *drawerFile {
	o := &drawerFile{path: filepath.Join(dir, "oldwords.json")}
	raw, err := os.ReadFile(o.path)
	if err == nil {
		err = json.Unmarshal(raw, &o.has)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("the drawer in %s is shut: %v", dir, err)
		o.broken = err
	}
	o.has = o.has.clone()
	if n := o.has.Now; n != nil {
		_, kept := o.has.Kept[n.Word]
		if !oldWordsAll().known[n.Word] || n.Back != kept {
			o.has.Now = nil
		}
	}
	if o.has.Now == nil {
		o.has.next()
	}
	return o
}

// oldView is what the page needs to know.
type oldView struct {
	Rev  int      `json:"rev"`
	Now  oldCard  `json:"now"`
	Kept []string `json:"kept"`
	Undo bool     `json:"undo"`
	Done bool     `json:"done"` // what was asked for, was done now
}

func (o *drawerFile) view(done bool) oldView {
	v := oldView{Rev: o.has.Rev, Now: *o.has.Now, Kept: []string{},
		Undo: o.has.Undo != nil, Done: done}
	for k := range o.has.Kept {
		if oldWordsAll().known[k] {
			v.Kept = append(v.Kept, k)
		}
	}
	slices.Sort(v.Kept)
	return v
}

func (o *drawerFile) get() (oldView, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.view(false), o.broken
}

// do changes the drawer on disk first, so that what is shown is saved.
func (o *drawerFile) do(act, key string, rev int, now time.Time) (oldView,
	error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.broken != nil {
		return oldView{}, o.broken
	}
	d := o.has.clone()
	done, err := d.apply(act, key, rev, now)
	if err != nil {
		return oldView{}, err
	}
	if !done {
		return o.view(false), nil
	}
	d.Rev++
	raw, err := json.MarshalIndent(d, "", " ")
	if err != nil {
		return oldView{}, err
	}
	if err := writeAtomic(o.path, raw); err != nil {
		return oldView{}, fmt.Errorf("the drawer: %w", err)
	}
	o.has = d
	return o.view(true), nil
}

// inScript is JSON for a <script>; Marshal escapes what could end it.
func inScript(v any) (template.JS, error) {
	raw, err := json.Marshal(v)
	return template.JS(raw), err
}

func (b *Bibliotek) oldWordRoutes(mux *http.ServeMux,
	vis func(http.ResponseWriter, string, any)) {
	shut := func(w http.ResponseWriter, err error) {
		log.Printf("old words: %v", err)
		http.Error(w, "Skuffa let seg ikkje opna.",
			http.StatusInternalServerError)
	}
	mux.HandleFunc("GET /oldwords", func(w http.ResponseWriter,
		r *http.Request) {
		v, err := b.drawer.get()
		if err != nil {
			shut(w, err)
			return
		}
		words, err := inScript(oldWordsAll().words)
		if err != nil {
			shut(w, err)
			return
		}
		state, err := inScript(v)
		if err != nil {
			shut(w, err)
			return
		}
		vis(w, "oldwords.html", struct {
			Home         []*hyllebok
			Due          int
			Themes       []string
			Words, State template.JS
		}{b.homeSpines(), b.kort.forfalne(), oldThemes, words, state})
	})
	mux.HandleFunc("GET /oldwords/now", func(w http.ResponseWriter,
		r *http.Request) {
		v, err := b.drawer.get()
		if err != nil {
			shut(w, err)
			return
		}
		svarJSON(w, v)
	})
	mux.HandleFunc("POST /oldwords", func(w http.ResponseWriter,
		r *http.Request) {
		rev, _ := strconv.Atoi(r.FormValue("rev"))
		v, err := b.drawer.do(r.FormValue("act"), r.FormValue("word"),
			rev, lesartid(r))
		switch {
		case errors.Is(err, errOldWord):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case err != nil:
			vartIkkjeLagra(w, err)
		default:
			svarJSON(w, v)
		}
	})
}
