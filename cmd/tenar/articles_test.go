package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"aasen/internal/article"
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

// english answers as Wiktionary and as /kjede.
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
		s, ok := english[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(s))
	}))
	real := wiktionaryAPI
	wiktionaryAPI = srv.URL + "/"
	t.Cleanup(func() { srv.Close(); wiktionaryAPI = real })

	b := &Bibliotek{articles: article.Open(t.TempDir()),
		klient: srv.Client(), upphav: srv.URL,
		// any call to the Norwegian dictionaries fails the lookup
		ordbok: "http://127.0.0.1:1",
		minne:  &uppslagsminne{ord: map[string]Ordside{}}}
	b.loadOwn(t.TempDir())
	mux := http.NewServeMux()
	b.articleRoutes(mux, func(http.ResponseWriter, string, any) {})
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

func TestChangeArticle(t *testing.T) {
	b, mux := testReader(t)
	id := saveKettle(t, mux).Id
	e, _ := b.article(id)
	block := e.Part.Blocks[1].Id
	for _, c := range []struct {
		form string
		code int
	}{
		{"status=read", http.StatusSeeOther},
		{"status=burnt", http.StatusBadRequest},
		{"block=" + block + "&offset=0", http.StatusNoContent},
		{"block=a1.b999", http.StatusBadRequest},
		{"author=Eva++Example", http.StatusSeeOther},
	} {
		w := post(mux, "/articles/"+id, c.form, "same-origin")
		if w.Code != c.code {
			t.Errorf("%s: %d, want %d", c.form, w.Code, c.code)
		}
	}
	e, _ = b.article(id)
	if e.State.Status != article.Read || e.State.Block != block ||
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
	_, x.g.owner = testReader(t)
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
	f.articleRoutes(theirs, nil)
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

func TestCardFromArticle(t *testing.T) {
	b, mux := testReader(t)
	id := saveKettle(t, mux).Id
	card := func(book string) bool {
		f := url.Values{"slag": {"ord"}, "bok": {book},
			"ord": {"kettle"}, "tekst": {"The kettle was roiling."}}
		r := httptest.NewRequest("POST", "/kort?"+f.Encode(), nil)
		_, ok := b.nyttKort(r)
		return ok
	}
	if !card(id) || card("art-0") {
		t.Error("a card needs a saved article")
	}
}
