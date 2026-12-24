package main

import (
	"encoding/json"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aasen/internal/drill"
	"aasen/internal/epub"
	"aasen/internal/grunn"
	"aasen/internal/tekst"
)

const (
	ownerID  = "owner-account-0001"
	friendID = "friend-account-001"
	otherID  = "stranger-account-1"
	site     = "matrix.example"
)

// fakeGehoer answers konto and logg-ut. A session is «at-» and the
// account; it works until it is ended.
func fakeGehoer(t *testing.T) (*httptest.Server, map[string]bool) {
	ended := map[string]bool{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"),
			"Bearer ")
		account, ok := strings.CutPrefix(tok, "at-")
		if !ok || ended[tok] {
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		switch r.Method + r.URL.Path {
		case "GET/gehoer-lagring/konto":
			svarJSON(w, map[string]any{"konto": account})
		case "POST/gehoer-lagring/logg-ut":
			ended[tok] = true
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s, ended
}

type rig struct {
	t     *testing.T
	h     http.Handler
	g     *gate
	cards string
	ended map[string]bool
	b     *Bibliotek // the owner's
	name  string     // of the cookie do sends
}

func newRig(t *testing.T) rig {
	t.Helper()
	old := grunnSti
	grunnSti = "/bibliotek"
	t.Cleanup(func() { grunnSti = old })
	text := func(s string) template.HTML { return template.HTML(s) }
	mal := perBase(func(g base) *template.Template {
		return template.Must(template.New("").Funcs(template.FuncMap{
			"veg": g.veg, "rom": text,
			"skil":    func(any) string { return "" },
			"punktum": func(s string) string { return s },
		}).Funcs(bibliotekFunc).ParseFS(malar, "malar/*.html"))
	})

	cards := t.TempDir()
	b := nyttBibliotek(&Verk{Tittel: "Grammatik",
		Delar: []tekst.Del{{}, {Id: 1}}}, t.TempDir(), "", "", cards)
	bk := &epub.Bok{Id: "eiga", Tittel: "Oppdikta bok",
		Kapittel: []epub.Kapittel{
			{Tittel: "Ein", Tekst: "Katten søv"}}}
	b.egne = prøvekatalog(t, bk)
	b.account = accountOwner

	owner := perBase(func(g base) http.Handler {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /statisk/", serveAsset)
		b.ruter(mux, mal(g), g)
		mux.HandleFunc("GET /del/{id}", func(w http.ResponseWriter,
			r *http.Request) {
			io.WriteString(w, "secret")
		})
		return mux
	})

	gehoer, ended := fakeGehoer(t)
	a, err := openAccess(filepath.Join(cards, "access"))
	if err != nil {
		t.Fatal(err)
	}
	g := newGate(a, mal, owner, b.friendRoutes(mal, owner, cards))
	if err := g.useGehoer(gehoer.URL + "/gehoer-lagring"); err != nil {
		t.Fatal(err)
	}
	g.pauses = []time.Duration{0, 0}
	return rig{t, grunn.Handler(grunnSti, g), g, cards, ended, b,
		cookieName}
}

// do sends a request as the reader's own page would; hdr is pairs.
func (x rig) do(method, path, cookie, body string,
	hdr ...string) *httptest.ResponseRecorder {
	x.t.Helper()
	r := httptest.NewRequest(method, "/bibliotek"+path,
		strings.NewReader(body))
	r.Host = site
	if method != http.MethodGet {
		r.Header.Set("Origin", "https://"+site)
		r.Header.Set("Content-Type",
			"application/x-www-form-urlencoded")
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: x.name, Value: cookie})
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	x.h.ServeHTTP(w, r)
	return w
}

// login gives the status and the cookie.
func (x rig) login(account, code string) (int, string) {
	x.t.Helper()
	body, _ := json.Marshal(map[string]string{
		"session": "at-" + account, "invite": code})
	delete(x.ended, "at-"+account) // a new session at Gehør
	w := x.do("POST", "/login", "", string(body))
	for _, c := range w.Result().Cookies() {
		if !c.HttpOnly || !c.Secure || c.Path != "/bibliotek/" ||
			c.SameSite != http.SameSiteLaxMode {
			x.t.Errorf("cookie: %+v", c)
		}
		return w.Code, c.Value
	}
	return w.Code, ""
}

// in invites the account and logs it in.
func (x rig) in(account, name string, owner bool) string {
	x.t.Helper()
	code, err := x.g.access.newInvite(name, owner)
	if err != nil {
		x.t.Fatal(err)
	}
	status, cookie := x.login(account, code)
	if status != http.StatusNoContent || cookie == "" {
		x.t.Fatalf("login %s: %d", name, status)
	}
	return cookie
}

func (x rig) want(w *httptest.ResponseRecorder, code int) {
	x.t.Helper()
	if w.Code != code {
		x.t.Errorf("got %d, want %d: %.80s", w.Code, code, w.Body)
	}
}

func TestLockedWithoutLogin(t *testing.T) {
	x := newRig(t)
	for _, p := range []string{"/", "/del/0", "/bok/eiga/1", "/ibsen/x",
		"/ord?ord=a", "/soga.json", "/kort", "/kort/neste",
		"/api/v1/library", "/readers", "/not-made-yet",
		"/sw.js", "/offline/eiga", "/offline/eiga/lookups",
		"/cards/deck",
		"/statisk/../del/0", "//del/0", "/login/../del/0"} {
		w := x.do("GET", p, "", "")
		x.want(w, 401)
		if strings.Contains(w.Body.String(), "secret") {
			t.Errorf("%s leaks", p)
		}
		x.want(x.do("GET", p, "no-such-session", ""), 401)
	}
	for _, p := range []string{"/kort", "/api/v1/log",
		"/readers/invite", "/readers/phone"} {
		x.want(x.do("POST", p, "", ""), 401)
	}
	for _, p := range []string{"/login", "/statisk/login.js",
		"/statisk/stil.css"} {
		x.want(x.do("GET", p, "", ""), 200)
	}
	for p, kind := range map[string]string{
		"/favicon.ico": "image/x-icon", "/favicon.svg": "image/svg+xml",
		"/apple-touch-icon.png": "image/png"} {
		w := x.do("GET", p, "", "")
		x.want(w, 200)
		if g := w.Header().Get("Content-Type"); g != kind {
			t.Errorf("%s: %q", p, g)
		}
	}
	login := x.do("GET", "/login", "", "").Body.String()
	if !strings.Contains(login, "/statisk/favicon.svg?v=") {
		t.Error("the login page has no icon")
	}
}

func TestTurnedAwayToLogin(t *testing.T) {
	x := newRig(t)
	w := x.do("GET", "/del/3?a=1", "", "", "Accept", "text/html")
	x.want(w, 303)
	l := w.Header().Get("Location")
	if l != "/bibliotek/login?to=%2Fdel%2F3%3Fa%3D1" {
		t.Errorf("Location %q", l)
	}
	w = x.do("GET", l[len("/bibliotek"):], "", "")
	if !strings.Contains(w.Body.String(),
		`data-to="/bibliotek/del/3?a=1"`) {
		t.Error("the way back is lost")
	}
	w = x.do("GET", "/del/3", "", "", "HX-Request", "true")
	x.want(w, 401)
	if w.Header().Get("HX-Redirect") !=
		"/bibliotek/login?to=%2Fdel%2F3" {
		t.Error("htmx is not sent on")
	}
	x.want(x.do("GET", "/api/v1/library", "", "",
		"Accept", "text/html"), 401)
	for in, out := range map[string]string{"/kort": "/kort", "": "/",
		"//evil.example": "/", "https://evil.example": "/",
		`/\evil.example`: "/", "javascript:x": "/"} {
		if got := localPath(in); got != out {
			t.Errorf("localPath(%q) = %q", in, got)
		}
	}
}

func TestInvite(t *testing.T) {
	x := newRig(t)
	if c, _ := x.login(otherID, ""); c != 403 {
		t.Errorf("a Gehør account alone: %d", c)
	}
	if !x.ended["at-"+otherID] {
		t.Error("the session at Gehør was left open")
	}
	code, _ := x.g.access.newInvite("Kari", false)
	w := x.do("POST", "/login/invite", "", `{"invite":"`+code+`"}`)
	if !strings.Contains(w.Body.String(), "Kari") {
		t.Errorf("invite: %d %s", w.Code, w.Body)
	}
	if c, _ := x.login(friendID, code); c != 204 {
		t.Fatalf("invited: %d", c)
	}
	if c, _ := x.login(otherID, code); c != 403 {
		t.Errorf("the link worked twice: %d", c)
	}
	if c, _ := x.login(friendID, ""); c != 204 {
		t.Errorf("coming back: %d", c)
	}
	// one who is in already does not spend a friend's link
	code, _ = x.g.access.newInvite("Ola", false)
	x.login(friendID, code)
	if c, _ := x.login(otherID, code); c != 204 {
		t.Errorf("link spent by a reader: %d", c)
	}
	// and a link lapses
	code, _ = x.g.access.newInvite("Per", false)
	x.g.access.now = func() time.Time {
		return time.Now().Add(inviteLife + time.Minute)
	}
	if c, _ := x.login("late-account-00001", code); c != 403 {
		t.Errorf("a lapsed link: %d", c)
	}
}

func TestBadSessionAtGehoer(t *testing.T) {
	x := newRig(t)
	for _, s := range []string{"", "x", "../../etc/passwd-0000",
		"unknown-session-000"} {
		w := x.do("POST", "/login", "", `{"session":"`+s+`"}`)
		x.want(w, 401)
	}
	x.g.accounts = "http://127.0.0.1:1/x" // nobody there
	if c, _ := x.login(friendID, ""); c != 502 {
		t.Errorf("Gehør away: %d", c)
	}
}

// Only 401 from konto means signed out. A 5xx or a lost connection is
// asked again, and never costs anyone the session they have here.
func TestGehoerInTrouble(t *testing.T) {
	const lost = 0 // the connection breaks
	for _, c := range []struct {
		status, times int // konto fails so, this many times
		want, asked   int
	}{
		{500, 1, 204, 2}, {500, 2, 204, 3}, {500, 9, 502, 3},
		{503, 9, 502, 3}, {lost, 1, 204, 2}, {lost, 9, 502, 3},
		{401, 9, 401, 1},
	} {
		x := newRig(t)
		cookie := x.in(friendID, "Kari", false)
		asked := 0
		s := httptest.NewServer(http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					w.WriteHeader(204)
					return
				}
				asked++
				switch {
				case asked > c.times:
					svarJSON(w, map[string]string{
						"konto": friendID})
				case c.status == lost:
					panic(http.ErrAbortHandler)
				default:
					w.WriteHeader(c.status)
				}
			}))
		x.g.accounts = s.URL
		w := x.do("POST", "/login", cookie,
			`{"session":"at-`+friendID+`"}`)
		// Go itself may ask once more when a connection breaks
		if w.Code != c.want || asked < c.asked ||
			(c.status != lost && asked != c.asked) {
			t.Errorf("%+v: got %d, asked %d", c, w.Code, asked)
		}
		if c.want != 204 && len(w.Result().Cookies()) != 0 {
			t.Errorf("%+v: the cookie was touched", c)
		}
		x.want(x.do("GET", "/", cookie, ""), 200)
		s.Close()
		x.want(x.do("GET", "/", cookie, ""), 200) // Gehør is gone
	}
}

