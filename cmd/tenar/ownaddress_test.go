package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	ownSite   = "bibliotek.example"
	ownSecret = "the-secret"
	atNoklar  = "https://matrix.example/noklar"
)

// fakeToken answers /noklar/token on a socket, as Nøklar's
// docs/other-host.md says it does.
type fakeToken struct {
	socket    string
	challenge string // from the trip to authorize
	account   string
	status    int // if set, the answer
}

func newFakeToken(t *testing.T) *fakeToken {
	t.Helper()
	dir, err := os.MkdirTemp("", "nt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	f := &fakeToken{socket: filepath.Join(dir, "s"), account: ownerID}
	l, err := net.Listen("unix", f.socket)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(
		w http.ResponseWriter, r *http.Request) {
		var in map[string]string
		err := json.NewDecoder(r.Body).Decode(&in)
		if err != nil || r.Method+r.URL.String() !=
			"POST/noklar/token" || r.Header["Cookie"] != nil ||
			in["service"] != "bibliotek" ||
			in["return"] != "https://"+ownSite+"/login/done" {
			t.Errorf("asked %s %s %v", r.Method, r.URL, in)
		}
		sum := sha256.Sum256([]byte(in["verifier"]))
		switch {
		case f.status != 0:
			http.Error(w, "no", f.status)
		case in["secret"] != ownSecret:
			http.Error(w, "wrong secret", 401)
		case in["code"] != "good" || f.challenge !=
			base64.RawURLEncoding.EncodeToString(sum[:]):
			http.Error(w, "invalid", 400)
		default:
			svarJSON(w, map[string]any{"account": f.account,
				"name": "Kari", "owner": true, "passkey": true,
				"services": []string{"bibliotek"}})
		}
	}))
	s.Listener.Close()
	s.Listener = l
	s.Start()
	t.Cleanup(s.Close)
	return f
}

type ownRig struct {
	rig
	f   *fakeToken
	now *time.Time
}

func newOwnRig(t *testing.T) ownRig {
	t.Helper()
	x := ownRig{newRig(t), newFakeToken(t), new(time.Time)}
	*x.now = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	x.g.access.now = func() time.Time { return *x.now }
	path := filepath.Join(t.TempDir(), "own.json")
	err := writePrivate(path, ownAddress{Noklar: atNoklar + "/",
		URL:    "https://" + ownSite + "/",
		Socket: x.f.socket, Secret: ownSecret})
	if err != nil {
		t.Fatal(err)
	}
	o, err := readOwnAddress(path)
	if err != nil {
		t.Fatal(err)
	}
	x.g.useOwnAddress(o)
	err = writePrivate(x.g.access.file("readers", ownerID), reader{
		Account: ownerID, Name: "Eigar", Owner: true})
	if err != nil {
		t.Fatal(err)
	}
	return x
}

// at sends a page request to the library's own address.
func (x ownRig) at(method, path string,
	cookies ...*http.Cookie) *httptest.ResponseRecorder {
	x.t.Helper()
	r := httptest.NewRequest(method, path, nil)
	r.Host = ownSite
	r.Header.Set("Accept", "text/html")
	if method != http.MethodGet {
		r.Header.Set("Origin", "https://"+ownSite)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	x.h.ServeHTTP(w, r)
	return w
}

// leave goes to the login and gives the state and the trip's cookie.
func (x ownRig) leave(to string) (string, *http.Cookie) {
	x.t.Helper()
	w := x.at("GET", "/login?to="+url.QueryEscape(to))
	x.want(w, 303)
	u, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		x.t.Fatal(err)
	}
	q := u.Query()
	if !strings.HasPrefix(u.String(), atNoklar+"/authorize?") ||
		q.Get("service") != "bibliotek" || q.Get("return") !=
		"https://"+ownSite+"/login/done" {
		x.t.Errorf("goes to %s", u)
	}
	x.f.challenge = q.Get("challenge")
	c := w.Result().Cookies()
	if len(c) != 1 || !c[0].HttpOnly || !c[0].Secure ||
		c[0].Path != "/login" ||
		c[0].SameSite != http.SameSiteLaxMode {
		x.t.Fatalf("cookies: %+v", c)
	}
	return q.Get("state"), c[0]
}

