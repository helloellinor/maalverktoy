package endings

import (
	"strings"
	"testing"
)

// Ord med bindestrek fyre endingi hev streken sin sjølve. Ordi er dikta.
func TestHyphen(t *testing.T) {
	for _, c := range []struct {
		forms []string
		want  string
	}{
		{[]string{"SKJ", "SKJ-en", "SKJ-ar", "SKJ-ane"}, "-en, -ar, -ane"},
		{[]string{"fjee", "fjee-en", "fjee-ar", "fjee-ane"},
			"-en, -ar, -ane"},
		{[]string{"skjomre", "skjomra", "skjomrer", "skjomrene"},
			"-a, -er, -ene"},
	} {
		if got := Three("namnord", c.forms); got != c.want {
			t.Errorf("%s: %q, want %q", c.forms[0], got, c.want)
		}
	}
}

// Samansette av stutte, sterke verb vert skorne som verbet sjølv:
// «bergta» som «ta -r, tok, -tt». Dei linne verbi hev endingane sine.
func TestShortVerbs(t *testing.T) {
	for _, c := range []struct{ forms, want string }{
		// nynorsk
		{"ta tar tok tatt", "-r, tok, -tt"},
		{"bergta bergtar bergtok bergtatt", "-r, bergtok, -tt"},
		{"bergta bergtek bergtok bergteke", "bergtek, bergtok, bergteke"},
		{"oppdra oppdrar oppdrog oppdratt", "-r, oppdrog, -tt"},
		{"oppdra oppdreg oppdrog oppdrege",
			"oppdreg, oppdrog, oppdrege"},
		{"tilgje tilgjev tilgav tilgjeve", "-v, tilgav, -ve"},
		{"tilbe tilber tilbad tilbedt", "-r, tilbad, -dt"},
		{"småle småler smålo smålett", "-r, smålo, -tt"},
		{"opptre opptrer opptredde opptredd", "-r, -dde, -dd"},
		{"ikle ikler ikledde ikledd", "-r, -dde, -dd"},
		// bokmål
		{"bedra bedrar bedro bedradd", "-r, bedro, -dd"},
		{"inneha innehar innehadde innehatt", "-r, -dde, -tt"},
		{"utbe utber utba utbedt", "-r, utba, -dt"},
		{"utbre utbrer utbredte utbredt", "-r, -dte, -dt"},
		{"etterse etterser etterså ettersett", "-r, etterså, -tt"},
		{"fratre fratrer fratrådte fratrådt",
			"-r, fratrådte, fratrådt"},
		{"overgi overgir overga overgitt", "-r, overga, -tt"},
		// linne og lange sterke verb, som fyrr
		{"kaste kastar kasta kasta", "-ar, -a, -a"},
		{"kaste kaster kastet kastet", "-er, -et, -et"},
		{"leve lever levde levd", "-er, -de, -d"},
		{"breie breier breidde breitt", "-er, -dde, -tt"},
		{"vie vier vigde vigd", "-er, -gde, -gd"},
		{"beta betar beta beta", "-r, –, –"},
		{"skrive skriv skreiv skrive", "skriv, skreiv, –"},
		// dansk, svensk og norrønt
		{"kaste kaster kastede kastet", "-er, -ede, -et"},
		{"tilbede tilbeder tilbad tilbedt", "-er, tilbad, -t"},
		{"kalla kallar kallade kallad", "-r, -de, -d"},
		{"kalla kallar kallaði kallat", "-r, -ði, -t"},
	} {
		if got := Three("gjerningord", strings.Fields(c.forms)); got != c.want {
			t.Errorf("%s: %q, want %q", c.forms, got, c.want)
		}
	}
	// Same endingi i eit namnord er ikkje eit verb.
	if got := Three("namnord", []string{"kåpe", "kåpa", "kåper",
		"kåpene"}); got != "-a, -er, -ene" {
		t.Errorf("kåpe: %q", got)
	}
}

// Kvart samansett verb i Nynorskordboka og Bokmålsordboka som regelen
// raakar, skal sjaa ut som det stutte verbet sjølv.
func TestCompoundsAsTheirVerb(t *testing.T) {
	const (
		take = "an av berg del for fri føre gjen god gruppevald haug " +
			"hug hær inn ivare lån mis mot opp over til troll vald " +
			"vare ved"
		taken = "an av be berg del for fore fra fri gjen gjeninn " +
			"gjenopp god gruppevold haug hug hær iakt inn ivare lån " +
			"mis mot opp over på til troll unn ut ved vold"
		draw  = "av be bi for hand inn opp over på seig unn"
		drawn = "an av be bi for fore inn opp over på seig unn"
		give  = "an etter for form fri grunn hand med namn om opp " +
			"over pris skuld skyld til"
		laugh = "gap hegre hikste hån klukk skratt små stor"
	)
	for _, c := range []struct{ verb, before string }{
		// nynorsk
		{"ta tek tok teke", take},
		{"ta tar tok tatt", take},
		{"dra dreg drog drege", draw},
		{"dra drar drog dratt", draw},
		{"dra drar drog dradd", draw},
		{"gje gjev gav gjeve", give},
		{"be ber bad bede", "naud til"},
		{"be ber bad bedt", "naud til"},
		{"be ber bad bedd", "naud til"},
		{"le ler lo ledd", laugh},
		{"le ler lo lett", laugh},
		{"kle kler kledde kledd", "av bord for i"},
		{"kle kler kledde kledt", "av bord for i"},
		{"bre brer bredde bredd", "tjære tjøre"},
		{"gle gler gledde gledt", "gru"},
		{"tre trer tredde tredd", "frå opp til"},
		{"tre trer tredde trett", "frå opp til"},
		// bokmål
		{"ta tar tok tatt", taken},
		{"dra drar drog dratt", drawn},
		{"dra drar dro dratt", drawn},
		{"dra drar drog dradd", drawn},
		{"dra drar dro dradd", drawn},
		{"tre trer trådte trådt", "be fra fram frem inn opp over til"},
		{"ha har hadde hatt", "inne"},
	} {
		verb := strings.Fields(c.verb)
		short := strings.Split(Three("gjerningord", verb), ", ")
		for _, p := range strings.Fields(c.before) {
			var forms, want []string
			for _, f := range verb {
				forms = append(forms, p+f)
			}
			for _, s := range short {
				if !strings.HasPrefix(s, "-") {
					s = p + s
				}
				want = append(want, s)
			}
			got := Three("gjerningord", forms)
			if got != strings.Join(want, ", ") {
				t.Errorf("%s: %q, want %q", forms, got, want)
			}
		}
	}
}

// Kortet kann ha tvo former i same ruta, og merket fyre infinitiven.
func TestShortVerbWithChoices(t *testing.T) {
	got := Three("gjerningord · sterkt", []string{"å bedra",
		"bedrar eller bedreg", "bedrog eller bedro",
		"bedratt eller bedradd"})
	want := "-r eller bedreg, bedrog eller bedro, -tt eller -dd"
	if got != want {
		t.Errorf("%q, want %q", got, want)
	}
}
