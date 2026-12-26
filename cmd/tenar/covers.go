package main

// The covers tenar has cut or shrunk itself, kept on disk. Making one
// takes a tenth of a second, and a shelf has a hundred of them, so they
// are made once and are there after a restart too.
//
// They lie in covers/ beside the cards, never in git, and can be thrown
// away: what is missing is made again.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// coverForm goes up when the same book gives other pictures than before,
// and epub.Versjon has not gone up for it.
const coverForm = 1

const (
	coverThumb = "thumb" // for the shelf
	coverFront = "front" // full size, without the edge around it
)

// coverNew starts the name of a file that is not written to its end yet.
const coverNew = ".new-"

// coverKey is the fingerprint of the covers of a book. It changes with
// the file, with the parser and with the size, so a picture at an address
// with this key in it never changes.
func (o *oversyn) coverKey() string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%d %d\n%s\n%s", coverForm,
		thumbhogd, o.Fili, o.Hovud.Cover.Src))
	return hex.EncodeToString(sum[:8])
}

// coverLink is the address of such a picture.
func (o *oversyn) coverLink(kind string) string {
	return "/bok/" + o.Hovud.Id + "/" + kind + "?v=" + o.coverKey()
}

func (k *katalog) coverDir() string {
	return filepath.Join(k.mappe, "covers")
}

// savedCover is the picture on disk, or a new one from cut, which is then
// saved. The caller holds e.covers.
func (k *katalog) savedCover(o *oversyn, kind string,
	cut func() ([]byte, string, error)) (*thumb, error) {
	path := ""
	if k.mappe != "" && o.Fili != "" {
		path = filepath.Join(k.coverDir(), o.coverKey()+"."+kind)
		if t := readCover(path); t != nil {
			return t, nil
		}
	}
	krympegong <- struct{}{}
	defer func() { <-krympegong }()
	raw, kindOf, err := cut()
	if err != nil {
		return nil, err
	}
	t := &thumb{raw, kindOf}
	if path != "" {
		if err := writeCover(path, t); err != nil {
			log.Printf("covers: %v", err) // it can still be shown
		}
	}
	return t, nil
}

// A saved cover is a line with its type and length, and the picture. The
// length tells a whole file from one that was cut off.
func coverHead(t *thumb) string {
	return fmt.Sprintf("%s %d\n", t.slag, len(t.raatt))
}

func readCover(path string) *thumb {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	head, picture, _ := bytes.Cut(raw, []byte("\n"))
	kind, _, _ := strings.Cut(string(head), " ")
	t := &thumb{picture, kind}
	if len(picture) == 0 || coverHead(t) != string(head)+"\n" {
		return nil
	}
	return t
}

// writeCover writes for this user's eyes only: the books are private.
func writeCover(path string, t *thumb) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), coverNew+"*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // gone already when all went well
	_, err = f.Write(append([]byte(coverHead(t)), t.raatt...))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// thumb is the cover for the shelf. It stays in memory as well.
func (k *katalog) thumb(e *eigaBok, o *oversyn) (*thumb, error) {
	if t := e.thumb.Load(); t != nil {
		return t, nil
	}
	e.covers.Lock()
	defer e.covers.Unlock()
	if t := e.thumb.Load(); t != nil {
		return t, nil
	}
	t, err := k.savedCover(o, coverThumb, e.cutThumb(o))
	if err == nil {
		e.thumb.Store(t)
	}
	return t, err
}

func (k *katalog) front(e *eigaBok, o *oversyn) (*thumb, error) {
	e.covers.Lock()
	defer e.covers.Unlock()
	return k.savedCover(o, coverFront, e.cutFront(o))
}

// makeCovers has every cover ready before anyone asks, one at a time so
// that a reader who does ask gets the other place, and drops those of
// books that are gone or changed.
func (k *katalog) makeCovers() {
	start, made := time.Now(), 0
	keep := map[string]bool{}
	for _, e := range k.bøker {
		o := e.syn.Load()
		if o == nil || o.Hovud.Cover == nil {
			continue
		}
		keep[o.coverKey()] = true
		if _, err := k.thumb(e, o); err != nil {
			log.Printf("covers: %s: %v", e.fil.Id, err)
			continue
		}
		made++
	}
	if k.mappe != "" {
		files, _ := os.ReadDir(k.coverDir())
		for _, f := range files {
			key, kind, _ := strings.Cut(f.Name(), ".")
			if !keep[key] && (kind == coverThumb ||
				kind == coverFront) || unfinished(f) {
				os.Remove(filepath.Join(k.coverDir(), f.Name()))
			}
		}
	}
	log.Printf("%d covers ready, %.1f s", made,
		time.Since(start).Seconds())
}

// unfinished tells if tenar stopped while it wrote this file. A write
// takes no time, so one that is an hour old will never be done.
func unfinished(f os.DirEntry) bool {
	if !strings.HasPrefix(f.Name(), coverNew) {
		return false
	}
	i, err := f.Info()
	return err == nil && time.Since(i.ModTime()) > time.Hour
}

// sendCover sends one of these pictures. The browser may keep it for a
// year when the address has the right key; an old address gets a day.
func sendCover(w http.ResponseWriter, r *http.Request, o *oversyn,
	t *thumb) {
	keep := pictureDay
	if r.URL.Query().Get("v") == o.coverKey() {
		keep = "private, max-age=31536000, immutable"
	}
	sendPicture(w, t.raatt, t.slag, keep)
}
