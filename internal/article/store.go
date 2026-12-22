package article

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"
)

// The states of an article in the list.
const (
	Unread   = "unread"
	Read     = "read"
	Archived = "archived"
)

// State is what the reader has done with the article. It lies beside
// the frozen copy, never in it.
type State struct {
	Status string `json:"status"`
	Author string `json:"author,omitempty"` // corrected by the reader
	Block  string `json:"block,omitempty"`  // the reading place
	Offset int    `json:"offset,omitempty"` // in it, SPEC.md §6
}

// Entry is one saved article.
type Entry struct {
	Book
	State State
	Part  Part
}

// Byline is the author, as the reader corrected it if they did.
func (e *Entry) Byline() string {
	return first(e.State.Author, e.Author)
}

// Minutes is the reading time of the whole article.
func (e *Entry) Minutes() int { return Minutes(e.Words) }

// MinutesLeft is the reading time from the reading place on, or 0 when
// the article is not begun.
func (e *Entry) MinutesLeft() int {
	if e.State.Block == "" {
		return 0
	}
	left := Minutes(e.Part.WordsFrom(e.State.Block))
	if left >= e.Minutes() {
		return 0
	}
	return left
}

// Partial says that this may not be the whole article.
func (e *Entry) Partial() bool { return e.Extent != Whole }

// Store keeps the articles in a folder, outside git:
//
//	<id>/book.json, <id>/parts/a1.json   the frozen copy (SPEC.md §2)
//	<id>/img/1.jpg …                     its pictures
//	<id>/state.json                      what the reader has done
type Store struct {
	mu      sync.Mutex
	dir     string
	client  *http.Client
	entries map[string]*Entry
	now     func() time.Time
}

// Open reads the articles in dir. The folder is made with the first
// article.
func Open(dir string) *Store {
	s := &Store{dir: dir, client: newClient(),
		entries: map[string]*Entry{}, now: time.Now}
	found, _ := filepath.Glob(filepath.Join(dir, "*", "book.json"))
	for _, f := range found {
		id := filepath.Base(filepath.Dir(f))
		if !idRE.MatchString(id) {
			continue // a copy that was never finished
		}
		e, err := s.load(id)
		if err != nil {
			log.Printf("article %s: %v", id, err)
			continue
		}
		s.entries[id] = e
	}
	return s
}

// Len is how many articles there are.
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.entries)
}

var idRE = regexp.MustCompile(`^art-[0-9a-f]{12}$`)

func idOf(u *url.URL) string {
	h := sha256.Sum256([]byte(addressKey(u)))
	return "art-" + hex.EncodeToString(h[:])[:12]
}

func (s *Store) load(id string) (*Entry, error) {
	e := &Entry{}
	dir := filepath.Join(s.dir, id)
	err := errors.Join(
		readJSON(filepath.Join(dir, "book.json"), &e.Book),
		readJSON(partFile(dir), &e.Part))
	if err != nil {
		return nil, err
	}
	err = readJSON(filepath.Join(dir, "state.json"), &e.State)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	e.State.Status = first(e.State.Status, Unread)
	return e, nil
}

func partFile(dir string) string {
	return filepath.Join(dir, "parts", partId+".json")
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

func writeJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// Get gives a copy of the entry, safe to read while others change it.
func (s *Store) Get(id string) (*Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[id]
	if !ok {
		return nil, false
	}
	c := *e
	return &c, true
}

// List gives the articles with this status, the newest first.
func (s *Store) List(status string) []*Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*Entry
	for _, e := range s.entries {
		if e.State.Status == status {
			c := *e
			out = append(out, &c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Saved.After(out[j].Saved)
	})
	return out
}

// Update changes the state of an article and writes it down.
func (s *Store) Update(id string, change func(*State)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.entries[id]
	if !ok {
		return os.ErrNotExist
	}
	st := e.State
	change(&st)
	path := filepath.Join(s.dir, id, "state.json")
	if err := writeJSON(path, st); err != nil {
		return err
	}
	e.State = st
	return nil
}

var pictureRE = regexp.MustCompile(`^[0-9]+\.(jpg|png|gif|webp)$`)

// Picture gives the path of a picture in the article.
func (s *Store) Picture(id, name string) (string, bool) {
	if _, ok := s.Get(id); !ok || !pictureRE.MatchString(name) {
		return "", false
	}
	return filepath.Join(s.dir, id, "img", name), true
}
