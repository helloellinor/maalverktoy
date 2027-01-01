package main

// The gate in front of the reader. Everything is locked except the few
// routes in open(), so a route added later is locked by itself.
//
// Who is there, is for one of two to say:
//
// -noklar: Nøklar, the house's own sign-in (noklar.go), for browsers and
// phones. The reader keeps no session of its own.
//
// -accounts: Gehør, until Nøklar takes over. The login page talks to
// Gehør's account service (~/gehoer/cmd/server) on the same host and
// gets a session there. The reader asks that service whose session it
// is, ends it, and gives out a session of its own if the account is a
// reader here. From Gehør it needs utfordring, logg-inn, registrer,
// kode, konto and logg-ut, with the JSON keys they have now.
//
// A phone's token made here is good either way.
//
// What a friend sees is a Bibliotek of their own (friendView): Aasen
// and Ibsen, no EPUBs, and their own cards.

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"aasen/internal/tei"
)

const (
	cookieName = "tenar-session"
	apiPrefix  = "/api/v1/"
	// stillInHeader tells login.js that logging out of Gehør failed
	stillInHeader = "X-Gehoer-Still-In"
)

// loginOptions are the login's flags; main.go calls start and lock.
type loginOptions struct {
	accounts, inviteOwner, noklar, own *string
	open                               *bool
}

func loginFlags() loginOptions {
	return loginOptions{
		accounts: flag.String("accounts", "",
			"Gehør's account service, e.g. "+
				"http://127.0.0.1:8735/gehoer-lagring; "+
				"empty: no login"),
		inviteOwner: flag.String("invite-owner", "",
			"print a login link for the owner with this name, "+
				"and stop"),
		noklar: flag.String("noklar", "",
			"sign in through Nøklar, at this check socket, "+
				"e.g. ~/noklar/data/check.sock; "+
				"-accounts is then not used"),
		own: flag.String("own-address", "",
			"a file (JSON, chmod 600) with an address of the "+
				"library's own, beside the one it has: "+
				"url, noklar, socket, secret"),
		open: flag.Bool("open", false,
			"allow -grunn without a login: anyone can read"),
	}
}

func openAccessOrDie(cards string) *access {
	a, err := openAccess(filepath.Join(cards, "access"))
	if err != nil {
		log.Fatalf("access: %v", err)
	}
	return a
}

// locked tells whether anyone has to sign in.
func (o loginOptions) locked() bool {
	return *o.noklar != "" || *o.accounts != ""
}

// start makes the owner's link, if asked, and refuses to run behind
// the front door (-grunn) with everything open.
func (o loginOptions) start(cards string) {
	if *o.inviteOwner != "" {
		if *o.noklar != "" {
			log.Fatal("-invite-owner is for -accounts: Nøklar " +
				"has its own invites")
		}
		a := openAccessOrDie(cards)
		code, err := a.newInvite(*o.inviteOwner, true)
		if err != nil {
			log.Fatalf("access: %v", err)
		}
		fmt.Println(inviteLink("", code))
		os.Exit(0)
	}
	if grunnSti != "" && !o.locked() && !*o.open {
		log.Fatal("-grunn puts the reader on the internet: give " +
			"-noklar for a sign-in, or -open for none")
	}
}

// lock puts the gate in front of the owner's routes.
func (o loginOptions) lock(b *Bibliotek, owner func(base) http.Handler,
	mal func(base) *template.Template, cards string) http.Handler {
	if !o.locked() {
		return owner(base(grunnSti))
	}
	b.account = accountOwner
	g := newGate(openAccessOrDie(cards), mal, owner,
		b.friendRoutes(mal, cards))
	if err := o.unlock(g); err != nil {
		log.Fatal(err)
	}
	if *o.own != "" {
		own, err := readOwnAddress(*o.own)
		if err != nil {
			log.Fatal(err)
		}
		g.useOwnAddress(own)
		log.Printf("login: at %s through Nøklar", own.URL)
	}
	return g
}

