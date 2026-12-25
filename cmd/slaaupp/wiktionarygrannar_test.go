package main

import (
	"context"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// prøveGrannar er dansk, svensk og islandsk attaat prøveKaikki.
const prøveGrannar = prøveKaikki + `
{"word":"gvelv","lang":"Danish","lang_code":"da","pos":"noun","etymology_templates":[{"name":"inh","args":{"1":"da","2":"non","3":"gvelfr"}}],"senses":[{"glosses":["a danish vault"]}]}
{"word":"gvelve","lang":"Danish","lang_code":"da","pos":"noun","senses":[{"glosses":["plural of gvelv"],"form_of":[{"word":"gvelv"}]}]}
{"word":"Gvi","lang":"Danish","lang_code":"da","pos":"character","senses":[{"glosses":["a letter"]}]}
{"word":"gvalva","lang":"Swedish","lang_code":"sv","pos":"verb","senses":[{"glosses":["to <vault>"]}]}
{"word":"gvelva","lang":"Icelandic","lang_code":"is","pos":"verb","forms":[{"form":"gvelvdi","tags":["indicative","past","singular","third-person"]},{"form":"gvelft","tags":["supine"]},{"form":"","source":"conjugation","tags":["table-tags"]},{"form":"gvelvi","source":"conjugation","tags":["error-unrecognized-form","singular"]}],"senses":[{"glosses":["to vault"]}]}`

// Hev fila ordet, vert ikkje nettet spurt, og svaret er ikkje seint.
// prøveKaikkifil stengjer nettet.
func TestNettetIkkjeSpurtNaarFilaHevOrdet(t *testing.T) {
	prøveKaikkifil(t, prøveGrannar)
	k := kjeldaMed(t, "wiktionary")
	for ord, skal := range map[string]string{
		"gvelv":  "1. a vault|1. a danish vault",
		"gvelve": "1. plural of gvelv", "Gvalva": "1. to <vault>",
	} {
		svar, err := k.spyr(context.Background(), ord)
		var fekk []string
		for _, b := range svar.Bolkar {
			if b.Yverskrift != "upphav" {
				fekk = append(fekk, b.Linor...)
			}
		}
		if f := strings.Join(fekk, "|"); err != nil || svar.Sein || f != skal {
			t.Errorf("%s: %v %q, venta %q", ord, err, f, skal)
		}
	}
	svar, _ := k.spyr(context.Background(), "gvelva")
	f := svar.Uppslag[0].Former
	if !slices.Equal(f[infinitiv], []string{"gvelva"}) ||
		!slices.Equal(f[preteritum], []string{"gvelvdi"}) ||
		!slices.Equal(f[supinum], []string{"gvelft"}) || f[presens] != nil {
		t.Errorf("gvelva: %+v", f)
	}
	// «gvi» er ikkje bokstaven «Gvi», so der lyt nettet svara.
	if wiktionaryHeil("gvi") || !wiktionaryHeil("Gvi") ||
		wiktionaryHeil("tullball") {
		t.Error("gvi, Gvi eller tullball")
	}
	// Ei gamal fil, med berre norrønt og nynorsk, er ikkje nok.
	prøveWiktionary(t)
	if wiktionaryHeil("gvelv") {
		t.Error("gamal fil")
	}
}

// Er sida gøymd, er dei maali fila ikkje hev, framleis med.
func TestGøymdSidaGjevDeiHineMaali(t *testing.T) {
	prøveKaikkifil(t, prøveGrannar)
	gøymd(t, "wiktionary-tyding", "gvelv", `{"en":[
{"language":"Danish","partOfSpeech":"Noun","definitions":[{"definition":"from the net"}]},
{"language":"Faroese","partOfSpeech":"Noun","definitions":[{"definition":"faroese"}]}]}`)
	gøymd(t, "wiktionary", "gvelv", `{"parse":{"title":"gvelv"}}`)
	svar, err := kjeldaMed(t, "wiktionary").spyr(context.Background(), "gvelv")
	s := ""
	for _, b := range svar.Bolkar {
		s += strings.Join(b.Linor, "|")
	}
	if err != nil || !strings.Contains(s, "faroese") ||
		!strings.Contains(s, "a danish vault") ||
		strings.Contains(s, "from the net") {
		t.Errorf("%v %s", err, s)
	}
}

// Ordi knippet hev til Wiktionary, er gratis naar fila hev deim: dei kjem
// òg paa fyrehand, og tel ikkje i knippeSpurnader.
func TestKnippetSpyrDisken(t *testing.T) {
	prøveKaikkifil(t, prøveGrannar)
	k := kjeldaMed(t, "wiktionary")
	k.sok = func(_ context.Context, ord string) (Svar, error) {
		t.Errorf("spurde nettet um %s", ord)
		return Svar{}, nil
	}
	svar := make([]Svar, 1)
	knippeUmgangen(withPrefetch(context.Background(), true), []kjelde{k},
		svar, "gvelv", []Knippe{{Flid: 1, Islemma: "gvelva",
			Lemma: map[string][]string{"islandsk": {"gvelva"}}},
			{Flid: 2, Islemma: "tullball",
				Lemma: map[string][]string{"islandsk": {"tullball"}}}})
	if u := svar[0].Uppslag; len(u) != 1 || u[0].Lemma != "gvelva" {
		t.Errorf("%+v", u)
	}
}

func TestWiktionaryEittMaalFraaDisken(t *testing.T) {
	prøveKaikkifil(t, prøveGrannar)
	for sporsmaal, vil := range map[string]struct {
		kode  int
		tekst string
	}{
		"word=gvalva&lang=sv": {200, "to \\u0026lt;vault"},
		"word=gvelve&lang=da": {200, "form-of-definition-link"},
		"word=Gvalva&lang=sv": {204, ""}, // lesaren prøver «gvalva» so
	} {
		w := httptest.NewRecorder()
		wiktionaryRoute(nettfrist)(w,
			httptest.NewRequest("GET", "/wiktionary?"+sporsmaal, nil))
		if w.Code != vil.kode || !strings.Contains(w.Body.String(), vil.tekst) {
			t.Errorf("%s: %d %s", sporsmaal, w.Code, w.Body)
		}
	}
	for _, x := range [][2]string{{"de", "gvelv"}, {"", "gvelv"},
		{"da", "gvi"}, {"sv", "gvelv"}} {
		if _, ja := wiktionaryRaatt(x[0], x[1]); ja {
			t.Errorf("%v kom fraa disken", x)
		}
	}
}

func TestKjedeTilGrannarFraaDisken(t *testing.T) {
	prøveKaikkifil(t, prøveGrannar)
	if ut, nok := kjederPaaDisk("gvelv", "dansk,bokmål,nynorsk"); !nok ||
		len(ut) != 2 || ut[0].Maal != "dansk" {
		t.Errorf("gvelv: %v %+v", nok, ut)
	}
	// Ordet er der, men hev ingi kjeda: ei gøymd sida kann ha ei.
	if _, nok := kjederPaaDisk("gvelve", "dansk,bokmål"); !nok {
		t.Error("gvelve spurde nettet")
	}
	gøymd(t, "wiktionary", "gvelve", `{"parse":{"title":"gvelve"}}`)
	if _, nok := kjederPaaDisk("gvelve", "dansk,bokmål"); nok {
		t.Error("gvelve: den gøymde sida vart ikkje lesi")
	}
	// Er maalet til boki ikkje paa disken, vert nettet spurt.
	if _, nok := kjederPaaDisk("gvelv", "bokmål,dansk"); nok {
		t.Error("bokmål fyrst")
	}
}