// Sessions at Gehør never expire, so a failed logg-ut is tried once
// more, and then the person is told.
func TestLogoutAtGehoerFails(t *testing.T) {
	for fails, told := range map[int]bool{0: false, 1: false, 2: true} {
		x := newRig(t)
		x.in(friendID, "Kari", false)
		tries := 0
		s := httptest.NewServer(http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					svarJSON(w, map[string]string{
						"konto": friendID})
					return
				}
				if tries++; tries <= fails {
					w.WriteHeader(500)
					return
				}
				w.WriteHeader(204)
			}))
		defer s.Close()
		x.g.accounts = s.URL
		w := x.do("POST", "/login", "",
			`{"session":"at-`+friendID+`"}`)
		x.want(w, 204) // in here all the same
		if got := w.Header().Get(stillInHeader) != ""; got != told {
			t.Errorf("%d failures: told %v", fails, got)
		}
		if want := min(fails+1, 2); tries != want {
			t.Errorf("%d failures: %d tries", fails, tries)
		}
	}
}

// The cookie goes, whether the session was known or not.
func TestLogoutClearsCookie(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	for _, c := range []string{owner, "long-gone", ""} {
		w := x.do("POST", "/logout", c, "")
		x.want(w, 303)
		cs := w.Result().Cookies()
		if len(cs) != 1 || cs[0].MaxAge >= 0 || cs[0].Value != "" {
			t.Errorf("%q: %v", c, cs)
		}
	}
	x.want(x.do("GET", "/", owner, ""), 401)
}

