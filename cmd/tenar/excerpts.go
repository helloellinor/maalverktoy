package main

// Pages with a few marked words, for someone who has no way into the
// library (SPEC.md, Excerpts). Each is a small file of its own:
//
//	excerpts/<hash>.json
//
// The address has a random token, and the file is named by its SHA-256, so
// the files do not tell the addresses. A page is a copy of the words, and
// says nothing of which book here they are from. Taking it back removes
// the file.
//
// A page stays when its maker is no longer a reader. So the owner sees and
// can take back every page, and the maker's name is kept with it.

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"aasen/internal/bok"
)

const (
	excerptPath = "/excerpt/"
	// excerptMost is how many UTF-16 units of the books' words may go on
	// one page: as many as in the longest mark.
	excerptMost = 3000
	// excerptMarks keeps the notes and names from growing without end.
	excerptMarks = 50
	firstWords   = 60 // letters of the first excerpt, in the list
)

type quote struct {
	Text   string `json:"text"`
	Lang   string `json:"lang,omitempty"`
	Author string `json:"author,omitempty"`
	Title  string `json:"title,omitempty"`
	Place  string `json:"place,omitempty"`
	Note   string `json:"note,omitempty"`
}

// Quoted is the words with « » round them, unless they are one whole
// quotation already. quotes.js and the phone do the same.
func (q quote) Quoted() string {
	if strings.HasPrefix(q.Text, "«") &&
		strings.Index(q.Text, "»") == len(q.Text)-len("»") {
		return q.Text
	}
	return "«" + q.Text + "»"
}

type excerptPage struct {
	Reader string    `json:"reader"`
	Name   string    `json:"name,omitempty"` // a friend's
	Made   time.Time `json:"made"`
	Quotes []quote   `json:"quotes"`
}

// listedExcerpt is a page as its maker sees it in the list.
type listedExcerpt struct {
	Id    string    `json:"id"`
	Path  string    `json:"path,omitempty"` // told once, when it is made
	Made  time.Time `json:"made"`
	First string    `json:"first"`
	By    string    `json:"by,omitempty"` // a friend; for the owner
}

func (p excerptPage) listed(id string) listedExcerpt {
	l := listedExcerpt{Id: id, Made: p.Made}
	if len(p.Quotes) > 0 {
		l.First = strings.Join(strings.Fields(p.Quotes[0].Text), " ")
		if r := []rune(l.First); len(r) > firstWords {
			t := string(r[:firstWords])
			if i := strings.LastIndex(t, " "); i > 0 {
				t = t[:i]
			}
			l.First = t + " …"
		}
	}
	return l
}

// noName stands for a friend whose name is not known.
const noName = "Ukjend"

// nameKey has the friend's name in a request's context.
type nameKey struct{}

func withName(r *http.Request, name string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), nameKey{}, name))
}

func nameIn(r *http.Request) string {
	name, _ := r.Context().Value(nameKey{}).(string)
	return name
}

// isOwner is true only for the owner, signed in. Every other kind of
// account, and a library without a login, has only its own pages.
func (b *Bibliotek) isOwner() bool { return b.account == accountOwner }

type excerptStore struct{ dir string }

func openExcerpts(dir string) *excerptStore { return &excerptStore{dir} }

func (s *excerptStore) file(id string) string {
	return filepath.Join(s.dir, id+".json")
}

// add keeps the page, and gives the token that opens it.
func (s *excerptStore) add(p excerptPage) (string, error) {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return "", err
	}
	token := newToken()
	return token, writePrivate(s.file(hashOf(token)), p)
}

func (s *excerptStore) open(token string) (excerptPage, error) {
	var p excerptPage
	if !tokenRE.MatchString(token) {
		return p, fs.ErrNotExist
	}
	return p, load(s.file(hashOf(token)), &p)
}

// any tells if a page is out.
func (s *excerptStore) any() bool {
	if s == nil {
		return false
	}
	files, _ := filepath.Glob(s.file("*"))
	return len(files) > 0
}

// list are the pages one reader has made, the newest first. For the owner
// it is all pages, with the names of the friends who made them.
func (s *excerptStore) list(reader string, owner bool) []listedExcerpt {
	out := []listedExcerpt{}
	files, _ := filepath.Glob(s.file("*"))
	for _, f := range files {
		var p excerptPage
		if err := load(f, &p); err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				log.Printf("excerpts: %v", err)
			}
			continue
		}
		if p.Reader != reader && !owner {
			continue
		}
		l := p.listed(strings.TrimSuffix(filepath.Base(f), ".json"))
		if p.Reader != reader {
			if l.By = p.Name; l.By == "" {
				l.By = noName
			}
		}
		out = append(out, l)
	}
	slices.SortFunc(out, func(x, y listedExcerpt) int {
		if c := y.Made.Compare(x.Made); c != 0 {
			return c
		}
		return strings.Compare(x.Id, y.Id)
	})
	return out
}

