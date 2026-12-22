package article

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"aasen/internal/bok"
)

func TestCleanURL(t *testing.T) {
	const a = "https://avisa.example"
	for in, want := range map[string]string{
		"avisa.example/a?utm_source=x&b=1#c": a + "/a?b=1",
		" https://Avisa.example/a/ ":         a + "/a/",
		"ftp://avisa.example/a":              "",
		"javascript:alert(1)":                "",
		"http://localhost/a":                 "",
		"https://a:b@avisa.example":          "",
		"":                                   "",
	} {
		got := ""
		if u, err := CleanURL(in); err == nil {
			got = u.String()
		}
		if got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestOpenWebOnly(t *testing.T) {
	for a, want := range map[string]bool{
		"93.184.216.34": true, "2606:4700::1111": true,
		"127.0.0.1": false, "10.0.0.1": false, "192.168.1.1": false,
		"169.254.169.254": false, "100.100.1.1": false,
		"::1": false, "::ffff:127.0.0.1": false, "fd7a::1": false,
		"0.0.0.0": false, "64:ff9b::7f00:1": false,
	} {
		if got := onOpenWeb(netip.MustParseAddr(a)); got != want {
			t.Errorf("%s: %v, want %v", a, got, want)
		}
	}
}

// The real client refuses this machine, where the test paper is.
func TestClientStaysOut(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	res, err := newClient().Get(srv.URL)
	if err == nil {
		res.Body.Close()
		t.Error("reached a private address")
	}
}

func TestDayInFeed(t *testing.T) {
	atom := `<feed xmlns="http://www.w3.org/2005/Atom"><entry>` +
		`<link href="http://www.avisa.example/sak/1/"/>` +
		`<published>2023-10-07T10:00:00-04:00</published>` +
		`<updated>2024-01-11T00:00:00Z</updated></entry></feed>`
	rss := `<rss><channel><item><link>https://avisa.example/sak/1` +
		`</link><pubDate>Sat, 07 Oct 2023 10:00:00 +0000</pubDate>` +
		`</item></channel></rss>`
	for _, f := range []string{atom, rss} {
		if got := dayInFeed([]byte(f), here); got != "2023-10-07" {
			t.Errorf("got %q", got)
		}
	}
}

// testStore talks to a paper on this machine under a made-up name.
func testStore(t *testing.T, paper http.HandlerFunc) *Store {
	t.Helper()
	srv := httptest.NewServer(paper)
	t.Cleanup(srv.Close)
	s := Open(t.TempDir())
	to, _ := url.Parse(srv.URL)
	s.client = &http.Client{Transport: &http.Transport{
		Proxy: http.ProxyURL(to)}}
	return s
}

func pictureOf(width int) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, width, 300)))
	return b.Bytes()
}

const lockedPart = `"wordCount":2000,"isAccessibleForFree":false`

const boat = `<figure><img src="/a.png">` +
	`<figcaption>Ein båt</figcaption></figure>`

func TestSaveIsFrozen(t *testing.T) {
	opening := page(ld(lockedPart), boat+prose(300))
	whole := page(ld(lockedPart), `<p>Eit nytt avsnitt framfor.</p>`+
		boat+prose(2000))
	text := opening
	s := testStore(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/a.png" {
			w.Write(pictureOf(400))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, text)
	})
	ctx, addr := context.Background(), "http://avisa.example/sak/1"
	e, isNew, err := s.Save(ctx, addr, "")
	if err != nil || !isNew || e.Extent() != Opening {
		t.Fatalf("%v %v %+v", err, isNew, e)
	}
	b := e.Blocks()[0]
	if p := b.Picture; b.Id != "a1.b1" || p == nil ||
		p.Src != "1.png" || p.Width != 400 {
		t.Fatalf("picture: %+v", b)
	}
	file, ok := s.Picture(e.Id(), b.Picture.Src)
	if _, err := os.Stat(file); !ok || err != nil {
		t.Errorf("no picture: %v", err)
	}
	if _, ok := s.Picture(e.Id(), "../book.json"); ok {
		t.Error("a path out of the folder")
	}

	// The site changes its text: the copy stays.
	text = page("", `<p>Noko heilt anna.</p>`+prose(900))
	again, isNew, err := s.Save(ctx, addr+"?utm_source=x", "")
	if err != nil || isNew || again.Model != e.Model {
		t.Errorf("saved again: %v %v", err, isNew)
	}

	// From where the reader is logged in the rest comes. The state
	// holds, and so do the ids of the blocks that were there; the
	// opening is kept beside it.
	s.Update(e.Id(), func(st *State) {
		*st = State{Status: Read, Author: "Kari Vik"}
	})
	full, isNew, err := s.Save(ctx, addr, whole)
	if err != nil || !isNew || full.Extent() != Whole {
		t.Fatalf("the whole one: %v %v %+v", err, isNew, full)
	}
	if full.State != (State{Status: Read, Author: "Kari Vik"}) ||
		full.Byline() != "Kari Vik" || e.Byline() != "" {
		t.Errorf("state: %+v", full.State)
	}
	if b := full.Blocks()[1]; b.Slag != bok.Figure || b.Id != "a1.b1" {
		t.Errorf("the picture changed its id: %+v", b)
	}
	texts := map[string]string{}
	for _, b := range full.Blocks() {
		texts[b.Id] = b.Tekst()
	}
	for _, b := range e.Blocks() {
		if texts[b.Id] != b.Tekst() {
			t.Errorf("%s is not the same block any more", b.Id)
		}
	}
	old, _ := filepath.Glob(filepath.Join(s.dir, ".old-*"))
	if len(old) != 1 {
		t.Errorf("openings kept: %v", old)
	}

	// Everything is there after a restart, and nothing half done.
	s2 := Open(s.dir)
	got, ok := s2.Get(e.Id())
	if !ok || s2.Len() != 1 {
		t.Fatalf("after a restart: %v, %d there", ok, s2.Len())
	}
	if got.State != full.State || got.Meta != full.Meta ||
		!reflect.DeepEqual(got.Model, full.Model) {
		t.Errorf("after a restart:\n%+v\n%+v", got, full)
	}
}

func TestSaveFails(t *testing.T) {
	s := testStore(t, http.NotFound)
	_, _, err := s.Save(context.Background(),
		"http://avisa.example/x", "")
	if err == nil || s.Len() != 0 {
		t.Errorf("err %v, %d saved", err, s.Len())
	}
	left, _ := os.ReadDir(s.dir)
	if len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func wordBlock(id string, n int) *bok.Blokk {
	return &bok.Blokk{Id: id, Slag: bok.Avsnitt,
		Bitar: []bok.Bit{{T: strings.Repeat("ord ", n)}}}
}

func TestMinutes(t *testing.T) {
	for w, want := range map[int]int{10: 1, 2404: 11, 660: 3} {
		if got := Minutes(w); got != want {
			t.Errorf("%d words: %d min, want %d", w, got, want)
		}
	}
	blocks := []*bok.Blokk{wordBlock("a1.b1", 440),
		wordBlock("a1.b2", 220)}
	e := Entry{Meta: Meta{Words: 660}, Model: &bok.Bok{
		Delar: []bok.Del{{Blokker: blocks}}}}
	for id, want := range map[string]int{"": 0, "a1.b1": 0,
		"a1.b2": 1, "a1.b9": 0} {
		if got := e.MinutesLeft(id); got != want {
			t.Errorf("from %q: %d left, want %d", id, got, want)
		}
	}
}
