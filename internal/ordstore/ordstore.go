// Package ordstore writes the dictionary files the phone reads: one SQLite
// file for each language, with the articles compressed one by one, and every
// form a word can have. See cmd/tolkuib/README.md.
package ordstore

import (
	"bytes"
	"compress/zlib"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"
	_ "modernc.org/sqlite" // the driver
)

// Format changes when an older app could not read the file.
const Format = 1

// How a form belongs to its article.
const (
	Headword  = 0
	Inflected = 1
	Phrase    = 2
)

const schema = `
PRAGMA page_size = 4096;
PRAGMA journal_mode = OFF;
PRAGMA synchronous = OFF;
CREATE TABLE meta (name TEXT PRIMARY KEY, value) WITHOUT ROWID;
CREATE TABLE article (id INTEGER PRIMARY KEY, lemma TEXT NOT NULL,
	data BLOB NOT NULL);
CREATE TABLE form (key TEXT NOT NULL, kind INTEGER NOT NULL,
	id INTEGER NOT NULL, PRIMARY KEY (key, kind, id)) WITHOUT ROWID;
`

type row struct {
	id    int64
	lemma string
	json  []byte
}

type form struct {
	key  string
	kind int
	id   int64
}

// Store holds the articles until they are written.
type Store struct {
	rows  []row
	forms map[form]bool
}

// New is an empty store.
func New() *Store { return &Store{forms: map[form]bool{}} }

// Len is how many articles it has.
func (s *Store) Len() int { return len(s.rows) }

// Key is a form as it is looked up. The phone does the same to the word it
// looks for, and no more: other spellings are slaaupp's to know.
func Key(form string) string {
	return strings.ToLower(norm.NFC.String(strings.TrimSpace(form)))
}

// Add takes an article, and its name in lists.
func (s *Store) Add(id int64, lemma string, article any) error {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(article); err != nil {
		return err
	}
	s.rows = append(s.rows, row{id, lemma, bytes.TrimSpace(b.Bytes())})
	return nil
}

// Form says that a form finds an article.
func (s *Store) Form(key string, kind int, id int64) {
	if key = Key(key); key != "" {
		s.forms[form{key, kind, id}] = true
	}
}

// Write makes the file. The same articles give the same bytes.
func (s *Store) Write(path string, meta map[string]string) (err error) {
	tmp := path + ".tmp"
	if err := os.Remove(tmp); err != nil && !os.IsNotExist(err) {
		return err
	}
	defer os.Remove(tmp)
	db, err := sql.Open("sqlite", tmp)
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	if err = s.fill(db, meta); err != nil {
		db.Close()
		return err
	}
	if err = db.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) fill(db *sql.DB, meta map[string]string) error {
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	slices.SortFunc(s.rows, func(a, b row) int { return int(a.id - b.id) })
	dict := dictionary(s.rows)
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	put := `INSERT INTO meta VALUES (?, ?)`
	if _, err := tx.Exec(put, "format", Format); err != nil {
		return err
	}
	if _, err := tx.Exec(put, "dictionary", dict); err != nil {
		return err
	}
	names := make([]string, 0, len(meta))
	for k := range meta {
		names = append(names, k)
	}
	slices.Sort(names)
	for _, k := range names {
		if _, err := tx.Exec(put, k, meta[k]); err != nil {
			return err
		}
	}
	if err := s.articles(tx, dict); err != nil {
		return err
	}
	if err := s.allForms(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, err = db.Exec("VACUUM")
	return err
}

func (s *Store) articles(tx *sql.Tx, dict []byte) error {
	in, err := tx.Prepare(`INSERT INTO article VALUES (?, ?, ?)`)
	if err != nil {
		return err
	}
	defer in.Close()
	var b bytes.Buffer
	z, err := zlib.NewWriterLevelDict(&b, zlib.BestCompression, dict)
	if err != nil {
		return err
	}
	for _, r := range s.rows {
		b.Reset()
		z.Reset(&b)
		if _, err := z.Write(r.json); err != nil {
			return err
		}
		if err := z.Close(); err != nil {
			return err
		}
		if _, err := in.Exec(r.id, r.lemma, b.Bytes()); err != nil {
			return fmt.Errorf("article %d: %w", r.id, err)
		}
	}
	return nil
}

func (s *Store) allForms(tx *sql.Tx) error {
	in, err := tx.Prepare(`INSERT INTO form VALUES (?, ?, ?)`)
	if err != nil {
		return err
	}
	defer in.Close()
	all := make([]form, 0, len(s.forms))
	for f := range s.forms {
		// A headword is one, also where a table has it again.
		if f.kind == Inflected &&
			s.forms[form{f.key, Headword, f.id}] {
			continue
		}
		all = append(all, f)
	}
	slices.SortFunc(all, func(a, b form) int {
		if c := strings.Compare(a.key, b.key); c != 0 {
			return c
		}
		if a.kind != b.kind {
			return a.kind - b.kind
		}
		return int(a.id - b.id)
	})
	for _, f := range all {
		if _, err := in.Exec(f.key, f.kind, f.id); err != nil {
			return fmt.Errorf("form %q: %w", f.key, err)
		}
	}
	return nil
}

// Zlib looks 32 kB back, so more than that is of no use.
const (
	dictSize = 32 << 10
	piece    = 256
)

// dictionary is the starts of articles from all over the book. With it a
// short article does not have to spell out what every article has.
func dictionary(rows []row) []byte {
	var out []byte
	step := max(1, len(rows)*piece/dictSize)
	for i := 0; i < len(rows) && len(out) < dictSize; i += step {
		j := rows[i].json
		out = append(out, j[:min(piece, len(j))]...)
	}
	return out[:min(dictSize, len(out))]
}
