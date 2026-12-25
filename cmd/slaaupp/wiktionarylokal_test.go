package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"aasen/internal/kaikki"
)

// Uppdikta ord, i formi fraa kaikki.org.
const prøveKaikki = `{"word":"gvelfr","lang":"Old Norse","lang_code":"non","pos":"noun","etymology_templates":[{"name":"inh","args":{"1":"non","2":"gem-pro","3":"*gvelfaz"}}],"forms":[{"form":"","source":"declension","tags":["table-tags"]},{"form":"gvelfr","source":"declension","tags":["nominative","indefinite","singular"]},{"form":"gvelfum","source":"declension","tags":["dative","indefinite","plural"]}],"senses":[{"glosses":["vault <big>"],"tags":["masculine"]}]}
{"word":"snurpa","lang":"Old Norse","lang_code":"non","pos":"verb","forms":[{"form":"","source":"conjugation","tags":["table-tags"]},{"form":"snurpa","source":"conjugation","tags":["infinitive"]},{"form":"snurpr","source":"conjugation","tags":["indicative","present","singular","third-person"]},{"form":"snurp","source":"conjugation","tags":["present","second-person","singular"]},{"form":"","source":"conjugation","tags":["table-tags"]},{"form":"snurpask","source":"conjugation","tags":["infinitive"]},{"form":"snurpisk","source":"conjugation","tags":["indicative","present","singular","third-person"]}],"senses":[{"glosses":["to purse"]}]}
{"word":"gvek","lang":"Old Norse","lang_code":"non","pos":"pron","forms":[{"form":"","source":"declension","tags":["table-tags"]},{"form":"gvek","source":"declension","tags":["nominative","first-person","singular"]},{"form":"gvu","source":"declension","tags":["nominative","second-person","singular"]},{"form":"gvit","source":"declension","tags":["nominative","first-person","dual"]},{"form":"gver","source":"declension","tags":["nominative","first-person","plural"]}],"senses":[{"glosses":["I"]}]}
{"word":"gvelv","lang":"Norwegian Nynorsk","lang_code":"nn","pos":"noun","etymology_templates":[{"name":"inh","args":{"1":"nn","2":"non","3":"gvelfr"}}],"senses":[{"glosses":["a vault"]}]}
{"word":"Gvelv","lang":"Norwegian Nynorsk","lang_code":"nn","pos":"name","senses":[{"glosses":["a place"]}]}
{"word":"gver","lang":"Old Norse","lang_code":"non","pos":"noun","senses":[{"glosses":["accusative of gverr"]}]}
{"word":"gver","lang":"Old Norse","lang_code":"non","pos":"pron","etymology_templates":[{"name":"inh","args":{"1":"non","2":"gem-pro","3":"*gvaz"}}],"senses":[{"glosses":["who"]}]}`

func prøveWiktionary(t *testing.T) {
	t.Helper()
	prøveKaikkifil(t, prøveKaikki)
}

