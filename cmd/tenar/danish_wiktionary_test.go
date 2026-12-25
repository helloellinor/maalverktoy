package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Wiktionary vert berre spurd um eit dansk ord naar alle dei andre hev
// svara og ingi av deim hev ei tyding.
func TestWiktionaryForDanishWithoutMeaning(t *testing.T) {
	const bare = `{"kjelde":"dansk","linor":["Ordbog  gvuden  sb."]}`
	const full = `{"kjelde":"dansk","uppslag":[{"lemma":"gvuden",` +
		`"klassa":"preposisjon","tydingar":["utan"]}]}`
	var tyding, mark string
	var asked, refuse atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		switch r.URL.Path {
		case "/danish":
			io.WriteString(w, `{"lemmas":[`+
				`{"lemma":"gvuden","class":"bindeord"},`+
				`{"lemma":"gvuden","class":"preposisjon"}]}`)
		case "/tyding":
			io.WriteString(w, tyding)
		case "/wiktionary":
			asked.Add(1)
			mark = r.Header.Get("X-Prefetch")
			if refuse.Load() > 0 {
				http.Error(w, "", http.StatusServiceUnavailable)
				return
			}
			io.WriteString(w, `{"nn":[{"partOfSpeech":"Preposition",`+
				`"definitions":[{"definition":"wrong"}]}],"da":[`+
				`{"partOfSpeech":"Noun","definitions":`+
				`[{"definition":"a thing"}]},`+
				`{"partOfSpeech":"Conjunction","definitions":`+
				`[{"definition":"<b>without</b>"}]}]}`)
		default:
			io.WriteString(w, `{}`)
		}
	}))
	defer s.Close()
	b := &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{}}
	look := func(answer string, st stage) (Ordside, int32) {
		b.minne.ord = map[string]Ordside{}
		asked.Store(0)
		tyding = answer
		s := b.lookUp(context.Background(), "gvuden", "ibsen", st)
		return s, asked.Load()
	}
	if s, n := look(`{"kjelder":[`+full+`]}`, wholeStage); n != 0 ||
		s.Late {
		t.Errorf("hadde ei tyding, spurde %d: %+v", n, s)
	}
	if s, n := look(`{"kjelder":[`+bare+`],"late":["naob"]}`,
		wholeStage); n != 0 || !s.Late {
		t.Errorf("NAOB vanta, spurde %d: %+v", n, s)
	}
	for _, st := range []stage{firstStage, quickStage, aheadStage} {
		if _, n := look(`{"kjelder":[`+bare+`]}`, st); n != 0 {
			t.Errorf("%+v spurde Wiktionary", st)
		}
	}
	page, n := look(`{"kjelder":[`+bare+`]}`, wholeStage)
	if pl := page.Plator(); n != 1 || page.Late || len(pl) != 1 ||
		pl[0].Tyding != "without" || pl[0].Klassa != "bindeord" ||
		pl[0].Kjelda != "Wiktionary" {
		t.Errorf("spurde %d: %+v", n, page)
	}
	// Trykkjer nokon paa ordet, kjem han med naar telefonen spyr att.
	b.minne.ord = map[string]Ordside{}
	_, l := askWhole(t, b, `{"book":"peer","form":"gvuden"}`)
	if e := l.Entries[len(l.Entries)-1]; e.Src != "wiktionary" ||
		e.Senses[0] != "without" {
		t.Errorf("trykt: %+v", l)
	}
	// Segjer han nei, er svaret seint.
	refuse.Store(1)
	if s, n := look(`{"kjelder":[`+bare+`]}`, wholeStage); n != 1 ||
		!s.Late || mark != "" {
		t.Errorf("nei: spurde %d: %+v", n, s)
	}
	// Paa fyrehand vert han ikkje spurd.
	asked.Store(0)
	b.minne.ord = map[string]Ordside{}
	mux := http.NewServeMux()
	b.apiruter(mux)
	r := httptest.NewRequest("POST", "/api/v1/lookup",
		strings.NewReader(`{"book":"peer","form":"gvuden"}`))
	r.Header.Set("X-Prefetch", "1")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Header().Get("X-Late") != "1" || asked.Load() != 0 ||
		!strings.Contains(w.Body.String(), `"late":true`) {
		t.Errorf("%v %q %s", w.Header(), mark, w.Body)
	}
	// Dei gamle svari utan tyding vert spurde um att.
	old := page
	old.Utg, old.Kjelder = 8, page.Kjelder[:1]
	if liftEdition("ibsen|gvuden", old) != 8 ||
		liftEdition("ibsen|gvuden", Ordside{Utg: 8}) != ordutgaave {
		t.Error("utgaava")
	}
}
