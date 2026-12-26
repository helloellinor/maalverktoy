package main

// The dictionary files the phone reads without a network (cmd/tolkuib).
// They are the same for everyone, and have nothing in them of what
// anybody reads.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

// dictionaryFiles are ordbok-nn.db and the others in dir.
type dictionaryFiles struct {
	dir string
	mu  sync.Mutex
	sum map[string]dictionarySum
}

// dictionarySum is the SHA-256 of a file, for as long as it is the same.
type dictionarySum struct {
	size int64
	made time.Time
	hex  string
}

// newDictionaryFiles is nil when dir is empty: there are none.
func newDictionaryFiles(dir string) *dictionaryFiles {
	if dir == "" {
		return nil
	}
	return &dictionaryFiles{dir: dir, sum: map[string]dictionarySum{}}
}

var reDictionary = regexp.MustCompile(`^[a-z]{2,3}$`)

// open gives the file and its sum. A new file takes the place of the old
// one whole, so what is open here stays the same to the end.
func (d *dictionaryFiles) open(lang string) (*os.File, dictionarySum,
	error) {
	if d == nil || !reDictionary.MatchString(lang) {
		return nil, dictionarySum{}, fs.ErrNotExist
	}
	f, err := os.Open(filepath.Join(d.dir, "ordbok-"+lang+".db"))
	if err != nil {
		return nil, dictionarySum{}, err
	}
	s, err := d.summed(lang, f)
	if err != nil {
		f.Close()
		return nil, s, err
	}
	return f, s, nil
}

func (d *dictionaryFiles) summed(lang string, f *os.File) (dictionarySum,
	error) {
	i, err := f.Stat()
	if err != nil {
		return dictionarySum{}, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.sum[lang]
	if s.hex != "" && s.size == i.Size() && s.made.Equal(i.ModTime()) {
		return s, nil
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return s, err
	}
	s = dictionarySum{i.Size(), i.ModTime(),
		hex.EncodeToString(h.Sum(nil))}
	d.sum[lang] = s
	return s, nil
}

// sendDictionary sends a whole file, or the rest of one. The ETag is the
// SHA-256 of all of it, so the phone can see that it came whole.
func (b *Bibliotek) sendDictionary(w http.ResponseWriter,
	r *http.Request) {
	lang := r.PathValue("lang")
	f, s, err := b.dictionaries.open(lang)
	if errors.Is(err, fs.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("dictionary %s: %v", lang, err)
		http.Error(w, "no dictionary", http.StatusInternalServerError)
		return
	}
	defer f.Close()
	w.Header().Set("ETag", `"`+s.hex+`"`)
	w.Header().Set("Content-Type", "application/vnd.sqlite3")
	http.ServeContent(w, r, "", time.Time{}, f)
}