func prøveKaikkifil(t *testing.T, linor string) {
	t.Helper()
	eigenBuffer(t)
	var artiklar, indeks strings.Builder
	if _, err := kaikki.Write([]io.Reader{
		strings.NewReader(linor)}, &artiklar, &indeks); err != nil {
		t.Fatal(err)
	}
	stig := filepath.Join(t.TempDir(), "w.ndjson")
	for s, tekst := range map[string]string{
		stig: artiklar.String(), stig + ".idx": indeks.String()} {
		if err := os.WriteFile(s, []byte(tekst), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SLAAUPP_WIKTIONARY", stig)
	gamal := wiktionaryKlient
	t.Cleanup(func() { wiktionaryKlient = gamal })
	wiktionaryKlient = &http.Client{Transport: stengt{t}}
}

func TestWiktionaryPaaDisk(t *testing.T) {
	prøveWiktionary(t)
	valde, err := veljKjeldor("wiktionary", true)
	if err != nil {
		t.Fatal(err)
	}
	sok := func(ord string) Svar {
		svar, err := valde[0].spyr(context.Background(), ord)
		if err != nil {
			t.Fatal(err)
		}
		return svar
	}

	u := sok("gvelfr").Uppslag
	if len(u) != 2 || u[0].Maal != "norrønt" || u[0].Kjoen != "hankjøn" ||
		u[0].Tydingar[0].Tekst != "vault <big>" ||
		!slices.Equal(u[0].Former[datFleirUb], []string{"gvelfum"}) ||
		u[1].Upphav[0].Tekst != "arva frå urgermansk «*gvelfaz»" {
		t.Errorf("gvelfr: %+v", u)
	}

	// Upphavet stend paa pronomenet, og ikkje paa den fyrste ordklassa.
	for _, u := range sok("gver").Uppslag {
		if (len(u.Upphav) > 0) != (u.Klassa == klassePronomen &&
			len(u.Tydingar) == 0) {
			t.Errorf("gver: %+v", u)
		}
	}

	// Midmyndi er eit anna ord, og skal ikkje inn i tabellen.
	f := sok("snurpa").Uppslag[0].Former
	if !slices.Equal(f[presens], []string{"snurpr"}) ||
		!slices.Equal(f[pres3Eint], []string{"snurpr"}) ||
		!slices.Equal(f[imperativ], []string{"snurp"}) {
		t.Errorf("snurpa: %+v", f)
	}

	// Stor bokstav er eit anna ord, men berre naar det finst.
	for ord, skal := range map[string]string{"gvelv": "a vault",
		"Gvelv": "a place", "GVELFR": "vault <big>"} {
		b := sok(ord).Bolkar
		if len(b) == 0 || !strings.Contains(b[0].Linor[0], skal) {
			t.Errorf("%s: %+v", ord, b)
		}
	}
	if b := sok("tullball").Bolkar; len(b) != 0 {
		t.Errorf("tullball: %+v", b)
	}
}

func TestRotPaaDisk(t *testing.T) {
	prøveWiktionary(t)
	r, ja := rotPaaDisk("Old Norse", "gvelfr")
	if !ja || r.Kjoen != "hankjøn" || r.Tyding != "vault <big>" ||
		r.Vidare == "" || len(r.Former) == 0 {
		t.Errorf("gvelfr: %+v", r)
	}
	// Berre den personen ordet sjølv er, og ikkje totalet.
	r, _ = rotPaaDisk("Old Norse", "gvek")
	if len(r.Former) != 1 || !slices.Equal(r.Former[0].Celler[0],
		[]string{"gvek"}) || !slices.Equal(r.Former[0].Celler[2],
		[]string{"gver"}) {
		t.Errorf("gvek: %+v", r.Former)
	}
	// Eit maal fila ikkje hev, lyt nettet svara for.
	if _, ja := rotPaaDisk("Old Danish", "gvelfr"); ja {
		t.Error("svara for gamaldansk")
	}
}

// Naar Wiktionary ikkje svarar, kjem norrønt og nynorsk likevel, og
// svaret er merkt som seint.
func TestWiktionaryNaarNettetErBurte(t *testing.T) {
	prøveWiktionary(t)
	eigiVakt(t, time.Second, time.Minute)
	k := kjeldaMed(t, "wiktionary")
	k.sok = func(context.Context, string) (Svar, error) {
		return Svar{}, seinFeil{"stengt"}
	}
	svar := []Svar{{}}
	var err error
	svar[0], err = k.spyr(context.Background(), "gvelfr")
	if err != nil || !svar[0].Sein || len(svar[0].Bolkar) == 0 {
		t.Fatalf("%v %+v", err, svar[0])
	}

	// Norrønt-kolonna kjem fraa disken, endaa kjelda er sein.
	svar[0] = Svar{Sein: true, Norroentformer: []string{"gvelfr"}}
	norroentUmgangen(context.Background(), []kjelde{k}, svar, "gvelv")
	if len(svar[0].Uppslag) == 0 ||
		svar[0].Uppslag[0].Maal != "norrønt" {
		t.Errorf("norrønt: %+v", svar[0].Uppslag)
	}
}

// Disken svarar fyrst for sine maal, og nettet for resten. Eit ord disken
// ikkje hev, kjem framleis fraa nettet.
func TestDiskenFyreNettet(t *testing.T) {
	prøveWiktionary(t)
	const nett = `{"en":[
{"language":"Norwegian Nynorsk","partOfSpeech":"Noun","definitions":[{"definition":"from the net"}]},
{"language":"Swedish","partOfSpeech":"Noun","definitions":[{"definition":"swedish"}]}]}`
	for _, ord := range []string{"gvelv", "snorkel"} {
		gøymd(t, "wiktionary-tyding", ord, nett)
		gøymd(t, "wiktionary", ord, `{"parse":{"title":"`+ord+`"}}`)
	}
	for ord, skal := range map[string]string{
		"gvelv":   "1. a vault|1. swedish",
		"snorkel": "1. from the net|1. swedish",
	} {
		svar, err := sokWiktionary(context.Background(), ord)
		if err != nil {
			t.Fatal(err)
		}
		var fekk []string
		for _, b := range svar.Bolkar {
			if b.Yverskrift != "upphav" {
				fekk = append(fekk, b.Linor...)
			}
		}
		if f := strings.Join(fekk, "|"); f != skal {
			t.Errorf("%s: %q, venta %q", ord, f, skal)
		}
	}
}

// Kjeda kjem fraa disken naar det beste maalet ligg der, og nettet er
// ikkje spurt (prøveWiktionary stengjer det). Elles er ho med naar nettet
// ikkje svarar, og svaret er merkt.
func TestKjedeFraaDisken(t *testing.T) {
	prøveWiktionary(t)
	spyr := func(sporsmaal string) (int, string) {
		w := httptest.NewRecorder()
		kjedeVeg(w, httptest.NewRequest("GET", "/kjede?"+sporsmaal, nil))
		return w.Code, w.Body.String()
	}
	kode, s := spyr("ord=gvelv&maal=nynorsk,norrønt,Norwegian+Nynorsk")
	if kode != 200 || strings.Contains(s, "late") ||
		!strings.Contains(s, `"maal":"nynorsk","steg":[{"maal":"norrønt"`) ||
		strings.Count(s, `"ord":"gvelfr"`) != 1 {
		t.Errorf("%d %s", kode, s)
	}

	// Naar me byrjar med dansk, lyt nettet svara fyrst.
	ut, finst, nok := kjederPaaDisk("gvelv", "dansk,nynorsk")
	if nok || !finst || len(ut) != 1 {
		t.Errorf("dansk fyrst: %v %+v", nok, ut)
	}
	if ut, finst, nok = kjederPaaDisk("gvelv", ""); nok || finst ||
		ut != nil {
		t.Errorf("utan maal: %v %+v", nok, ut)
	}

	// Steget stend tvo gonger i fila, og kjeda stoggar der teksti gjeng
	// yver til eit anna ord.
	k := lesKjede(strings.Join(diskMalar(kaikki.Article{
		Etymology: []string{"{{inh+|nn|non|gvuk}}", "{{inh|nn|non|gvuk}}",
			"{{der|nn|gem-pro|*gvukaz}}", "{{der|nn|gml|gvuck}}"}}), " "))
	if len(k.Steg) != 2 || k.Steg[1].Ord != "*gvukaz" {
		t.Errorf("%+v", k.Steg)
	}
}

func TestKjedeNaarNettetIkkjeSvarar(t *testing.T) {
	prøveWiktionary(t)
	eigiVakt(t, time.Minute, time.Minute)
	fakeWiktionary(t, nil)
	wiktionaryKlient = &http.Client{Transport: nektar{}}
	for sporsmaal, vil := range map[string]int{
		"ord=gvelv&maal=dansk,nynorsk": 200, "ord=gvelv": 502,
		"ord=finst&maal=dansk,nynorsk": 502} {
		w := httptest.NewRecorder()
		kjedeVeg(w, httptest.NewRequest("GET", "/kjede?"+sporsmaal, nil))
		if w.Code != vil || (vil == 200) !=
			strings.Contains(w.Body.String(), `"late":true`) {
			t.Errorf("%s: %d %s", sporsmaal, w.Code, w.Body)
		}
	}
}

type nektar struct{}

func (nektar) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusTooManyRequests,
		Status: "429 Too Many Requests", Header: http.Header{},
		Body: http.NoBody, Request: r}, nil
}