// takeBack removes a page, if it is the reader's own. The owner can remove
// any.
func (s *excerptStore) takeBack(reader string, owner bool,
	id string) error {
	if !hashRE.MatchString(id) {
		return fs.ErrNotExist
	}
	var p excerptPage
	if err := load(s.file(id), &p); err != nil {
		return err
	}
	if p.Reader != reader && !owner {
		return fs.ErrNotExist
	}
	return os.Remove(s.file(id))
}

var (
	errNoMark  = errors.New("no such mark")
	errTooLong = errors.New("too many words")
)

// quotesOf finds the words of the marks in the reader's own log. What a
// page says is never taken from the request.
func (b *Bibliotek) quotesOf(ids []string, notes bool) ([]quote, error) {
	byId := map[string]shownMark{}
	for _, m := range b.allMarks() {
		byId[m.Id] = m
	}
	if len(ids) > excerptMarks {
		return nil, errTooLong
	}
	var out []quote
	seen, words := map[string]bool{}, 0
	for _, id := range ids {
		m, ok := byId[id]
		if !ok {
			return nil, errNoMark
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		if words += bok.Lengd(m.Text); words > excerptMost {
			return nil, errTooLong
		}
		q := quote{Text: m.Quoted(), Lang: m.Lang, Author: m.Author,
			Title: m.Title, Place: m.Number}
		if notes {
			q.Note = m.Note
		}
		out = append(out, q)
	}
	if len(out) == 0 {
		return nil, errNoMark
	}
	return out, nil
}

func (b *Bibliotek) makeExcerpt(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Marks []string `json:"marks"`
		Notes bool     `json:"notes"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		refuse(w, http.StatusBadRequest, "invalid JSON",
			"Vart ikkje laga.")
		return
	}
	quotes, err := b.quotesOf(in.Marks, in.Notes)
	switch {
	case errors.Is(err, errTooLong):
		refuse(w, http.StatusRequestEntityTooLarge, err.Error(),
			"For langt. Vel færre merke.")
		return
	case err != nil:
		refuse(w, http.StatusNotFound, err.Error(),
			"Fann ikkje merket. Last sida på nytt.")
		return
	}
	p := excerptPage{Reader: b.reader, Name: nameIn(r), Made: lesartid(r),
		Quotes: quotes}
	token, err := b.excerpts.add(p)
	if err != nil {
		log.Printf("excerpts: %v", err)
		refuse(w, http.StatusInternalServerError, "not written",
			"Vart ikkje laga.")
		return
	}
	l := p.listed(hashOf(token))
	l.Path = excerptPath + token
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(l)
}

func (b *Bibliotek) excerptRoutes(mux *http.ServeMux,
	show func(http.ResponseWriter, string, any)) {
	mux.HandleFunc("GET "+excerptPath+"{token}", func(
		w http.ResponseWriter, r *http.Request) {
		// Open to all: no cookie, no script, no address that leads on,
		// and nothing kept, so that it is gone when it is taken back.
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; "+
			"style-src 'self'; font-src 'self'; img-src 'self'; "+
			"base-uri 'none'; form-action 'none'")
		p, err := b.excerpts.open(r.PathValue("token"))
		if err != nil {
			status := http.StatusNotFound
			if !errors.Is(err, fs.ErrNotExist) {
				log.Printf("excerpts: %v", err)
				status = http.StatusInternalServerError
			}
			h.Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(status)
		}
		show(w, "excerpt.html", p.Quotes)
	})
	mux.HandleFunc("GET /api/v1/excerpts", func(w http.ResponseWriter,
		r *http.Request) {
		svarJSON(w, b.excerpts.list(b.reader, b.isOwner()))
	})
	mux.HandleFunc("POST /api/v1/excerpts", ownPages(b.makeExcerpt))
	mux.HandleFunc("DELETE /api/v1/excerpts/{id}", ownPages(func(
		w http.ResponseWriter, r *http.Request) {
		err := b.excerpts.takeBack(b.reader, b.isOwner(),
			r.PathValue("id"))
		switch {
		case errors.Is(err, fs.ErrNotExist): // gone is gone
			refuse(w, http.StatusNotFound, "no such page",
				"Sida er alt borte.")
		case err != nil:
			log.Printf("excerpts: %v", err)
			refuse(w, http.StatusInternalServerError, "not removed",
				"Vart ikkje teke attende.")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
}