// signIn makes the whole trip and gives the session's cookie.
func (x ownRig) signIn(to, lands string) *http.Cookie {
	x.t.Helper()
	state, trip := x.leave(to)
	w := x.at("GET", "/login/done?code=good&state="+state, trip)
	x.want(w, 303)
	if l := w.Header().Get("Location"); l != lands {
		x.t.Errorf("lands on %q, want %q", l, lands)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieName {
			if c.Path != "/" {
				x.t.Errorf("the session's path is %q", c.Path)
			}
			return c
		}
	}
	x.t.Fatal("no session")
	return nil
}

func TestOwnAddressTrip(t *testing.T) {
	x := newOwnRig(t)
	w := x.at("GET", "/del/3?a=1")
	x.want(w, 303)
	if l := w.Header().Get("Location"); l !=
		"/login?to=%2Fdel%2F3%3Fa%3D1" {
		t.Errorf("turned away to %q", l)
	}
	c := x.signIn("/del/3?a=1", "/del/3?a=1")
	x.want(x.at("GET", "/del/3", c), 200)
	w = x.at("GET", "/readers", c)
	x.want(w, 200)
	if !strings.Contains(w.Body.String(), atNoklar+"/access") {
		t.Error("no way to Nøklar's page")
	}
	for _, to := range []string{"", "//evil.example", `/\evil`,
		"https://evil.example", "/" + strings.Repeat("a", 3000)} {
		x.signIn(to, "/")
	}
	// Nøklar's own cookie opens nothing here
	x.want(x.at("GET", "/del/3", &http.Cookie{Name: noklarCookie,
		Value: newToken()}), 303)
}

// Safari asks for the icons by themselves, without the cookie.
func TestOwnAddressIconsSignedOut(t *testing.T) {
	x := newOwnRig(t)
	for name, kind := range map[string]string{
		"favicon.ico": "image/x-icon", "favicon.svg": "image/svg+xml",
		"apple-touch-icon.png": "image/png",
		"icon-192.png":         "image/png"} {
		paths := []string{"/statisk/" + name}
		if name != "icon-192.png" { // only the manifest names it
			paths = append(paths, "/"+name)
		}
		for _, p := range paths {
			w := x.at("GET", p)
			x.want(w, 200)
			if g := w.Header().Get("Content-Type"); g != kind {
				t.Errorf("%s: %q", p, g)
			}
		}
	}
	x.want(x.at("GET", "/"), 303)
}

// Someone new becomes a reader, and never the owner.
func TestOwnAddressFriend(t *testing.T) {
	x := newOwnRig(t)
	x.f.account = friendID
	c := x.signIn("/", "/")
	x.want(x.at("GET", "/", c), 200)
	x.want(x.at("GET", "/readers", c), 404)
	if who, ok := x.g.access.reader(friendID); !ok || who.Owner {
		t.Errorf("reader: %v, owner: %v", ok, who.Owner)
	}
	if err := x.g.access.removeReader(friendID); err != nil {
		t.Fatal(err)
	}
	x.want(x.at("GET", "/", c), 303)
}

func TestOwnAddressTwoTabs(t *testing.T) {
	x := newOwnRig(t)
	one, tripOne := x.leave("/del/1")
	challenge := x.f.challenge
	two, tripTwo := x.leave("/del/2")
	x.want(x.at("GET", "/login/done?code=good&state="+two,
		tripOne, tripTwo), 303)
	x.f.challenge = challenge
	w := x.at("GET", "/login/done?code=good&state="+one,
		tripOne, tripTwo)
	x.want(w, 303)
	if l := w.Header().Get("Location"); l != "/del/1" {
		t.Errorf("lands on %q", l)
	}
}

// What does not add up gives a page to start over from, no session,
// and no round trip for ever.
func TestOwnAddressRefuses(t *testing.T) {
	x := newOwnRig(t)
	state, trip := x.leave("/del/3")
	other, _ := x.leave("/")
	refused := func(what string, code int, path string,
		c ...*http.Cookie) {
		t.Helper()
		w := x.at("GET", "/login/done"+path, c...)
		if w.Code != code {
			t.Errorf("%s: %d, want %d", what, w.Code, code)
		}
		for _, c := range w.Result().Cookies() {
			if c.Name == cookieName {
				t.Errorf("%s: a session", what)
			}
		}
	}
	forged := &http.Cookie{Name: tripName(other), Value: trip.Value}
	refused("no cookie", 400, "?code=good&state="+state)
	refused("no state", 400, "?code=good", trip)
	refused("short state", 400, "?code=good&state=ab", trip)
	refused("another state", 400, "?code=good&state="+other, trip)
	refused("forged", 400, "?code=good&state="+other, forged)
	refused("bad code", 400, "?code=bad&state="+state, trip)
	for status, want := range map[int]int{400: 400, 401: 502, 403: 403,
		404: 502, 500: 502, 302: 502} {
		x.f.status = status
		state, trip := x.leave("/")
		refused(http.StatusText(status), want,
			"?code=good&state="+state, trip)
	}
	x.f.status, x.f.account = 0, "../../etc"
	state, trip = x.leave("/")
	refused("odd account", 502, "?code=good&state="+state, trip)
}

