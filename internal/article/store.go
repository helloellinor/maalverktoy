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
// the frozen copy, never in it. The reading place is in the log, as for
// any book.
type State struct {
	Status string `json:"status"`
	Author string `json:"author,omitempty"` // corrected by the reader
}

// Store keeps the articles in a folder, outside git:
//
//	<id>/book.json      the frozen copy, in the shared model
//	<id>/article.json   site, day, length (Meta)
//	<id>/img/1.jpg …    its pictures
//	<id>/state.json     what the reader has done
//	ids/<id>.json       the ids of its blocks (bok.GjevIdar)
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
	found, _ := filepath.Glob(filepath.Join(dir, "*", "article.json"))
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
		readJSON(filepath.Join(dir, "book.json"), &e.frozen),
		readJSON(filepath.Join(dir, "article.json"), &e.Meta))
	if err != nil {
		return nil, err
	}
	if e.frozen == nil || len(e.frozen.Delar) != 1 {
		return nil, errors.New("not an article")
	}
	err = readJSON(filepath.Join(dir, "state.json"), &e.State)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	e.State.Status = first(e.State.Status, Unread)
	e.setModel()
	return e, nil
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
	author := e.State.Author
	e.State = st
	if st.Author != author {
		e.setModel()
	}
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