// unlock says who opens the gate.
func (o loginOptions) unlock(g *gate) error {
	if *o.noklar != "" {
		g.useNoklar(newNoklar(*o.noklar))
		log.Printf("login: Nøklar, at %s", *o.noklar)
		if *o.accounts != "" {
			log.Print("login: -accounts is not used")
		}
		return nil
	}
	if err := g.useGehoer(*o.accounts); err != nil {
		return err
	}
	log.Printf("login: accounts at %s", *o.accounts)
	return nil
}

type gate struct {
	access   *access
	accounts string // Gehør's account service, seen from here
	client   *http.Client
	noklar   *noklar     // nil: Gehør's accounts
	own      *ownAddress // nil: only the shared address
	mal      func(base) *template.Template
	owner    func(base) http.Handler // all the books
	pauses   []time.Duration         // before asking Gehør again
	openMux  *http.ServeMux
	ownMux   *http.ServeMux // the readers page, for the owner

	// friend builds the reader's own library, the first time they come
	friend  func(account string) func(base) http.Handler
	mu      sync.Mutex
	friends map[string]func(base) http.Handler
}

// base is the path the library lies under where r came in.
func (g *gate) base(r *http.Request) base {
	if g.own.here(r) {
		return g.own.base
	}
	return base(grunnSti)
}

// newGate locks the owner's handler. It needs useNoklar or useGehoer
// before it can open to anyone.
func newGate(a *access, mal func(base) *template.Template,
	owner func(base) http.Handler,
	friend func(string) func(base) http.Handler) *gate {
	a.tidy()
	return &gate{access: a, mal: mal, owner: owner,
		friend: friend, friends: map[string]func(base) http.Handler{}}
}

// useGehoer signs people in with Gehør's accounts. accounts is the
// address of its account service; the browser reaches it by the same
// path on the page's own host.
func (g *gate) useGehoer(accounts string) error {
	accounts = strings.TrimSuffix(accounts, "/")
	u, err := url.Parse(accounts)
	if err != nil || u.Host == "" || u.Path == "" {
		return fmt.Errorf("-accounts %q: want e.g. "+
			"http://127.0.0.1:8735/gehoer-lagring", accounts)
	}
	g.accounts = accounts
	g.client = &http.Client{Timeout: 5 * time.Second}
	g.pauses = []time.Duration{500 * time.Millisecond,
		1500 * time.Millisecond}
	m := g.openRoutes()
	m.HandleFunc("GET /login", func(w http.ResponseWriter,
		r *http.Request) {
		to := localPath(r.URL.Query().Get("to"))
		g.show(w, r, "login.html", map[string]string{
			"Accounts": u.Path, "To": g.base(r).veg(to)})
	})
	m.HandleFunc("POST /login", g.login)
	m.HandleFunc("POST /login/invite", g.checkInvite)
	m.HandleFunc("POST /logout", g.logout)
	g.ownerRoutes()
	return nil
}

// openRoutes starts the routes that are open to all at the shared
// address.
func (g *gate) openRoutes() *http.ServeMux {
	g.openMux = http.NewServeMux()
	// fonts, CSS, JS: no book text
	owner := g.owner(base(grunnSti))
	g.openMux.Handle("GET /statisk/", owner)
	g.openMux.Handle("GET /favicon.ico", owner)
	g.openMux.Handle("GET "+excerptPath, owner) // for friends
	return g.openMux
}

// logout clears the cookie whatever else happens, also for a session
// that is gone already; so it is open to all.
func (g *gate) logout(w http.ResponseWriter, r *http.Request) {
	setCookie(w, g.base(r), "", -1)
	if c, err := r.Cookie(cookieName); err == nil {
		err = g.access.endSession(hashOf(c.Value))
		if err != nil {
			log.Printf("logout: %v", err)
			http.Error(w, "Utlogginga svikta på tenaren.",
				http.StatusInternalServerError)
			return
		}
	}
	http.Redirect(w, r, g.base(r).veg("/login"), http.StatusSeeOther)
}