// The trip is made again in the second half of the day, but only when
// a page is opened: what a page sends goes on working.
func TestOwnAddressRenews(t *testing.T) {
	x := newOwnRig(t)
	c := x.signIn("/", "/")
	script := func() int {
		r := httptest.NewRequest("GET", "/del/1", nil)
		r.Host = ownSite
		r.AddCookie(c)
		w := httptest.NewRecorder()
		x.h.ServeHTTP(w, r)
		return w.Code
	}
	for _, s := range []struct {
		after        time.Duration
		page, script int
	}{{ownRenew - time.Second, 200, 200}, {ownRenew, 303, 200},
		{ownLife - time.Second, 303, 200}, {ownLife, 303, 401}} {
		*x.now = time.Date(2026, 1, 2, 3, 4, 5, 0,
			time.UTC).Add(s.after)
		x.want(x.at("GET", "/del/1", c), s.page)
		if got := script(); got != s.script {
			t.Errorf("after %v a script gets %d", s.after, got)
		}
	}
	x.signIn("/", "/")
	if n := len(x.g.access.ids("sessions")); n != 1 {
		t.Errorf("%d sessions lie about", n)
	}
}

func TestOwnAddressLogout(t *testing.T) {
	x := newOwnRig(t)
	c := x.signIn("/", "/")
	w := x.at("POST", "/logout", c)
	x.want(w, 303)
	if l := w.Header().Get("Location"); l != atNoklar+"/" {
		t.Errorf("goes to %q", l)
	}
	x.want(x.at("GET", "/del/1", c), 303)
}

// The shared address and the phones do not notice.
func TestOwnAddressLeavesTheOther(t *testing.T) {
	x := newOwnRig(t)
	c := x.in(friendID, "Kari", false)
	x.want(x.do("GET", "/del/0", c, ""), 200)
	x.want(x.do("GET", "/login", "", ""), 200) // Gehør's page
	x.want(x.do("GET", "/login/done?code=good&state=a", "", ""), 401)
	phone, err := x.g.access.newSession(session{Phone: true,
		Account: ownerID})
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{site, ownSite} {
		r := httptest.NewRequest("GET", "/bibliotek/api/v1/library",
			nil)
		r.Host = host
		r.Header.Set("Authorization", "Bearer "+phone)
		w := httptest.NewRecorder()
		x.h.ServeHTTP(w, r)
		x.want(w, 200)
	}
	// a phone's token is no cookie
	x.want(x.at("GET", "/del/0", &http.Cookie{Name: cookieName,
		Value: phone}), 303)
}

func TestReadOwnAddress(t *testing.T) {
	old := grunnSti
	grunnSti = "/bibliotek"
	t.Cleanup(func() { grunnSti = old })
	const ok = `{"url":"https://b.example/bibliotek",` +
		`"noklar":"https://m.example/noklar",` +
		`"socket":"/s","secret":"x"}`
	for _, c := range []struct {
		text string
		mode os.FileMode
		good bool
	}{
		{ok, 0o600, true}, {ok, 0o644, false}, {"{}", 0o600, false},
		{strings.Replace(ok, "b.example/bibliotek", "b.example", 1),
			0o600, true},
		{strings.Replace(ok, "b.example/bibliotek", "b.example/", 1),
			0o600, true},
		{strings.Replace(ok, "b.example/bibliotek", "b.example/b", 1),
			0o600, false},
		{strings.Replace(ok, "https://m", "http://m", 1), 0o600, false},
		{strings.Replace(ok, `"x"`, `""`, 1), 0o600, false},
	} {
		path := filepath.Join(t.TempDir(), "own.json")
		if err := os.WriteFile(path, []byte(c.text),
			c.mode); err != nil {
			t.Fatal(err)
		}
		if _, err := readOwnAddress(path); (err == nil) != c.good {
			t.Errorf("%s %o: %v", c.text, c.mode, err)
		}
	}
}

