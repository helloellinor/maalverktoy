package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A Swedish word is explained in Swedish first, by the base form that
// Wiktionary gives: today's dictionary, then Dalin. English comes last.
func TestSwedishLookup(t *testing.T) {
	var asked []string
	refuse, silent, refuseBase := false, false, false
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/tyding":
			asked = append(asked, q.Get("ord")+" "+q.Get("kjelder"))
			switch {
			case silent:
				io.WriteString(w, `{"kjelder":[{"kjelde":"dalin",`+
					`"uppslag":[{"lemma":"gvicka","klassa":"namnord",`+
					`"ordbok":"Dalin","tydingar":["Liten gva."]}]}],`+
					`"late":["svenska"]}`)
			case q.Get("ord") == "gvicka":
				io.WriteString(w, `{"kjelder":[{"kjelde":"dalin",`+
					`"uppslag":[{"lemma":"gvicka","klassa":"namnord",`+
					`"ordbok":"Dalin","tydingar":["Liten gva."]}]},`+
					`{"kjelde":"svenska",`+
					`"uppslag":[{"lemma":"gvicka",`+
					`"klassa":"gjerningord","ordbok":"SAOL",`+
					`"tydingar":["laga gvor"]},{"lemma":"gvicka",`+
					`"klassa":"namnord","ordbok":"Svensk ordbok",`+
					`"tydingar":["en liten gva"],`+
					`"doeme":[["en gvicka med gvor"]]}]}]}`)
			default:
				io.WriteString(w, `{"kjelder":[]}`)
			}
		case "/wiktionary":
			if q.Get("lang") == "" {
				t.Errorf("lang: %s", r.URL)
			}
			switch {
			case refuse, refuseBase && q.Get("word") == "gvicka":
				http.Error(w, "", http.StatusServiceUnavailable)
			case q.Get("word") == "gvickan":
				io.WriteString(w, `{"sv":[{"partOfSpeech":"Noun",`+
					`"definitions":[{"definition":"definite of `+
					`<span class='form-of-definition-link'>`+
					`gvicka</span>"}]}]}`)
			case q.Get("word") == "gvicka":
				io.WriteString(w, `{"sv":[{"partOfSpeech":"Noun",`+
					`"definitions":[{"definition":"a small gva"}]}]}`)
			default:
				w.WriteHeader(http.StatusNoContent)
			}
		default:
			io.WriteString(w, `{}`)
		}
	}))
	defer s.Close()
	b := &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{}}
	look := func(word, lang string) Ordside {
		b.minne.ord, asked = map[string]Ordside{}, nil
		return b.lookUpForeign(context.Background(), word, lang)
	}

	p := look("gvickan", "sv")
	if sources(p) != "svenska dalin wiktionary" || p.Late {
		t.Fatalf("%+v", p)
	}
	u := p.Kjelder[0].Uppslag
	if u[0].Tydingar[0] != "en liten gva" || len(u[0].Doeme) != 1 {
		t.Errorf("Svensk ordbok is not first: %+v", u)
	}
	if l := strings.Join(asked, ","); l != "gvicka svenska,dalin" {
		t.Errorf("asked for %s", l)
	}
	if pl := p.Plator(); pl[0].Tyding != "en liten gva" {
		t.Errorf("on the card: %+v", pl[0])
	}
	if p = look("gvickan", "en"); len(asked) > 0 {
		t.Errorf("an English word asked for %v", asked)
	}

	silent = true
	if p = look("gvickan", "sv"); !p.Late ||
		sources(p) != "dalin wiktionary" {
		t.Errorf("svenska.se was silent: %+v", p)
	}
	silent, refuse = false, true
	if p = look("gvicka", "sv"); !p.Late || p.Feil != "" ||
		sources(p) != "svenska dalin" {
		t.Errorf("Wiktionary refused: %+v", p)
	}
	refuse, refuseBase = false, true
	if p = look("gvickan", "sv"); !p.Late || p.Form != "gvicka" ||
		sources(p) != "svenska dalin" {
		t.Errorf("Wiktionary gave the base form, and no more: %+v", p)
	}
	refuse = true
	if p = look("gvok", "sv"); p.Feil != noAnswer {
		t.Errorf("no one knew it, and one refused: %+v", p)
	}
}

func sources(p Ordside) string {
	var ut []string
	for _, k := range p.Kjelder {
		ut = append(ut, k.Kjelde)
	}
	return strings.Join(ut, " ")
}

// Stored answers that lack the Swedish dictionary, or have an origin that
// runs forward in time, are asked for again.
func TestOldForeignAnswers(t *testing.T) {
	wiki := []Ordkjelda{{Kjelde: "wiktionary"}}
	both := append([]Ordkjelda{{Kjelde: "svenska"}}, wiki...)
	if !withoutOwn("sv|gvicka", Ordside{Kjelder: wiki}) ||
		withoutOwn("sv|gvicka", Ordside{Kjelder: both}) ||
		withoutOwn("en|gvick", Ordside{Kjelder: wiki}) {
		t.Error("withoutOwn")
	}
	old := Kjedeledd{Maal: "norrønt", Ord: "gvika"}
	oldest := Kjedeledd{Maal: "urgermansk", Ord: "*gvikaz"}
	if !(Ordside{Kjede: []Kjedeledd{oldest, old}}).turnsBack() ||
		(Ordside{Kjede: []Kjedeledd{old, oldest}}).turnsBack() ||
		!(Ordside{Chains: map[string][]Kjedeledd{
			"namnord": {oldest, old}}}).turnsBack() {
		t.Error("turnsBack")
	}
}
