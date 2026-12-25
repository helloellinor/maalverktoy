package main

// The library at an address of its own, beside the one it shares with
// Nøklar. Nøklar's cookie never comes here, so the browser is sent to
// Nøklar and back with a code, and the reader trades the code for who
// it is and gives out a session of its own. The other address goes on
// as before, with -noklar or with -accounts, and so do the phones.
//
// Nøklar's half is docs/other-host.md in its repository.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	noklarToken = "http://noklar/noklar/token" // on the socket
	donePath    = "/login/done"

	// Logging out at Nøklar does not reach a session here, so it is
	// short. A page opened in the second half of it makes the trip
	// again, unseen, so nobody is signed out in the middle of a page.
	ownLife  = 24 * time.Hour
	ownRenew = ownLife / 2

	tripCookie = "tenar-trip"
	tripLife   = 10 * time.Minute
)

var errOldTrip = errors.New("the code was not taken")

// ownAddress is what the file given to -own-address says.
type ownAddress struct {
	URL    string `json:"url"`    // https://bibliotek.example
	Noklar string `json:"noklar"` // https://matrix.example/noklar
	Socket string `json:"socket"` // Nøklar's, as for -noklar
	Secret string `json:"secret"` // from «noklar new-secret»
	// Moved sends whoever opens a page at the other address on to
	// this one. False: the library is at both.
	Moved bool `json:"moved"`

	host   string
	base   base
	noklar *noklar
	open   *http.ServeMux
}

func readOwnAddress(path string) (*ownAddress, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s holds a secret: chmod 600", path)
	}
	o := &ownAddress{}
	if err := load(path, o); err != nil {
		return nil, err
	}
	return o, o.check()
}

func (o *ownAddress) check() error {
	o.URL = strings.TrimSuffix(o.URL, "/")
	o.Noklar = strings.TrimSuffix(o.Noklar, "/")
	for _, s := range []string{o.URL, o.Noklar} {
		u, err := url.Parse(s)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return fmt.Errorf("own address: %q is not https://…", s)
		}
	}
	u, _ := url.Parse(o.URL)
	if u.Path != "" && u.Path != grunnSti {
		return fmt.Errorf("own address: the path of %q is neither "+
			"empty nor -grunn %q", o.URL, grunnSti)
	}
	if o.Socket == "" || o.Secret == "" {
		return errors.New("own address: socket and secret are needed")
	}
	o.host, o.base = u.Host, base(u.Path)
	o.noklar = newNoklar(o.Socket)
	return nil
}

// here tells whether the request came to the library's own address.
func (o *ownAddress) here(r *http.Request) bool {
	return o != nil && strings.EqualFold(r.Host, o.host)
}

// movedFrom tells whether it came to the address the library has left.
func (o *ownAddress) movedFrom(r *http.Request) bool {
	return o != nil && o.Moved && !strings.EqualFold(r.Host, o.host)
}

// moving answers for a page at the address the library has left. What was
// done offline lies in the browser's storage for that address, where the
// new one can't get at it, so moving.js sends it before it goes on. All
// that is not a page works as before: the phones, and pages left open.
//
// The status keeps the service worker from storing this as the page.
func (g *gate) moving(w http.ResponseWriter, r *http.Request) {
	path := r.URL.RequestURI()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusGone)
	g.show(w, r, "moving.html", map[string]string{
		"To":    g.own.URL + path,
		"Login": g.base(r).veg("/login") + "?to=" + url.QueryEscape(path)})
}

// useOwnAddress opens the library at o as well. It comes after useNoklar
// or useGehoer.
func (g *gate) useOwnAddress(o *ownAddress) {
	m := http.NewServeMux()
	owner := g.owner(o.base)
	m.Handle("GET /statisk/", owner)
	m.Handle("GET /favicon.ico", owner)
	m.Handle("GET "+excerptPath, owner) // for friends
	m.HandleFunc("GET /login", o.leave)
	m.HandleFunc("GET "+donePath, g.arrive)
	m.HandleFunc("POST /logout", func(w http.ResponseWriter,
		r *http.Request) {
		if !g.endOwnSession(w, r) {
			return
		}
		// still logged in at Nøklar, which has the button for that
		http.Redirect(w, r, o.Noklar+"/", http.StatusSeeOther)
	})
	o.open = m
	g.own = o
}

// ownReader is the reader whose session here the cookie is.
func (g *gate) ownReader(r *http.Request) (reader, error) {
	c, err := r.Cookie(cookieName)
	if err != nil || !tokenRE.MatchString(c.Value) {
		return reader{}, errSignedOut
	}
	s, ok := g.access.sessionByID(hashOf(c.Value))
	if !ok || s.Phone {
		return reader{}, errSignedOut
	}
	if wantsPage(r) && !g.access.now().Before(s.Expires.Add(-ownRenew)) {
		return reader{}, errSignedOut
	}
	who, err := g.access.loadReader(s.Account)
	if errors.Is(err, os.ErrNotExist) {
		err = errSignedOut
	}
	return who, err
}