func TestFriendSeesNoEPUB(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)

	w := x.do("GET", "/", owner, "")
	if s := w.Body.String(); !strings.Contains(s, "Oppdikta bok") ||
		!strings.Contains(s, "/bibliotek/readers") {
		t.Error("the owner misses the books or the readers page")
	}
	x.want(x.do("GET", "/bok/eiga/1", owner, ""), 200)

	w = x.do("GET", "/", friend, "")
	x.want(w, 200)
	if s := w.Body.String(); strings.Contains(s, "Oppdikta") ||
		strings.Contains(s, "/bibliotek/readers") {
		t.Error("the friend sees the owner's things")
	}
	x.want(x.do("GET", "/del/0", friend, ""), 200)
	for _, p := range []string{"/bok/eiga", "/bok/eiga/1", "/readers",
		"/api/v1/books/eiga.zip"} {
		x.want(x.do("GET", p, friend, ""), 404)
	}
	// the API gives each what the pages do
	for cookie, sees := range map[string]bool{owner: true, friend: false} {
		w := x.do("GET", "/api/v1/library", cookie, "")
		x.want(w, 200)
		if s := w.Body.String(); !strings.Contains(s, "grammatik") ||
			strings.Contains(s, "Oppdikta") != sees {
			t.Errorf("library: %s", s)
		}
	}
	x.want(x.do("GET", "/api/v1/books/eiga.zip", owner, ""), 200)
	x.want(x.do("POST", "/kort", friend,
		"slag=ord&bok=eiga&ord=katten&tekst=katten"), 400)
	for _, p := range []string{"invite", "remove", "phone"} {
		w := x.do("POST", "/readers/"+p, friend, "name=x")
		x.want(w, 404)
	}
}

