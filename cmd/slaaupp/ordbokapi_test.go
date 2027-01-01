package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUtanAksent(t *testing.T) {
	for ord, vil := range map[string]string{"gvòg": "gvog",
		"gvól": "gvol", "gvôr": "gvor", "gvé": "gve",
		"gvåø": "gvåø", "gvö": "gvö", "gva\u030a": "gvå"} {
		if u := utanAksent(ord); u != vil {
			t.Errorf("%s: %q, vil ha %q", ord, u, vil)
		}
	}
}

// ordbokapiProve er ein tenar som kastar ò, ó og ô, som den rette.
func ordbokapiProve(t *testing.T, artiklar map[string]string) {
	t.Helper()
	eigenBuffer(t)
	kast := strings.NewReplacer("ò", "", "ó", "", "ô", "")
	tenar := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			var s struct {
				Variables struct {
					Ord, Utan string
					Aksent    bool
				}
			}
			json.NewDecoder(r.Body).Decode(&s)
			svar := func(ord string) string {
				lite := strings.ToLower(ord)
				a := artiklar[kast.Replace(lite)]
				if a == "" {
					return "null"
				}
				return `{"word":"` + ord + `","articles":[` +
					a + `]}`
			}
			ut := `{"data":{"word":` + svar(s.Variables.Ord)
			if s.Variables.Aksent {
				ut += `,"utan":` + svar(s.Variables.Utan)
			}
			w.Write([]byte(ut + `}}`))
		}))
	gamal := ordbokapiEndepunkt
	ordbokapiEndepunkt = tenar.URL
	t.Cleanup(func() { tenar.Close(); ordbokapiEndepunkt = gamal })
}

func artikkel(id, klassa, tyding string, lemma ...string) string {
	var l []string
	for _, x := range lemma {
		l = append(l, `{"lemma":"`+x+`"}`)
	}
	return `{"id":` + id + `,"dictionary":"Nynorskordboka",` +
		`"wordClass":"` + klassa + `","flatDefinitions":[{"content":[` +
		`{"textContent":"` + tyding + `"}]}],"lemmas":[` +
		strings.Join(l, ",") + `]}`
}

// «gvòg» er adverbet, og korkje bokstaven «gvg» eller bindeordet «gvog».
func TestOrdMedAksent(t *testing.T) {
	ordbokapiProve(t, map[string]string{
		"gvg": artikkel("1", "Substantiv", "bokstav", "gvg"),
		"gvog": artikkel("2", "Konjunksjon", "bind saman", "gvog") +
			"," + artikkel("3", "Adverb", "attpaa", "gvòg", "gvog"),
	})
	for _, d := range []struct{ ord, vil string }{
		{"gvòg", "biord attpaa"},
		{"Gvòg", "biord attpaa"},
		// aksent for trykket: ingen artikkel hev «gvóg»
		{"gvóg", "bindeord bind saman, biord attpaa"},
		{"gvog", "bindeord bind saman, biord attpaa"},
		{"gvg", "namnord bokstav"},
		{"gvòl", ""},
	} {
		s, err := sokOrdbokapi(context.Background(), d.ord)
		if err != nil {
			t.Fatal(err)
		}
		var fekk []string
		for _, u := range s.Uppslag {
			fekk = append(fekk, u.Klassa.namn()+" "+
				u.Tydingar[0].Tekst)
		}
		if f := strings.Join(fekk, ", "); f != d.vil {
			t.Errorf("%s: %q, vil ha %q", d.ord, f, d.vil)
		}
		if d.ord == "gvòg" && len(s.Grunnformer) > 0 {
			t.Errorf("«gvog» er eit anna ord: %v", s.Grunnformer)
		}
	}
}

// Eit uttrykk er eit uppslag med tyding, so sida hev eit kort aa syna. Ein
// tom artikkel og eit uttrykk som ikkje finst, er baae «ikkje funne».
func TestUttrykk(t *testing.T) {
	ordbokapiProve(t, map[string]string{
		"på gvo nær":   artikkel("1", "Uttrykk", "slett ikkje", "på gvo nær"),
		"i det gvelve": artikkel("2", "Uttrykk", "", "i det gvelve"),
	})
	for _, d := range []struct{ ord, vil string }{
		{"på gvo nær", "slett ikkje"},
		{"på  gvo\nnær", "slett ikkje"},
		{"i det gvelve", ""},
		{"på gvo fjern", ""},
	} {
		s, err := sokOrdbokapi(context.Background(), d.ord)
		if err != nil {
			t.Fatal(err)
		}
		if d.vil == "" {
			if len(s.Bolkar)+len(s.Uppslag) > 0 ||
				s.Merknad != "ikkje funne" {
				t.Errorf("%q gav %+v", d.ord, s)
			}
			continue
		}
		matriser := byggMatriser(d.ord, "Aasen", s.Uppslag, nil)
		if len(s.Uppslag) != 1 || s.Uppslag[0].Klassa != klasseUttrykk ||
			s.Uppslag[0].Tydingar[0].Tekst != d.vil ||
			!hevKort(matriser) {
			t.Errorf("%q gav %+v", d.ord, s)
		}
	}
}

// Same ordet andre gongen kjem fraa disken, òg etter ein omstart.
func TestOrdbokapiPaaDisk(t *testing.T) {
	ordbokapiProve(t, map[string]string{
		"gvelv": artikkel("1", "Substantiv", "tak", "gvelv")})
	for range 2 {
		s, err := sokOrdbokapi(context.Background(), "gvelv")
		if err != nil || len(s.Uppslag) != 1 {
			t.Fatalf("%+v %v", s, err)
		}
		ordbokapiEndepunkt = "http://127.0.0.1:9"
	}
	if _, err := sokOrdbokapi(context.Background(), "ukjend"); err == nil {
		t.Error("ein feil vart til eit svar")
	}
}