func (g *gate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	if _, bearer := bearerOf(r); !bearer && !sameOrigin(r) {
		http.Error(w, "wrong origin", http.StatusForbidden)
		return
	}
	open := g.openMux
	if g.own.here(r) {
		open = g.own.open
	}
	if h, pattern := open.Handler(r); pattern != "" {
		r.Pattern = pattern // for logRequests
		h.ServeHTTP(w, r)
		return
	}
	if g.own.movedFrom(r) && wantsPage(r) {
		r.Pattern = "GET moved"
		g.moving(w, r)
		return
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	who, err := g.whoIs(r)
	if err != nil {
		g.refuse(w, r, err)
		return
	}
	if !who.Owner {
		named := withName(r, who.Name) // a copy of r
		g.friendHandler(who.Account)(g.base(r)).ServeHTTP(w, named)
		r.Pattern = named.Pattern // for logRequests
		return
	}
	if h, pattern := g.ownMux.Handler(r); pattern != "" {
		r.Pattern = pattern
		h.ServeHTTP(w, r)
		return
	}
	g.owner(g.base(r)).ServeHTTP(w, r)
}

// bearerOf is the token in the Authorization header, if there is one.
func bearerOf(r *http.Request) (string, bool) {
	return strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
}

// whoIs is the reader who sent the request. Only errSignedOut means
// that signing in would help.
func (g *gate) whoIs(r *http.Request) (reader, error) {
	if token, ok := bearerOf(r); ok {
		// a phone's token opens the API and nothing else
		if !strings.HasPrefix(r.URL.Path, apiPrefix) {
			return reader{}, errSignedOut
		}
		return g.readerOfPhone(r.Context(), token)
	}
	if g.own.here(r) {
		return g.ownReader(r)
	}
	if g.noklar != nil {
		return g.readerOfBrowser(r)
	}
	if c, err := r.Cookie(cookieName); err == nil {
		if who, ok := g.access.readerOf(c.Value); ok {
			return who, nil
		}
	}
	return reader{}, errSignedOut
}

func (g *gate) friendHandler(account string) func(base) http.Handler {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := g.friends[account]
	if h == nil {
		h = g.friend(account)
		g.friends[account] = h
	}
	return h
}

// sameOrigin says whether a request that may change something was sent
// from the reader's own pages. Browsers put Origin on every POST.
func sameOrigin(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	u, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && u.Host != "" && u.Host == r.Host
}

// wantsPage tells a person opening a page from a script or an app.
func wantsPage(r *http.Request) bool {
	return r.Method == http.MethodGet &&
		r.Header.Get("HX-Request") != "true" &&
		!strings.HasPrefix(r.URL.Path, apiPrefix) &&
		strings.Contains(r.Header.Get("Accept"), "text/html")
}

// refuse tells why the reader stays shut. The login helps only one who
// is signed out; trouble here or at Nøklar signs nobody out.
func (g *gate) refuse(w http.ResponseWriter, r *http.Request,
	err error) {
	g.refuseTo(w, r, err, r.URL.RequestURI())
}

// refuseTo is refuse, with another page to try again.
func (g *gate) refuseTo(w http.ResponseWriter, r *http.Request,
	err error, to string) {
	switch {
	case errors.Is(err, errSignedOut):
		turnAway(w, r, g.base(r))
	case errors.Is(err, errNotReader):
		g.sorryTo(w, r, http.StatusForbidden, "not a reader",
			"Denne kontoen har ikkje tilgang.", to)
	case errors.Is(err, errNoklar):
		if r.Context().Err() == nil { // else they hung up
			log.Printf("sign-in: %v", err)
		}
		g.sorryTo(w, r, http.StatusBadGateway,
			"the sign-in does not answer",
			"Innlogginga svarar ikkje no. Prøv att om litt.", to)
	default:
		log.Printf("sign-in: %v", err)
		g.sorryTo(w, r, http.StatusInternalServerError,
			"could not read who you are",
			"Noko gjekk gale på tenaren. Prøv att om litt.", to)
	}
}

// sorryTo says it on a page to a person, and in plain text to a program.
func (g *gate) sorryTo(w http.ResponseWriter, r *http.Request,
	status int, plain, words, to string) {
	if !wantsPage(r) {
		http.Error(w, plain, status)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	g.show(w, r, "sorry.html", map[string]any{"Words": words,
		"Leave": status == http.StatusForbidden,
		"To":    to})
}

// turnAway sends a page to the login and back again; anything else
// gets a plain 401.
func turnAway(w http.ResponseWriter, r *http.Request, b base) {
	to := b.veg("/login") + "?to=" + url.QueryEscape(r.URL.RequestURI())
	switch {
	case r.Header.Get("HX-Request") == "true":
		if r.Method != http.MethodGet {
			to = b.veg("/login")
		}
		w.Header().Set("HX-Redirect", to)
		w.WriteHeader(http.StatusUnauthorized)
	case wantsPage(r):
		http.Redirect(w, r, to, http.StatusSeeOther)
	default:
		http.Error(w, "log in", http.StatusUnauthorized)
	}
}

// localPath is p when it is a path in the reader, else the front page.
func localPath(p string) string {
	u, err := url.Parse(p)
	if err != nil || u.Scheme != "" || u.Host != "" ||
		!strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") ||
		strings.Contains(p, `\`) {
		return "/"
	}
	return p
}

func setCookie(w http.ResponseWriter, b base, token string, age int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token,
		Path: b.veg("/"), MaxAge: age, HttpOnly: true, Secure: true,
		SameSite: http.SameSiteLaxMode})
}

// --- logging in ---

func readBody(w http.ResponseWriter, r *http.Request, v any) bool {
	err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(v)
	if err != nil {
		http.Error(w, "invalid", http.StatusBadRequest)
	}
	return err == nil
}

// checkInvite tells whether a link still works, before the friend makes
// a passkey for nothing.
func (g *gate) checkInvite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Invite string `json:"invite"`
	}
	if !readBody(w, r, &in) {
		return
	}
	inv, ok := g.access.inviteByID(hashOf(in.Invite))
	if !ok {
		http.Error(w, "no such invite", http.StatusNotFound)
		return
	}
	svarJSON(w, map[string]string{"name": inv.Name})
}

// login trades a session from Gehør for one here.
func (g *gate) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Session string `json:"session"`
		Invite  string `json:"invite"`
	}
	if !readBody(w, r, &in) {
		return
	}
	account, err := g.accountOf(r.Context(), in.Session)
	if !errors.Is(err, errSignedOut) {
		// sessions at Gehør never expire: one that could not be
		// ended is something the person must be told
		if e := g.endAtGehoer(r.Context(), in.Session); e != nil {
			log.Printf("login: %v", e)
			w.Header().Set(stillInHeader, "1")
		}
	}
	if errors.Is(err, errSignedOut) {
		http.Error(w, "log in", http.StatusUnauthorized)
		return
	}
	if err != nil {
		log.Printf("login: %v", err)
		http.Error(w, "accounts do not answer", http.StatusBadGateway)
		return
	}
	who, ok := g.access.reader(account)
	if in.Invite != "" {
		who, err = g.access.redeem(in.Invite, account)
		ok = err == nil
		if err != nil && !errors.Is(err, errNoInvite) {
			log.Printf("login: %v", err)
		}
	}
	if !ok {
		http.Error(w, "not a reader", http.StatusForbidden)
		return
	}
	token, err := g.access.newSession(session{Account: who.Account})
	if err != nil {
		log.Printf("login: %v", err)
		http.Error(w, "could not save",
			http.StatusInternalServerError)
		return
	}
	setCookie(w, g.base(r), token, int(sessionLife/time.Second))
	w.WriteHeader(http.StatusNoContent)
}

var errSignedOut = errors.New("signed out")

// endAtGehoer ends the session at Gehør, which the login page got for
// this login and nothing else. It tries twice. A browser that goes
// away does not stop it.
func (g *gate) endAtGehoer(ctx context.Context, gs string) error {
	ctx = context.WithoutCancel(ctx)
	var err error
	for range 2 {
		var res *http.Response
		res, err = g.ask(ctx, http.MethodPost, "/logg-ut", gs)
		if err != nil {
			continue
		}
		res.Body.Close()
		if res.StatusCode == http.StatusNoContent {
			return nil
		}
		err = fmt.Errorf("logg-ut answered %s", res.Status)
	}
	return err
}

// accountOf asks Gehør whose session it is. Only a 401 means signed
// out. Anything else that goes wrong is Gehør's trouble (a file it
// could not read, a restart), so it is asked again after each pause.
// Sessions here are not touched by any of it: Gehør is asked at login
// only.
func (g *gate) accountOf(ctx context.Context, gs string) (string,
	error) {
	if !accountRE.MatchString(gs) { // a token has the same letters
		return "", errSignedOut
	}
	account, err := g.askAccount(ctx, gs)
	for _, pause := range g.pauses {
		if err == nil || errors.Is(err, errSignedOut) {
			break
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(pause):
		}
		account, err = g.askAccount(ctx, gs)
	}
	return account, err
}

func (g *gate) askAccount(ctx context.Context, gs string) (string,
	error) {
	res, err := g.ask(ctx, http.MethodGet, "/konto", gs)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return "", errSignedOut
	}
	var info struct {
		Account string `json:"konto"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 8<<10)).Decode(&info)
	if res.StatusCode != http.StatusOK || err != nil ||
		!accountRE.MatchString(info.Account) {
		return "", fmt.Errorf("konto answered %s", res.Status)
	}
	return info.Account, nil
}

func (g *gate) ask(ctx context.Context, method, path,
	gs string) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, method,
		g.accounts+path, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Authorization", "Bearer "+gs)
	return g.client.Do(r)
}