func TestDecksApart(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	card := "slag=ord&bok=grammatik&ord=hest&tekst=ein+hest"
	x.want(x.do("POST", "/kort", friend, card), 200)
	due := `class="forfalne"`
	page := x.do("GET", "/", friend, "").Body.String()
	if !strings.Contains(page, due) {
		t.Error("the friend's card is not due")
	}
	page = x.do("GET", "/", owner, "").Body.String()
	if strings.Contains(page, due) {
		t.Error("the friend's card is in the owner's deck")
	}
	f := filepath.Join(x.cards, "decks", friendID, drill.LogFile)
	if _, err := os.Stat(f); err != nil {
		t.Error(err)
	}
}

// How a book is shown is each reader's own choice, and is still there
// after a restart. Friends have no EPUBs yet, so this asks the views.
func TestVisingApart(t *testing.T) {
	dir := t.TempDir()
	owner := nyttBibliotek(&Verk{}, t.TempDir(), "", "", dir)
	kari := owner.friendView(filepath.Join(dir, "decks", "kari"))
	ola := owner.friendView(filepath.Join(dir, "decks", "ola"))
	if err := kari.vising.set("bok", visFyrste); err != nil {
		t.Fatal(err)
	}
	if err := owner.vising.set("bok", visAndre); err != nil {
		t.Fatal(err)
	}
	again := owner.friendView(filepath.Join(dir, "decks", "kari"))
	for _, c := range []struct {
		who  string
		b    *Bibliotek
		want string
	}{{"owner", owner, visAndre}, {"kari", kari, visFyrste},
		{"kari again", again, visFyrste}, {"ola", ola, visSaman}} {
		if got := c.b.vising.hent("bok"); got != c.want {
			t.Errorf("%s: %q, want %q", c.who, got, c.want)
		}
	}
}