func (g *gate) endOwnSession(w http.ResponseWriter,
	r *http.Request) bool {
	setCookie(w, g.own.base, "", -1)
	c, err := r.Cookie(cookieName)
	if err != nil {
		return true
	}
	if err := g.access.endSession(hashOf(c.Value)); err != nil {
		log.Printf("logout: %v", err)
		http.Error(w, "Utlogginga svikta på tenaren.",
			http.StatusInternalServerError)
		return false
	}
	return true
}

// --- the trip ---

// tripName is the cookie for one trip: with several tabs opened at
// once, each makes its own.
func tripName(state string) string { return tripCookie + "-" + state[:8] }

func (o *ownAddress) setTrip(w http.ResponseWriter, state,
	value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: tripName(state), Value: value,
		Path: o.base.veg("/login"), MaxAge: age, HttpOnly: true,
		Secure: true, SameSite: http.SameSiteLaxMode})
}

// leave sends the browser to Nøklar. What it must come back with, and
// where it was going, wait in a cookie.
func (o *ownAddress) leave(w http.ResponseWriter, r *http.Request) {
	state, verifier := newToken(), newToken()
	to := localPath(r.URL.Query().Get("to"))
	if len(to) > 2000 { // more than a cookie holds
		to = "/"
	}
	o.setTrip(w, state, state+"."+verifier+"."+
		base64.RawURLEncoding.EncodeToString([]byte(to)),
		int(tripLife/time.Second))
	sum := sha256.Sum256([]byte(verifier))
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, o.Noklar+"/authorize?"+url.Values{
		"service": {"bibliotek"}, "return": {o.URL + donePath},
		"state":     {state},
		"challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}.Encode(), http.StatusSeeOther)
}

// trip reads the cookie from leave. A state that is not the one in it
// may be someone signing the person in as somebody else.
func trip(r *http.Request, state string) (verifier, to string, ok bool) {
	if !tokenRE.MatchString(state) {
		return "", "/", false
	}
	c, err := r.Cookie(tripName(state))
	if err != nil {
		return "", "/", false
	}
	p := strings.Split(c.Value, ".")
	if len(p) != 3 || !tokenRE.MatchString(p[1]) ||
		subtle.ConstantTimeCompare([]byte(p[0]), []byte(state)) != 1 {
		return "", "/", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(p[2])
	return p[1], localPath(string(raw)), err == nil
}

// arrive takes them in when they come back.
func (g *gate) arrive(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	state := q.Get("state")
	verifier, to, ok := trip(r, state)
	if !ok {
		g.startOver(w, r, to)
		return
	}
	g.own.setTrip(w, state, "", -1)
	a, err := g.own.trade(r.Context(), q.Get("code"), verifier)
	if errors.Is(err, errOldTrip) {
		g.startOver(w, r, to)
		return
	}
	var who reader
	if err == nil {
		who, err = g.readerFrom(a)
	}
	var token string
	if err == nil {
		g.access.tidy() // a day's sessions would pile up
		token, err = g.access.newSession(session{Account: who.Account,
			Expires: g.access.now().Add(ownLife)})
	}
	if err != nil {
		g.refuseTo(w, r, err, to)
		return
	}
	setCookie(w, g.own.base, token, int(ownLife/time.Second))
	http.Redirect(w, r, g.own.base.veg(to), http.StatusSeeOther)
}

// startOver is a page and never a redirect: a browser that keeps no
// cookies would go round for ever.
func (g *gate) startOver(w http.ResponseWriter, r *http.Request,
	to string) {
	g.sorryTo(w, r, http.StatusBadRequest, "start over",
		"Innlogginga vart avbroten. Prøv att.", to)
}

// trade gives the code to Nøklar and gets the account back.
func (o *ownAddress) trade(ctx context.Context, code,
	verifier string) (noklarAccount, error) {
	var who noklarAccount
	body, err := json.Marshal(map[string]string{"service": "bibliotek",
		"secret": o.Secret, "code": code, "verifier": verifier,
		"return": o.URL + donePath})
	if err != nil {
		return who, err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost,
		noklarToken, bytes.NewReader(body))
	if err != nil {
		return who, err
	}
	r.Header.Set("Content-Type", "application/json")
	res, err := o.noklar.client.Do(r)
	if err != nil {
		return who, fmt.Errorf("%w: %w", errNoklar, err)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusBadRequest:
		return who, errOldTrip
	case http.StatusForbidden:
		return who, errNotReader
	default: // 401 too: our secret is wrong, not the person
		return who, fmt.Errorf("%w: token: %s", errNoklar, res.Status)
	}
	err = who.read(io.LimitReader(res.Body, 64<<10))
	return who, err
}