func (g *gate) show(w http.ResponseWriter, r *http.Request,
	name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := g.mal(g.base(r)).ExecuteTemplate(w, name, data); err != nil {
		log.Printf("mal %s: %v", name, err)
	}
}

// --- what a friend sees ---

// loadOwn reads what each reader has for themself from their folder:
// the owner's is the card folder, a friend's is decks/<account> in it.
// Anything new that belongs to one reader is loaded here, and is then
// per reader with no more ado.
func (b *Bibliotek) loadOwn(dir string) {
	b.kort = b.lesKortstokk(dir)
	b.vising = lesVisingar(dir)
	b.plass = lesLeseplassar(dir)
	b.inflections = readInflections(dir)
	b.drawer = readDrawer(dir)
}

// friendView is the library without the owner's EPUBs, and with the
// friend's own things. Only what is named here is shared: a field added
// to Bibliotek stays the owner's until it is added here too.
func (b *Bibliotek) friendView(dir string) *Bibliotek {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Printf("reader's folder: %v", err)
	}
	f := &Bibliotek{verk: b.verk, modell: b.friendModels(),
		stykke: append([]*tei.Stykke(nil), b.stykke...),
		etter:  b.etter, ordbok: b.ordbok, upphav: b.upphav,
		klient: b.klient, minne: b.minne, pakkar: b.pakkar,
		ahead: b.ahead, account: accountFriend,
		excerpts: b.excerpts, reader: filepath.Base(dir),
		dictionaries: b.dictionaries}
	f.loadOwn(dir)
	return f
}

// friendModels are the books a friend may fetch from the API: the same
// ones they can read here.
func (b *Bibliotek) friendModels() modellar {
	m := modellar{grammatikkId: b.modell[grammatikkId]}
	for _, s := range b.stykke {
		m[s.Id] = b.modell[s.Id]
	}
	return m
}

// friendRoutes are the pages a friend has, the grammar's too, with the
// friend's own things.
func (b *Bibliotek) friendRoutes(mal func(base) *template.Template,
	cards string) func(string) func(base) http.Handler {
	return func(account string) func(base) http.Handler {
		// one view for all addresses: it holds the friend's cards
		f := b.friendView(filepath.Join(cards, "decks", account))
		return perBase(func(g base) http.Handler {
			m := http.NewServeMux()
			f.ruter(m, mal(g), g)
			return m
		})
	}
}
