package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/url"
	"strings"
	"testing"
)

const (
	setRead   = `"type":"read.set","book":"eiga"`
	clearRead = `"type":"read.clear","book":"eiga"`
	button    = `data-read-book="`
)

// inLibrary is the mark and the rev of the book «eiga».
func (x rig) inLibrary(auth []string) (read, rev string) {
	x.t.Helper()
	var list []libraryBook
	w := x.do("GET", "/api/v1/library", "", "", auth...)
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		x.t.Fatal(err)
	}
	for _, p := range list {
		if p.Id == "eiga" {
			read, rev = p.Read, p.Rev
		} else if p.Read != "" {
			x.t.Errorf("%s is marked", p.Id)
		}
	}
	return read, rev
}

// A mark is in the list, and goes again. It changes neither rev nor
// book.json, or the phone would fetch the whole book again.
func TestReadInTheLibrary(t *testing.T) {
	x := newRig(t)
	x.in(ownerID, "Eigar", true)
	auth := x.phone(ownerID)
	send := func(l string, status int) {
		t.Helper()
		x.want(x.do("POST", "/api/v1/log", "", events(l), auth...),
			status)
	}
	none, rev := x.inLibrary(auth)
	if none != "" || rev == "" {
		t.Fatalf("read %q, rev %q", none, rev)
	}
	send(line("phone", 1, setRead), 200)
	read, after := x.inLibrary(auth)
	if read != "2026-12-21T08:14:03+01:00" || after != rev {
		t.Errorf("read %q, rev %s, was %s", read, after, rev)
	}

	w := x.do("GET", "/api/v1/books/eiga.zip", "", "", auth...)
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()),
		int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("book.json")
	if err != nil {
		t.Fatal(err)
	}
	head, _ := io.ReadAll(f)
	if strings.Contains(string(head), `"read"`) {
		t.Errorf("in book.json: %s", head)
	}

	send(line("phone", 2, clearRead), 200)
	if read, after := x.inLibrary(auth); read != "" || after != rev {
		t.Errorf("unmarked: read %q, rev %s", read, after)
	}
	send(line("phone", 3, `"type":"read.set"`), 400)
}

// The pages show the mark, and never when it was made. The button is on
// the title page and after the last page.
func TestReadOnThePages(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	x.want(x.do("POST", "/api/v1/log", "",
		events(line("phone", 1, setRead)), x.phone(ownerID)...), 200)
	x.b.verk.SisteP = "9"
	page := func(path, cookie string) string {
		t.Helper()
		w := x.do("GET", path, cookie, "")
		x.want(w, 200)
		s := w.Body.String()
		if strings.Contains(s, "2026-12-21") {
			t.Errorf("%s shows when it was marked", path)
		}
		return s
	}
	pressed := button + `eiga" aria-pressed="true"`
	for path, want := range map[string]string{
		"/?vis=hylle": " is-read", "/?vis=covers": " is-read",
		"/?vis=liste": `class="rad is-read"`,
		"/bok/eiga":   pressed, "/bok/eiga/1": pressed,
		"/del/3": button + `grammatik" aria-pressed="false"`,
	} {
		if !strings.Contains(page(path, owner), want) {
			t.Errorf("%s has no %s", path, want)
		}
	}
	// The grammar has no title page: there it is in the contents.
	for path, n := range map[string]int{"/del/1": 1, "/del/3": 2} {
		if got := strings.Count(page(path, owner), button); got != n {
			t.Errorf("%s has %d buttons, want %d", path, got, n)
		}
	}
	s := page("/", friend)
	if !strings.Contains(s, "data-editions") ||
		strings.Contains(s, "is-read") {
		t.Error("the friend sees the owner's mark, or no books")
	}
}

// A work is read when one edition is, and the page knows which.
func TestReadEditions(t *testing.T) {
	a, b := &hyllebok{Id: "ein"}, &hyllebok{Id: "to å"}
	work := &hyllebok{Id: "ein", Utgaavor: []*hyllebok{a, b}}
	m := readMarks{"to å": {}}
	got := m.of(work)
	if got.Editions != "ein to%20%C3%A5" ||
		got.Marked != "to%20%C3%A5" {
		t.Errorf("%+v", got)
	}
	if s, _ := url.PathUnescape(got.Marked); s != "to å" {
		t.Error(s)
	}
	one := m.edition(a)
	if one.Marked != "" || one.Editions != "ein" {
		t.Errorf("%+v", one)
	}
}
