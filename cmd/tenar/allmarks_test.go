package main

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"aasen/internal/bok"
)

func TestQuotes(t *testing.T) { runNode(t, "testdata/quotes_test.mjs") }

// markAt is an event on a mark, some hours after the first one.
func markAt(seq, hours int, rest string) string {
	t := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC).
		Add(time.Duration(hours) * time.Hour)
	return fmt.Sprintf(`{"dev":"w-1a","seq":%d,"t":%q,%s}`, seq,
		t.Format(time.RFC3339), rest)
}

func setMark(id, book, text string) string {
	return fmt.Sprintf(`"type":"mark.set","mark":%q,"book":%q,`+
		`"block":"a1.b1","to":%d,"n":2,"text":%q`, id, book,
		bok.Lengd(text), text)
}

func TestAllMarks(t *testing.T) {
	x := newRig(t)
	x.b.modell = modellar{"eiga": &bok.Bok{Id: "eiga", Maal: "nn",
		Delar: []bok.Del{{Id: "a1", Tittel: "Ein", Blokker: []*bok.Blokk{
			{Slag: bok.Avsnitt, Id: "a1.b1",
				Bitar: []bok.Bit{{T: "Katten søv no."}}}}}}}}
	owner := x.in(ownerID, "Eigar", true)
	if s := x.do("GET", "/", owner, "").Body.String(); strings.Contains(s,
		`href="/bibliotek/marks"`) {
		t.Error("a way to the marks when there are none")
	}
	s := x.do("GET", "/marks", owner, "").Body.String()
	if !strings.Contains(s, "Ingen merke enno") {
		t.Errorf("no marks: %s", s)
	}
	x.want(x.do("POST", "/api/v1/log", owner, events(
		markAt(1, 0, setMark("m-1", "eiga", "Katten")),
		markAt(2, 1, `"type":"note.set","mark":"m-1",`+
			`"text":"ho <b>søv</b>"`),
		markAt(3, 24, setMark("m-2", "borte", "Vekke")),
		// A change does not move a mark to another day.
		markAt(4, 48, setMark("m-1", "eiga", "Katten søv")))), 200)

	if s := x.do("GET", "/", owner, "").Body.String(); !strings.Contains(s,
		`href="/bibliotek/marks"`) {
		t.Error("no way to the marks")
	}
	w := x.do("GET", "/marks?view=books", owner, "")
	x.want(w, 200)
	s = w.Body.String()
	for _, want := range []string{">Katten søv</span>", `data-id="m-1"`,
		`#a1.b1"`, "ho &lt;b&gt;søv&lt;/b&gt;", "Oppdikta bok",
		goneBook, ">Vekke</span>"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in %s", want, s)
		}
	}
	if strings.Index(s, ">Vekke<") < strings.Index(s, ">Katten søv<") {
		t.Error("a book that is gone comes first")
	}

	s = x.do("GET", "/marks?view=days", owner, "").Body.String()
	first, last := strings.Index(s, "21. desember"),
		strings.Index(s, "20. desember")
	if first < 0 || last < first || strings.Contains(s, "22. desember") {
		t.Errorf("days: %s", s)
	}
	x.want(x.do("GET", "/marks", "", ""), 401)
}

var (
	reKindGroup = regexp.MustCompile(
		`(?s)<section class="group" data-kind="(\w+)">(.*?)</section>`)
	reKindRow = regexp.MustCompile(
		`(?s)data-id="([^"]+)" data-n="(\d)".*?</li>`)
	reAct = regexp.MustCompile(
		`(?s)class="knapp act".*?(?: data-set="([^"]*)" data-to="(\w+)"` +
			`( data-done)?)?>([^<]+)</button>`)
)

