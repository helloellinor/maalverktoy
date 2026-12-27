package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"aasen/internal/article"
	"aasen/internal/bok"
	"aasen/internal/drill"
)

// Invented text: no real article goes in the repository.
const englishPage = `<html lang="en"><head><title>The Kettle</title>
<meta property="og:site_name" content="Teapot Weekly"></head><body>
<article><h1>The Kettle</h1><p>By Ada Example</p>
<p>The kettle was roiling when the houses woke, and nobody in the
street could say who had put it on the stove that morning.</p>
<p>It had been there for as long as they could remember, and it was
always warm, which is more than can be said for most neighbours.</p>
<p>When the lid finally came off they found a letter, and the letter
said that the tea was for everyone who had the time to sit down.</p>
</article></body></html>`

const kettle = "https://teapot.example/kettle"

// english answers as /wiktionary and as /kjede.
var english = map[string]string{
	"/houses": `{"en":[{"partOfSpeech":"Noun","definitions":[
		{"definition":"plural of <span class=` +
		`'form-of-definition-link'><a>house</a></span>"}]}]}`,
	"/house": `{"en":[{"partOfSpeech":"Noun","definitions":[
		{"definition":"A <a>building</a> to live in."}]}],
		"nb":[{"partOfSpeech":"Noun","definitions":[
		{"definition":"wrong language"}]}]}`,
	"/kjede": `{"kjeder":[{"maal":"norsk","steg":[
		{"maal":"norrønt","ord":"nei"}]},{"maal":"engelsk","steg":[
		{"maal":"gamalengelsk","ord":"hus"}]}]}`,
}

func testReader(t *testing.T) (*Bibliotek, *http.ServeMux) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/wiktionary" {
			path = "/" + r.URL.Query().Get("word")
			if english[path] == "" {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		s, ok := english[path]
		if !ok {
			// and the Norwegian dictionaries are never asked
			t.Errorf("asked for %s", r.URL)
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(s))
	}))
	t.Cleanup(srv.Close)

	b := &Bibliotek{articles: article.Open(t.TempDir()),
		klient: srv.Client(), upphav: srv.URL,
		ordbok: srv.URL,
		minne:  &uppslagsminne{ord: map[string]Ordside{}},
		pakkar: &pakkar{h: map[string]gøymdHovud{}}}
	b.loadOwn(t.TempDir())
	mux := http.NewServeMux()
	show := func(http.ResponseWriter, string, any) {}
	b.articleRoutes(mux, show, "")
	b.kortruter(mux, show)
	b.plassruter(mux)
	b.apiruter(mux)
	return b, mux
}

