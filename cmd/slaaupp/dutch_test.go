package main

import (
	"encoding/json"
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

// Invented words, in the shape of kaikki.org.
const dutchSample = `{"word":"gvuis","lang":"Dutch","lang_code":"nl","pos":"noun","etymology_number":1,"etymology_templates":[{"name":"inh","args":{"1":"nl","2":"dum","3":"gvuus"}}],"forms":[{"form":"gvuizen","tags":["plural"]},{"form":"gvuisje","tags":["diminutive","neuter"]},{"form":"gvuys","tags":["alternative","obsolete"]}],"senses":[{"glosses":["a gvouse"],"tags":["neuter"],"examples":[{"text":"Een klein gvuis."}]}]}
{"word":"gvelv","lang":"Dutch","lang_code":"nl","pos":"noun","etymology_templates":[{"name":"compound","args":{"1":"nl","2":"gve","3":"lv"}}],"senses":[{"glosses":["a Dutch thing"],"tags":["masculine","feminine"]}]}
{"word":"gvor","lang":"Dutch","lang_code":"nl","pos":"noun","senses":[{"glosses":["only Dutch"],"tags":["masculine"]},{"glosses":["a mass"],"tags":["neuter"]}]}
{"word":"opgvaan","lang":"Dutch","lang_code":"nl","pos":"verb","forms":[{"form":"","source":"conjugation","tags":["table-tags"]},{"form":"opgvaan","source":"conjugation","tags":["infinitive"]},{"form":"gvaat op","source":"conjugation","tags":["main-clause","present","second-person","singular"]},{"form":"gva op","source":"conjugation","tags":["main-clause","present","second-person","singular"]},{"form":"gvaat op","source":"conjugation","tags":["formal","main-clause","present","second-person","singular"]},{"form":"opgvaat","source":"conjugation","tags":["present","singular","subordinate-clause","third-person"]},{"form":"gvaat op","source":"conjugation","tags":["main-clause","present","singular","third-person"]},{"form":"gving op","source":"conjugation","tags":["main-clause","past","singular","third-person"]},{"form":"gvinge op","source":"conjugation","tags":["archaic","past","singular","subjunctive"]},{"form":"opgegvaan","source":"conjugation","tags":["participle","past"]}],"senses":[{"glosses":["to get up"]}]}
{"word":"gvooi","lang":"Dutch","lang_code":"nl","pos":"adj","forms":[{"form":"","source":"declension","tags":["table-tags"]},{"form":"gvooi","source":"declension","tags":["adverbial","positive","predicative"]},{"form":"gvooier","source":"declension","tags":["adverbial","comparative","predicative"]},{"form":"het gvooist","source":"declension","tags":["adverbial","predicative","superlative"]},{"form":"gvooie","source":"declension","tags":["definite","positive"]},{"form":"gvoois","source":"declension","tags":["partitive","positive"]}],"senses":[{"glosses":["pretty"]}]}`

func sampleDutch(t *testing.T) {
	t.Helper()
	prøveWiktionary(t)
	var articles, index strings.Builder
	if _, err := kaikki.Write([]io.Reader{strings.NewReader(dutchSample)},
		&articles, &index); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(filepath.Dir(os.Getenv("SLAAUPP_WIKTIONARY")),
		dutchFile)
	for p, s := range map[string]string{path: articles.String(),
		path + ".idx": index.String()} {
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// askDutch asks /wiktionary. The website is closed, so the disk answers.
func askDutch(t *testing.T, word string) wiktionaryArtikkel {
	t.Helper()
	w := httptest.NewRecorder()
	wiktionaryRoute(time.Second)(w, httptest.NewRequest("GET",
		"/wiktionary?lang=nl&word="+word, nil))
	var all map[string][]wiktionaryArtikkel
	if err := json.Unmarshal(w.Body.Bytes(), &all); err != nil ||
		len(all["nl"]) != 1 {
		t.Fatalf("%s: %d %s", word, w.Code, w.Body)
	}
	return all["nl"][0]
}

func rowText(rows []formRow) string {
	var out []string
	for _, r := range rows {
		out = append(out, strings.TrimSpace(r.Group+" "+r.Name)+": "+
			strings.Join(r.Forms, "/"))
	}
	return strings.Join(out, "; ")
}

func TestDutchEntry(t *testing.T) {
	sampleDutch(t)
	for word, want := range map[string][3]string{
		"gvuis": {"het", "eintal: gvuis; fleirtal: gvuizen; " +
			"diminutiv: gvuisje", ""},
		"gvelv": {"de", "", ""},
		"gvor":  {"de/het", "", ""},
		"opgvaan": {"", "infinitiv: opgvaan; presens: gvaat op/opgvaat; " +
			"preteritum: gving op; perfektum partisipp: opgegvaan",
			"presens jij: gvaat op/gva op; presens u: gvaat op; " +
				"presens hij: gvaat op/opgvaat; " +
				"gamal konjunktiv preteritum: gvinge op; " +
				"partisipp perfektum: opgegvaan"},
		"gvooi": {"", "positiv: gvooi; med -e: gvooie; " +
			"komparativ: gvooier; superlativ: gvooist",
			"positiv åleine: gvooi; positiv bunde: gvooie; " +
				"positiv etter iets: gvoois; komparativ åleine: gvooier; " +
				"superlativ åleine: het gvooist"},
	} {
		a := askDutch(t, word)
		got := [3]string{a.Article, rowText(a.Key), rowText(a.Table)}
		if got != want {
			t.Errorf("%s:\n got %q\nwant %q", word, got, want)
		}
	}
	a := askDutch(t, "gvuis")
	if a.Gender != "inkjekjøn" || len(a.Chain) != 1 ||
		a.Chain[0].Maal != "mellomnederlandsk" ||
		a.Definitions[0].ParsedExamples[0].Example != "Een klein gvuis." {
		t.Errorf("gvuis: %+v", a)
	}
}

// A Norwegian word that is Dutch too must still be asked for in the
// Norwegian sources: the disk does not have all of it.
func TestDutchDoesNotAnswerForNorwegian(t *testing.T) {
	sampleDutch(t)
	// hevGrannar wants Danish in the file.
	prøveKaikkifilDutch(t)
	if _, ok := wiktionaryRaatt("nl", "gvor"); !ok {
		t.Fatal("the Dutch file is not read")
	}
	if wiktionaryHeil("gvor") {
		t.Error("gvor is only Dutch, and the website is not asked")
	}
	if !wiktionaryHeil("gvelv") {
		t.Error("gvelv is Nynorsk too, and the disk has it")
	}
	// And the website's Bokmål is what the source answers with.
	gøymd(t, "wiktionary-tyding", "gvor", `{"en":[
{"language":"Norwegian Bokmål","partOfSpeech":"Noun","definitions":[{"definition":"a Norwegian thing"}]},
{"language":"Dutch","partOfSpeech":"Noun","definitions":[{"definition":"only Dutch"}]}]}`)
	gøymd(t, "wiktionary", "gvor", `{"parse":{"title":"gvor"}}`)
	k := kjeldaMed(t, "wiktionary")
	svar, err := k.spyr(t.Context(), "gvor")
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, b := range svar.Bolkar {
		lines = append(lines, b.Yverskrift)
		lines = append(lines, b.Linor...)
	}
	if s := strings.Join(lines, "|"); !strings.Contains(s,
		"a Norwegian thing") || strings.Contains(s, "Dutch") {
		t.Errorf("gvor: %s", s)
	}
}

// prøveKaikkifilDutch puts a Danish word in the Nordic file, and leaves the
// Dutch one beside it.
func prøveKaikkifilDutch(t *testing.T) {
	t.Helper()
	var articles, index strings.Builder
	if _, err := kaikki.Write([]io.Reader{strings.NewReader(prøveKaikki +
		"\n" + `{"word":"gvane","lang":"Danish","lang_code":"da","pos":"noun","senses":[{"glosses":["a gvane"]}]}`)},
		&articles, &index); err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("SLAAUPP_WIKTIONARY")
	for p, s := range map[string]string{path: articles.String(),
		path + ".idx": index.String()} {
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// The origin comes from the disk, also when the word is only its parts, and
// Dutch is not in the origin of a Norwegian word.
func TestDutchChain(t *testing.T) {
	sampleDutch(t)
	chains, there, enough := kjederPaaDisk("gvuis", "nederlandsk,Dutch")
	if !there || !enough || len(chains) != 1 ||
		chains[0].Steg[0].Ord != "gvuus" {
		t.Errorf("gvuis: %v %v %+v", there, enough, chains)
	}
	if _, _, enough = kjederPaaDisk("gvelv",
		"nederlandsk,Dutch"); !enough {
		t.Error("gvelv: the website is asked for what the disk has")
	}
	chains, _, _ = kjederPaaDisk("gvelv", "nynorsk,norrønt")
	if slices.ContainsFunc(chains, func(k Kjede) bool {
		return k.Maal == "nederlandsk"
	}) || len(chains) != 1 {
		t.Errorf("nynorsk: %+v", chains)
	}
	w := httptest.NewRecorder()
	kjedeVeg(w, httptest.NewRequest(http.MethodGet,
		"/kjede?ord=gvor&maal=nederlandsk,Dutch", nil))
	if w.Code != 200 || strings.Contains(w.Body.String(), "late") {
		t.Errorf("gvor: %d %s", w.Code, w.Body)
	}
}