// kindList is the first view as «kind: mark line button …».
func kindList(s string) string {
	var out []string
	for _, g := range reKindGroup.FindAllStringSubmatch(s, -1) {
		line := g[1] + ":"
		for _, r := range reKindRow.FindAllStringSubmatch(g[2], -1) {
			line += " " + r[1] + " " + r[2]
			if a := reAct.FindStringSubmatch(r[0]); a != nil {
				line += " " + a[4]
			}
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// Each kind has its place, and what was marked before there were kinds
// stays by itself until the reader moves it.
func TestMarksByKind(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	seq := 0
	send := func(rest string) {
		t.Helper()
		seq++
		x.want(x.do("POST", "/api/v1/log", owner,
			events(markAt(seq, seq, rest))), 200)
	}
	set := func(id string, n int, more string) {
		t.Helper()
		send(fmt.Sprintf(`"type":"mark.set","mark":%q,"book":"borte",`+
			`"part":"a1","block":"a1.b1","from":2,"to":8,"text":"Katten"`+
			`,"n":%d%s`, id, n, more))
	}
	want := func(when, list string) string {
		t.Helper()
		s := x.do("GET", "/marks", owner, "").Body.String()
		if got := kindList(s); got != list {
			t.Errorf("%s:\n%s\nwant\n%s", when, got, list)
		}
		return s
	}
	set("m-old", 1, "")
	send(`"type":"note.set","mark":"m-old","text":"gamal note"`)
	set("m-red", 2, "")
	set("m-t", 2, `,"kind":"typo"`)
	set("m-v", 3, `,"kind":"vocabulary"`)
	set("m-u", 4, `,"kind":"unclear"`)
	set("m-q", 1, `,"kind":"quote"`)
	send(`"type":"bookmark.set","book":"borte","block":"a1.b1",` +
		`"text":"Katten"`)
	old := "\nnone: m-old 1 Legg i Sitat m-red 2 Legg i Stavefeil"
	book := "\nbookmark: bookmark:borte:a1.b1:0 0"
	s := want("all", "quote: m-q 1 Del\nunclear: m-u 4 Skjønar\n"+
		"vocabulary: m-v 3\ntypo: m-t 2 Retta"+old+book)
	for _, w := range []string{"gamal note", ">Frå før<", ">Ordskatt<",
		">Uklårt<"} {
		if !strings.Contains(s, w) {
			t.Errorf("no %q", w)
		}
	}

	// The buttons write the mark as it was in the log, with one change.
	for _, r := range reKindRow.FindAllStringSubmatch(s, -1) {
		a := reAct.FindStringSubmatch(r[0])
		if a == nil || a[1] == "" {
			continue
		}
		more := `,"kind":"` + a[2] + `"`
		if a[3] != "" {
			more += `,"done":true`
		}
		if r[1] != "m-red" {
			send(strings.Trim(html.UnescapeString(a[1]), "{}") + more)
		}
	}
	want("pressed", "quote: m-old 1 Del m-q 1 Del\nvocabulary: m-v 3"+
		"\nnone: m-red 2 Legg i Stavefeil"+book)
	b := x.do("GET", "/marks?view=books", owner, "").Body.String()
	for _, w := range []string{`"m-t"`, `"m-u"`, "gamal note"} {
		if !strings.Contains(b, w) {
			t.Errorf("no %s by book", w)
		}
	}
	// The phone changes marks without telling the kind.
	set("m-t", 2, "") // done with, and the same line: still off the list
	set("m-q", 2, "")
	set("m-u", 1, "") // done with, and a new line: on a list again
	set("m-red", 4, "")
	want("the phone", "quote: m-old 1 Del m-u 1 Del\nvocabulary: m-v 3"+
		"\ntypo: m-q 2 Retta\nnone: m-red 4 Legg i Uklårt"+book)
}

func TestDayName(t *testing.T) {
	now := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	for want, back := range map[string]int{"I dag": 0, "I går": 1,
		"30. desember 2025": 2} {
		if got := dayName(now.AddDate(0, 0, -back), now); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	if got := dayName(now.AddDate(0, 3, 0), now); got != "1. april" {
		t.Error(got)
	}
}

func TestNumberAt(t *testing.T) {
	run := func(page int, s string) bok.Bit { return bok.Bit{Side: page, T: s} }
	para := func(nr string, r ...bok.Bit) *bok.Blokk {
		return &bok.Blokk{Slag: bok.Avsnitt, Nr: nr, Bitar: r}
	}
	paged := &bok.Del{Blokker: []*bok.Blokk{para("", run(0, "abc"),
		run(8, "def")), para("", run(0, "ghi"))}}
	stanza := &bok.Del{Blokker: []*bok.Blokk{{Slag: bok.Yverskrift,
		Nivaa: 4, Bitar: []bok.Bit{{T: "7"}}}, para("", run(0, "x"))}}
	law := &bok.Del{Blokker: []*bok.Blokk{para("§ 112.", run(0, "a")),
		para("", run(0, "b"))}}
	none := &bok.Del{Blokker: []*bok.Blokk{para("", run(0, "a"))}}
	for _, c := range []struct {
		d         *bok.Del
		block, at int
		want      string
	}{{paged, 0, 1, "s. 7"}, {paged, 0, 3, "s. 8"}, {paged, 1, 0, "s. 8"},
		{stanza, 1, 0, "strofe 7"}, {law, 1, 0, "§ 112"},
		{none, 0, 0, ""}} {
		if got := numberAt(c.d, c.block, c.at); got != c.want {
			t.Errorf("block %d at %d: %q, want %q", c.block, c.at,
				got, c.want)
		}
	}
}

// makePage makes a page of the marks, and gives its path and id.
func makePage(x rig, cookie, body string) listedExcerpt {
	x.t.Helper()
	w := x.do("POST", "/api/v1/excerpts", cookie, body)
	x.want(w, 201)
	var l listedExcerpt
	if err := json.Unmarshal(w.Body.Bytes(), &l); err != nil {
		x.t.Fatal(err)
	}
	return l
}

func TestExcerptPage(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	x.want(x.do("POST", "/api/v1/log", owner, events(
		markAt(1, 0, setMark("m-1", "eiga", "Katten søv")),
		markAt(2, 1, `"type":"note.set","mark":"m-1",`+
			`"text":"løynd tanke"`),
		markAt(3, 2, setMark("m-long", "eiga",
			strings.Repeat("ab ", 999)+"ab")))), 200)

	l := makePage(x, owner, `{"marks":["m-1"]}`)
	if l.Path == "" || l.First != "Katten søv" {
		t.Errorf("made: %+v", l)
	}
	w := x.do("GET", l.Path, "", "") // nobody is signed in
	x.want(w, 200)
	s := w.Body.String()
	for _, want := range []string{"«Katten søv»", "Oppdikta bok",
		"noindex"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in %s", want, s)
		}
	}
	for _, not := range []string{"eiga", "løynd", "<script", "<a ",
		"m-1", "a1.b1", ownerID, "Eigar"} {
		if strings.Contains(s, not) {
			t.Errorf("tells %q: %s", not, s)
		}
	}
	h := w.Header()
	if h.Get("Cache-Control") != "no-store" || h.Get("Set-Cookie") != "" ||
		!strings.Contains(h.Get("X-Robots-Tag"), "noindex") ||
		!strings.HasPrefix(h.Get("Content-Security-Policy"),
			"default-src 'none'") {
		t.Errorf("headers: %v", h)
	}

	noted := makePage(x, owner, `{"marks":["m-1"],"notes":true}`)
	if s := x.do("GET", noted.Path, "", "").Body.String(); !strings.Contains(
		s, "løynd tanke") {
		t.Error("the note that was chosen is not there")
	}

	// The files do not tell the addresses.
	files, _ := filepath.Glob(filepath.Join(x.cards, "excerpts", "*"))
	if len(files) != 2 {
		t.Fatal(files)
	}
	for _, f := range files {
		data, _ := os.ReadFile(f)
		st, _ := os.Stat(f)
		token := strings.TrimPrefix(l.Path, excerptPath)
		if strings.Contains(f+string(data), token) ||
			st.Mode().Perm() != 0o600 {
			t.Errorf("%s %v", f, st.Mode())
		}
	}

	// A friend has a list of their own, and no hand on the owner's.
	list := func(cookie string) string {
		return x.do("GET", "/api/v1/excerpts", cookie, "").Body.String()
	}
	if s := list(friend); strings.TrimSpace(s) != "[]" {
		t.Errorf("the friend sees %s", s)
	}
	if s := list(owner); !strings.Contains(s, l.Id) ||
		strings.Contains(s, `"path"`) {
		t.Errorf("the owner sees %s", s)
	}
	x.want(x.do("DELETE", "/api/v1/excerpts/"+l.Id, friend, ""), 404)
	x.want(x.do("POST", "/api/v1/excerpts", friend, `{"marks":["m-1"]}`),
		404)
	x.want(x.do("GET", l.Path, "", ""), 200)

	x.want(x.do("DELETE", "/api/v1/excerpts/"+l.Id, owner, ""), 204)
	w = x.do("GET", l.Path, "", "")
	x.want(w, 404)
	if strings.Contains(w.Body.String(), "Katten") ||
		!strings.Contains(w.Body.String(), "teken attende") {
		t.Errorf("taken back: %s", w.Body)
	}
	x.want(x.do("DELETE", "/api/v1/excerpts/"+l.Id, owner, ""), 404)
	x.want(x.do("GET", noted.Path, "", ""), 200)

	// A friend's own page opens for all too.
	x.want(x.do("POST", "/api/v1/log", friend, events(
		markAt(1, 0, setMark("m-9", "eiga", "Katten")))), 200)
	mine := makePage(x, friend, `{"marks":["m-9"]}`)
	x.want(x.do("GET", mine.Path, "", ""), 200)
	// It stays when the friend is removed, and the owner can close it.
	x.want(x.do("POST", "/readers/remove", owner, "account="+friendID), 303)
	x.want(x.do("GET", "/api/v1/excerpts", friend, ""), 401)
	x.want(x.do("GET", mine.Path, "", ""), 200)
	var all []listedExcerpt
	if err := json.Unmarshal([]byte(list(owner)), &all); err != nil {
		t.Fatal(err)
	}
	by := map[string]string{}
	for _, l := range all {
		by[l.Id] = l.By
	}
	if len(all) != 2 || by[mine.Id] != "Kari" || by[noted.Id] != "" {
		t.Errorf("the owner sees %+v", all)
	}
	if s := x.do("GET", mine.Path, "", "").Body.String(); strings.Contains(
		s, "Kari") {
		t.Error("the page tells who made it")
	}
	x.want(x.do("DELETE", "/api/v1/excerpts/"+mine.Id, owner, ""), 204)
	x.want(x.do("GET", mine.Path, "", ""), 404)

	for body, code := range map[string]int{
		`{"marks":["m-1","m-long"]}`: 413, `{"marks":["m-long"]}`: 201,
		`{"marks":["m-0"]}`: 404, `{"marks":[]}`: 404, `x`: 400} {
		x.want(x.do("POST", "/api/v1/excerpts", owner, body), code)
	}
	x.want(x.do("POST", "/api/v1/excerpts", "", `{"marks":["m-1"]}`), 401)
	x.want(x.do("POST", "/api/v1/excerpts", owner, `{"marks":["m-1"]}`,
		"Origin", "https://evil.example"), 403)
	for _, p := range []string{"x", "..", strings.Repeat("a", 43)} {
		if w := x.do("GET", excerptPath+p, "", ""); w.Code == 200 {
			t.Errorf("%s opens", p)
		}
	}
}

// The page opens at the library's own address too, where all else asks
// for a login.
func TestExcerptAtOwnAddress(t *testing.T) {
	x := newOwnRig(t)
	token, err := x.b.excerpts.add(excerptPage{Reader: accountOwner,
		Quotes: []quote{{Text: "Katten søv"}}})
	if err != nil {
		t.Fatal(err)
	}
	w := x.at("GET", excerptPath+token)
	if w.Code != 200 || !strings.Contains(w.Body.String(),
		"«Katten søv»") || strings.Contains(w.Body.String(),
		"/bibliotek/") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if w := x.at("GET", "/marks"); w.Code == 200 {
		t.Error("the marks are open to all")
	}
}

// Only the account that is said to be the owner's is the owner. A kind of
// account that is not known here sees and closes no more than a friend.
func TestOnlyTheOwnerIsOwner(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	x.want(x.do("POST", "/api/v1/log", owner, events(
		markAt(1, 0, setMark("m-1", "eiga", "Katten søv")))), 200)
	l := makePage(x, owner, `{"marks":["m-1"]}`)

	x.b.reader = friendID // this library is now someone else's
	for _, v := range []struct {
		account string
		owner   bool
	}{{accountFriend, false}, {"guest", false}, {"Owner", false},
		{"", false}, {accountOwner, true}} {
		x.b.account = v.account
		list := x.do("GET", "/api/v1/excerpts", owner, "").Body.String()
		page := x.do("GET", "/marks", owner, "").Body.String()
		if strings.Contains(list, l.Id) != v.owner ||
			strings.Contains(page, "data-owner") != v.owner {
			t.Errorf("account %q: the list is %s", v.account, list)
		}
		code := 404
		if v.owner {
			code = 204
		}
		x.want(x.do("DELETE", "/api/v1/excerpts/"+l.Id, owner, ""), code)
	}
	x.want(x.do("GET", l.Path, "", ""), 404)
}