func post(mux http.Handler, path, body,
	site string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if strings.HasPrefix(body, "{") {
		r.Header.Set("Content-Type", "application/json")
	}
	if site != "" {
		r.Header.Set("Sec-Fetch-Site", site)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

// saveKettle saves the invented article as the Shortcut does.
func saveKettle(t *testing.T, mux http.Handler) savedAnswer {
	t.Helper()
	body, _ := json.Marshal(map[string]string{
		"url": "The Kettle " + kettle, "html": englishPage})
	w := post(mux, "/api/v1/articles", string(body), "")
	var a savedAnswer
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || a.Id == "" {
		t.Fatalf("%d %+v", w.Code, a)
	}
	return a
}

func TestSaveFromOutside(t *testing.T) {
	_, mux := testReader(t)
	a := saveKettle(t, mux)
	if !a.New || a.Title != "The Kettle" ||
		a.Site != "Teapot Weekly" || a.Extent != article.Whole ||
		a.Message != "Lagra: The Kettle · 1 min" {
		t.Errorf("%+v", a)
	}
	if again := saveKettle(t, mux); again.New || again.Id != a.Id {
		t.Errorf("again: %+v", again)
	}
	const empty = `{"url":"https://teapot.example/b",` +
		`"html":"<p>Hi</p>"}`
	for body, want := range map[string]int{
		`{"url":"nothing"}`: http.StatusBadRequest,
		`{"url":`:           http.StatusBadRequest,
		"url=nothing":       http.StatusBadRequest,
		empty:               http.StatusUnprocessableEntity,
	} {
		w := post(mux, "/api/v1/articles", body, "")
		if w.Code != want ||
			!strings.Contains(w.Body.String(), `"message":"`) {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	for _, path := range []string{"/articles", "/articles/" + a.Id,
		"/api/v1/articles"} {
		w := post(mux, path, "status=read", "cross-site")
		if w.Code != http.StatusForbidden {
			t.Errorf("%s from another site: %d", path, w.Code)
		}
	}
}

// pasted is the invented page as a browser copies it: no head, and what
// stands around the article is with it.
const pasted = `<meta charset="utf-8"><span>Shop</span>
<a href="/about">About</a><h1><span>The Pasted Kettle</span></h1>
<p>The kettle was roiling when the houses woke, and nobody in the
street could say who had put it on the stove that morning.</p>
<p>It had been there for as long as they could remember, and it was
always warm, which is more than can be said for most neighbours.</p>
<p>When the lid finally came off they found a letter, and the letter
said that the tea was for everyone who had the time to sit down.</p>`

func TestSavePasted(t *testing.T) {
	b, mux := testReader(t)
	form := url.Values{"url": {kettle}, "html": {pasted}}
	w := post(mux, "/articles", form.Encode(), "same-origin")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	all := b.articles.List(article.Unread)
	if len(all) != 1 || all[0].Title() != "The Pasted Kettle" ||
		all[0].URL() != kettle ||
		!strings.Contains(all[0].Text(), "the tea was for everyone") {
		t.Errorf("%+v", all)
	}
}

type late struct{ error }

func (late) Timeout() bool { return true }

func TestSaveFailure(t *testing.T) {
	const link = "https://www.teapot.example/x"
	status := func(code int, browsers bool) error {
		return fmt.Errorf("get: %w", &article.StatusError{
			Code: code, Browsers: browsers})
	}
	for _, p := range []struct {
		err    error
		text   string
		page   string
		status int
	}{
		{article.ErrAddress, "Dette er inga nettadresse.", "", 400},
		{article.ErrNoText, "Fann ingen artikkel på sida.", link, 422},
		{status(403, true),
			"teapot.example slepper berre inn nettlesarar.",
			link, 502},
		{status(404, false), "teapot.example har inga slik side.",
			"", 502},
		{status(500, false), "teapot.example svara med feil 500.",
			"", 502},
		{late{context.DeadlineExceeded},
			"teapot.example svara ikkje i tide.", "", 502},
		{fmt.Errorf("no route"),
			"Fekk ikkje kontakt med teapot.example.", "", 502},
	} {
		f := saveFailure(link, p.err)
		if f.Message != p.text || f.Page != p.page ||
			f.status != p.status {
			t.Errorf("%v: %+v", p.err, f)
		}
	}
}

func TestChangeArticle(t *testing.T) {
	b, mux := testReader(t)
	id := saveKettle(t, mux).Id
	for _, c := range []struct {
		form string
		code int
	}{
		{"status=read", http.StatusSeeOther},
		{"status=burnt", http.StatusBadRequest},
		{"author=Eva++Example", http.StatusSeeOther},
	} {
		w := post(mux, "/articles/"+id, c.form, "same-origin")
		if w.Code != c.code {
			t.Errorf("%s: %d, want %d", c.form, w.Code, c.code)
		}
	}
	e, _ := b.article(id)
	if e.State.Status != article.Read ||
		e.Byline() != "Eva Example" {
		t.Errorf("%+v", e.State)
	}
	w := post(mux, "/articles/art-0", "status=read", "")
	if w.Code != http.StatusNotFound {
		t.Errorf("unknown article: %d", w.Code)
	}
}

// An English word gets its English lemma, sense and origin, and the
// Norwegian dictionaries are never asked.
func TestEnglishLookup(t *testing.T) {
	b, mux := testReader(t)
	id := saveKettle(t, mux).Id
	kind := b.bokslag(id, "")
	if kind != "en" || !isForeign(kind) {
		t.Fatalf("kind %q", kind)
	}
	s := b.slaaUpp(context.Background(), "houses", id, "")
	if s.Feil != "" || s.Form != "house" || len(s.Kjelder) != 1 {
		t.Fatalf("%+v", s)
	}
	u := s.Kjelder[0].Uppslag
	if len(u) != 1 || u[0].Klassa != "namnord" ||
		u[0].Tydingar[0] != "A building to live in." {
		t.Errorf("entries: %+v", u)
	}
	if len(s.Kjede) != 1 || s.Kjede[0].Ord != "hus" {
		t.Errorf("origin: %+v", s.Kjede)
	}
	steps := s.Plator()[0].Steg // the older word first
	if len(steps) != 2 || steps[0].Ord != "hus" ||
		steps[1].Ord != "house" {
		t.Errorf("steps in the split: %+v", steps)
	}
	up := foreignSoga(s).Upphav
	if len(up) != 1 || up[0].Ord != "house" ||
		len(up[0].Stamme) != 1 || up[0].Stamme[0].Ord != "hus" {
		t.Errorf("origin on the tile: %+v", up)
	}
}

// With login on, the owner's phone token opens the endpoint, and only
// that; no token, or a friend's, does not.
func TestSaveWithPhoneToken(t *testing.T) {
	x := newRig(t)
	_, mux := testReader(t)
	x.g.owner = func(base) http.Handler { return mux }
	x.in(ownerID, "Eigar", true)
	x.in(friendID, "Ven", false)
	body, _ := json.Marshal(map[string]string{
		"url": kettle, "html": englishPage})
	send := func(path, account string) int {
		hdr := []string{"Origin", "",
			"Content-Type", "application/json"}
		if account != "" {
			token, err := x.g.access.newSession(session{
				Account: account, Phone: true})
			if err != nil {
				t.Fatal(err)
			}
			hdr = append(hdr, "Authorization", "Bearer "+token)
		}
		return x.do("POST", path, "", string(body), hdr...).Code
	}
	const api = "/api/v1/articles"
	if c := send(api, ownerID); c != http.StatusOK {
		t.Errorf("the owner's phone: %d", c)
	}
	if c := send("/articles", ownerID); c != http.StatusUnauthorized {
		t.Errorf("the page, with a phone token: %d", c)
	}
	if c := send(api, friendID); c != http.StatusNotFound {
		t.Errorf("a friend's phone: %d", c)
	}
	if c := send(api, ""); c != http.StatusForbidden {
		t.Errorf("no token: %d", c)
	}
}

// The list is the owner's: a friend gets no routes to it.
func TestFriendHasNoArticles(t *testing.T) {
	b, mux := testReader(t)
	id := saveKettle(t, mux).Id
	f := b.friendView(t.TempDir())
	if _, ok := f.article(id); ok || f.articles != nil {
		t.Error("a friend sees the owner's articles")
	}
	theirs := http.NewServeMux()
	f.articleRoutes(theirs, nil, "")
	w := post(theirs, "/api/v1/articles", "url="+kettle, "")
	if w.Code != http.StatusNotFound {
		t.Errorf("a friend can save: %d", w.Code)
	}
}

func TestNorwegianIsNotForeign(t *testing.T) {
	for _, kind := range []string{"nn", "nb", "ibsen"} {
		if isForeign(kind) {
			t.Errorf("%s is taken for foreign", kind)
		}
	}
}

func get(mux http.Handler, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	return w
}

// logOf is the reader's log as another device gets it.
func logOf(t *testing.T, mux http.Handler) []drill.Event {
	t.Helper()
	var l struct{ Events []drill.Event }
	w := get(mux, "/api/v1/log")
	if err := json.Unmarshal(w.Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	return l.Events
}

// fromPhone is a sending with one event, a minute from now.
func fromPhone(rest string) string {
	t := time.Now().Add(time.Minute).Format(time.RFC3339)
	return events(fmt.Sprintf(`{"dev":"phone","seq":1,"t":%q,%s}`,
		t, rest))
}

// A card from an article is a card like any other: it and the answer
// are lines in the log.
func TestCardFromArticle(t *testing.T) {
	b, mux := testReader(t)
	id := saveKettle(t, mux).Id
	card := func(book string) int {
		f := url.Values{"slag": {"ord"}, "bok": {book},
			"blokk": {"a1.b1"}, "ord": {"Kettle"},
			"tekst": {"The Kettle was roiling."}}
		return post(mux, "/kort", f.Encode(), "").Code
	}
	if c := card("art-0"); c != http.StatusBadRequest {
		t.Errorf("a card from no article: %d", c)
	}
	if c := card(id); c != http.StatusOK {
		t.Fatalf("a card: %d", c)
	}
	l := logOf(t, mux)
	if len(l) != 1 || l[0].Card != "word:"+id+":kettle" ||
		l[0].Part != "a1" || l[0].Block != "a1.b1" {
		t.Fatalf("log: %+v", l)
	}
	q := b.neste()
	if q.Stad != "The Kettle · Teapot Weekly" || len(q.Val) != 4 {
		t.Errorf("question: %+v", q)
	}
	w := post(mux, "/api/v1/log", fromPhone(
		`"type":"answer","chose":"kettle","card":"`+l[0].Card+`"`),
		"")
	if w.Code != http.StatusOK || b.kort.forfalne() != 0 {
		t.Errorf("answer: %d %s", w.Code, w.Body)
	}
}

// The reading place goes both ways through the log, and the list links
// to it.
func TestPlaceInArticle(t *testing.T) {
	b, mux := testReader(t)
	id := saveKettle(t, mux).Id
	form := url.Values{"bok": {id}, "del": {"0"}, "brok": {"0.4"},
		"merke": {"a1.b2"}, "blokk": {"a1.b2"}, "nr": {"0"}}
	w := post(mux, "/leseplass", form.Encode(), "")
	if w.Code != http.StatusNoContent {
		t.Fatalf("place: %d %s", w.Code, w.Body)
	}
	l := logOf(t, mux)
	if len(l) != 1 || l[0].Type != drill.Place || l[0].Book != id ||
		l[0].Block != "a1.b2" || l[0].Frac != 0.4 {
		t.Fatalf("log: %+v", l)
	}
	link := func() string {
		return b.articleList("").Entries[0].Link
	}
	if got := link(); got != "/articles/"+id+"#a1.b2" {
		t.Errorf("link %s", got)
	}
	// later, on the phone
	w = post(mux, "/api/v1/log", fromPhone(`"type":"place","book":"`+
		id+`","part":"a1","block":"a1.b3","frac":0.9`), "")
	if w.Code != http.StatusOK {
		t.Fatalf("from the phone: %d %s", w.Code, w.Body)
	}
	if got := link(); got != "/articles/"+id+"#a1.b3" {
		t.Errorf("link after the phone: %s", got)
	}
}

// The API and offline reading have the article like any book, and a
// corrected author is a new edition. The archive is left out.
func TestArticleAsBook(t *testing.T) {
	b, mux := testReader(t)
	id := saveKettle(t, mux).Id
	library := func() []bokpost {
		var l []bokpost
		w := get(mux, "/api/v1/library")
		if err := json.Unmarshal(w.Body.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	l := library()
	if len(l) != 1 || l[0].Id != id || l[0].Kind != article.Kind ||
		l[0].Lang != "en" || l[0].Author != "Ada Example" {
		t.Fatalf("library: %+v", l)
	}
	w := get(mux, "/api/v1/books/"+id+".zip")
	raw := w.Body.Bytes()
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("parts/a1.json")
	if err != nil {
		t.Fatal(err)
	}
	var part bok.Del
	err = json.NewDecoder(f).Decode(&part)
	if err != nil || len(part.Blokker) != 3 ||
		part.Blokker[2].Id != "a1.b3" {
		t.Errorf("part: %v %+v", err, part)
	}
	m, err := b.medliste(id)
	if err != nil || len(m.Sidor) != 2 || m.Rev != l[0].Rev ||
		m.Sidor[0] != "/articles/"+id ||
		m.Sidor[1] != "/marks/"+id {
		t.Errorf("offline: %v %+v", err, m)
	}
	post(mux, "/articles/"+id, "author=Eva+Example", "")
	if n := library()[0]; n.Author != "Eva Example" ||
		n.Rev == l[0].Rev {
		t.Errorf("after the correction: %+v", n)
	}
	post(mux, "/articles/"+id, "status=archived", "")
	if n := library(); len(n) != 0 {
		t.Errorf("the archive is in the library: %+v", n)
	}
}

// An article wears the same top bar as a book, and the page is whole.
func TestArticleHasSpine(t *testing.T) {
	b, mux := testReader(t)
	id := saveKettle(t, mux).Id
	mux = http.NewServeMux()
	b.articleRoutes(mux, realPages(t), "")
	w := get(mux, "/articles/"+id)
	page := w.Body.String()
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, page)
	}
	for _, s := range []string{"spine-face", `id="prosent"`, "</html>"} {
		if !strings.Contains(page, s) {
			t.Errorf("the page lacks %s", s)
		}
	}
}
