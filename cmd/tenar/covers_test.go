package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// savedCovers are the files in covers/.
func savedCovers(t *testing.T, cards string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(cards, "covers", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// A cover is made once. After a restart it comes from disk, a damaged one
// is made again, and a new file gives a new address.
func TestSavedCovers(t *testing.T) {
	books, cards := t.TempDir(), t.TempDir()
	path := filepath.Join(books, "raud.epub")
	skrivCoverbok(t, path)
	start := func() (*katalog, *oversyn) {
		k := opnaKatalog(books, cards)
		k.makeCovers()
		return k, k.syn("raud")
	}
	_, o := start()
	files := savedCovers(t, cards)
	if len(files) != 1 {
		t.Fatalf("saved: %q", files)
	}
	info, err := os.Stat(files[0])
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("a private book, and %v, %v", info.Mode(), err)
	}
	whole, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}

	mine := &thumb{[]byte("from disk"), "image/jpeg"}
	if err := writeCover(files[0], mine); err != nil {
		t.Fatal(err)
	}
	k, same := start()
	got, err := k.thumb(k.etter["raud"], same)
	if err != nil || string(got.raatt) != "from disk" {
		t.Errorf("made again: %v", err)
	}
	if same.coverKey() != o.coverKey() {
		t.Error("a new address after a restart")
	}

	for name, bad := range map[string][]byte{"cut off": whole[:len(whole)-9],
		"empty": nil, "no head": []byte("x")} {
		if err := os.WriteFile(files[0], bad, 0o600); err != nil {
			t.Fatal(err)
		}
		start()
		now, _ := os.ReadFile(files[0])
		if string(now) != string(whole) {
			t.Errorf("%s: not made again", name)
		}
	}

	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	if _, now := start(); now.coverKey() == o.coverKey() {
		t.Error("a new file, and the old address")
	}
	if now := savedCovers(t, cards); len(now) != 1 || now[0] == files[0] {
		t.Errorf("the old one is left: %q", now)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	opnaKatalog(books, cards).makeCovers()
	if now := savedCovers(t, cards); len(now) != 0 {
		t.Errorf("the book is gone: %q", now)
	}
}

// A stop in the middle of a write leaves a file with no end. The next
// start drops it, but not one that is being written now.
func TestUnfinishedCovers(t *testing.T) {
	cards := t.TempDir()
	dir := filepath.Join(cards, "covers")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old, now := filepath.Join(dir, ".new-1"), filepath.Join(dir, ".new-2")
	for _, f := range []string{old, now} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(old, before, before); err != nil {
		t.Fatal(err)
	}
	opnaKatalog(t.TempDir(), cards).makeCovers()
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != ".new-2" {
		t.Errorf("left: %v, %v", files, err)
	}
}

// Only the address with the right fingerprint may be kept for a year.
func TestCoverCaching(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	books := t.TempDir()
	skrivCoverbok(t, filepath.Join(books, "raud.epub"))
	k := opnaKatalog(books, "")
	x.b.egne.bøker, x.b.egne.etter = k.bøker, k.etter
	x.b.egne.nr.Add(1)
	o := k.syn("raud")

	page := x.do("GET", "/?vis=covers", owner, "").Body.String()
	if !strings.Contains(page, o.coverLink(coverThumb)+`"`) {
		t.Errorf("the shelf has no %s", o.coverLink(coverThumb))
	}
	for path, year := range map[string]bool{
		o.coverLink(coverThumb): true, o.coverLink(coverFront): true,
		"/bok/raud/thumb": false, "/bok/raud/thumb?v=15": false} {
		w := x.do("GET", path, owner, "")
		x.want(w, 200)
		c := w.Header().Get("Cache-Control")
		if !strings.HasPrefix(c, "private, ") ||
			strings.Contains(c, "immutable") != year {
			t.Errorf("%s: %q", path, c)
		}
	}

	// The covers are the owner's, like the books.
	friend := x.in(friendID, "Kari", false)
	for _, path := range []string{o.coverLink(coverThumb),
		o.coverLink(coverFront)} {
		x.want(x.do("GET", path, friend, ""), 404)
		for _, who := range []string{"", "false"} {
			w := x.do("GET", path, who, "")
			if w.Code == 200 || strings.Contains(
				w.Header().Get("Cache-Control"), "immutable") {
				t.Errorf("%s for a stranger: %d", path, w.Code)
			}
		}
	}
}