// The library is at the root of its own address. Everything there is as
// at the shared one, but for /bibliotek in front of the links.
func TestLinksAtEachAddress(t *testing.T) {
	x := newOwnRig(t)
	shared := x.in(ownerID, "Eigar", true)
	own := x.signIn("/", "/")
	kari := x.in(friendID, "Kari", false)
	x.f.account = friendID
	kariOwn := x.signIn("/", "/")
	links := 0
	for _, p := range []string{"/", "/?vis=liste&q=bok", "/kort",
		"/bok/eiga", "/bok/eiga/1", "/readers", "/offline/eiga",
		"/offline/grammatik", "/marks/eiga", "/sw.js", "/cards/deck",
		"/api/v1/library", "/ord?ord=", "/no-such-page"} {
		for _, c := range []struct {
			shared string
			own    *http.Cookie
		}{{shared, own}, {kari, kariOwn}} {
			a := x.do("GET", p, c.shared, "", asPage...)
			b := x.at("GET", p, c.own)
			x.want(b, a.Code)
			there, here := a.Body.String(), b.Body.String()
			if p == "/readers" || p == "/cards/deck" {
				// Nøklar's page is linked at one, and the deck is
				// shuffled: only look for the path
				there = here
			}
			links += strings.Count(a.Body.String(), "/bibliotek/")
			if strings.Contains(here, "/bibliotek/") ||
				here != strings.NewReplacer("/bibliotek/", "/",
					`"/bibliotek"`, `""`).Replace(there) {
				t.Errorf("%s differs: %.300s", p, here)
			}
		}
	}
	if links < 100 {
		t.Errorf("only %d links seen", links)
	}
	s := x.at("GET", "/sw.js", own).Body.String()
	if !strings.HasPrefix(s, `var OPPSETT = {"filer":["/statisk/`) ||
		!strings.Contains(s, `"grunn":""`) {
		t.Errorf("sw.js: %.200s", s)
	}
}

// Redirects stay at the address they were asked for at.
func TestRedirectsAtEachAddress(t *testing.T) {
	x := newOwnRig(t)
	shared, own := x.in(ownerID, "Eigar", true), x.signIn("/", "/")
	const vising = "/bok/eiga/vising?vising=saman&nr=1"
	if l := x.do("POST", vising, shared, "").Header().
		Get("Location"); l != "/bibliotek/bok/eiga/1" {
		t.Errorf("shared: %q", l)
	}
	if l := x.at("POST", vising, own).Header().
		Get("Location"); l != "/bok/eiga/1" {
		t.Errorf("own: %q", l)
	}
}

// A friend has one library, whichever address they come to.
func TestFriendSameAtBoth(t *testing.T) {
	x := newOwnRig(t)
	shared := x.in(friendID, "Kari", false)
	x.f.account = friendID
	own := x.signIn("/", "/")
	x.want(x.at("GET", "/api/v1/log", own), 200)
	x.want(x.do("POST", "/api/v1/log", shared, `{"events":[{
		"dev":"w-1","seq":1,"t":"2026-01-02T08:14:03+01:00",
		"type":"place","book":"grammatik","part":"a1",
		"block":"a1.b1"}]}`), 200)
	if s := x.at("GET", "/api/v1/log", own).Body.String(); !strings.
		Contains(s, "a1.b1") {
		t.Errorf("not at the other address: %.200s", s)
	}
}

// Until Nøklar's settings and framfor have the new address, the file may
// still give the path, and all is as it was.
func TestOwnAddressWithPath(t *testing.T) {
	x := newOwnRig(t)
	o := *x.g.own
	o.URL += "/bibliotek"
	if err := o.check(); err != nil {
		t.Fatal(err)
	}
	x.g.useOwnAddress(&o)
	w := x.at("GET", "/bibliotek/login?to=%2Fdel%2F1")
	x.want(w, 303)
	u, _ := url.Parse(w.Header().Get("Location"))
	if r := u.Query().Get("return"); r !=
		"https://"+ownSite+"/bibliotek/login/done" {
		t.Errorf("return %q", r)
	}
	if c := w.Result().Cookies(); len(c) != 1 ||
		c[0].Path != "/bibliotek/login" {
		t.Errorf("cookies %+v", c)
	}
	if l := x.at("GET", "/bibliotek/del/1").Header().
		Get("Location"); l != "/bibliotek/login?to=%2Fdel%2F1" {
		t.Errorf("turned away to %q", l)
	}
}
