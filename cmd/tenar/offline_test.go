package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWithoutNetwork(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)

	// the list is the pages there are, under the front door's path
	var m medliste
	w := x.do("GET", "/offline/eiga", owner, "")
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Sidor) != 2 || m.Rev == "" {
		t.Errorf("%+v", m)
	}
	for _, s := range m.Sidor {
		s = strings.TrimPrefix(s, "/bibliotek")
		x.want(x.do("GET", s, owner, ""), 200)
	}
	for _, p := range []string{"/offline/eiga", "/offline/eiga/lookups",
		"/offline/finst-ikkje"} {
		x.want(x.do("GET", p, friend, ""), 404)
	}
	for _, p := range []string{"/sw.js", "/offline/eiga", "/cards/deck"} {
		x.want(x.do("GET", p, "", ""), 401)
	}

	w = x.do("GET", "/sw.js", friend, "")
	if s := w.Body.String(); !strings.Contains(s,
		`"/bibliotek/statisk/stil.css"`) ||
		!strings.HasPrefix(s, `var OPPSETT = {`) ||
		w.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("%.200s", s)
	}
}

// The lookups a book takes along, and what is said of the others.
func TestLookupsAlong(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	get := func() (m meduppslag) {
		w := x.do("GET", "/offline/eiga/lookups", owner, "")
		if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := get()
	if len(m.Ord) != 0 || m.Slag["non"] != "non" ||
		!strings.Contains(m.Vantar, ordplass) ||
		!strings.Contains(m.Vantar, "Ikkje i boka") {
		t.Errorf("%+v", m)
	}
}

func TestCardsAlong(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	x.want(x.do("POST", "/kort", owner,
		"slag=ord&bok=eiga&ord=Katten&tekst=Katten+s%C3%B8v"), 200)
	var b struct {
		Lesar, Tomt string
		Kort        []bunkekort
	}
	w := x.do("GET", "/cards/deck", owner, "")
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	if b.Lesar == "" || len(b.Kort) != 1 ||
		b.Kort[0].Id != "word:eiga:katten" ||
		!strings.Contains(b.Kort[0].Html, `data-val="katten"`) ||
		!strings.Contains(b.Tomt, "på nett att") {
		t.Errorf("%+v", b)
	}
}