func TestReadersPage(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)

	name := url.QueryEscape("Åse <b>")
	w := x.do("POST", "/readers/invite", owner, "name="+name,
		"X-Forwarded-Proto", "https")
	s := w.Body.String()
	if !strings.Contains(s, "https://"+site+"/bibliotek/login#") ||
		!strings.Contains(s, "Åse &lt;b&gt;") {
		t.Errorf("no link: %d", w.Code)
	}
	x.do("POST", "/readers/remove", owner, "account="+ownerID)
	x.want(x.do("GET", "/readers", owner, ""), 200)
	x.do("POST", "/readers/remove", owner, "account="+friendID)
	x.want(x.do("GET", "/", friend, ""), 401)
	if c, _ := x.login(friendID, ""); c != 403 {
		t.Errorf("removed, and in again: %d", c)
	}
	x.want(x.do("POST", "/logout", owner, ""), 303)
	x.want(x.do("GET", "/", owner, ""), 401)
}

func TestPhone(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	x.want(x.do("POST", "/readers/phone", owner, ""), 200)
	token, err := x.g.access.newSession(session{Account: ownerID,
		Phone: true})
	if err != nil {
		t.Fatal(err)
	}
	auth := []string{"Authorization", "Bearer " + token}
	x.want(x.do("GET", "/api/v1/library", "", "", auth...), 200)
	x.want(x.do("GET", "/api/v1/library", owner, ""), 200)
	x.want(x.do("GET", "/del/0", "", "", auth...), 401)
	x.want(x.do("GET", "/readers", "", "", auth...), 401)
	x.want(x.do("GET", "/", token, ""), 401) // not a cookie
	x.want(x.do("GET", "/api/v1/library", "", "",
		"Authorization", "Bearer "+owner), 401) // nor the other way
	x.do("POST", "/readers/unphone", owner, "id="+hashOf(token))
	x.want(x.do("GET", "/api/v1/library", "", "", auth...), 401)
}

func TestForeignOrigin(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	for _, o := range []string{"https://evil.example", "null", ""} {
		w := x.do("POST", "/readers/invite", owner, "name=x",
			"Origin", o)
		x.want(w, 403)
	}
}

// What is on disk opens nothing: only hashes, and for this user only.
func TestFilesArePrivate(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	code, _ := x.g.access.newInvite("Kari", false)
	n := 0
	filepath.Walk(x.g.access.dir, func(p string, i os.FileInfo,
		_ error) error {
		if i.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s: %v", p, i.Mode())
		}
		data, _ := os.ReadFile(p)
		if s := p + string(data); strings.Contains(s, owner) ||
			strings.Contains(s, code) {
			t.Errorf("%s holds a secret", p)
		}
		n++
		return nil
	})
	if n < 7 {
		t.Errorf("%d files", n)
	}
}
