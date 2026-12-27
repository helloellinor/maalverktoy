package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"aasen/internal/bok"
	"aasen/internal/epub"
)

// danishBooks er ei ordbok der «snig» er ein kvist paa norsk og fals paa
// dansk, og der det danske ordet heiter «snik» paa norsk. Alt er uppdikta.
func danishBooks(t *testing.T, danish bool) *Bibliotek {
	entry := func(lemma, class, gloss, origin string) string {
		return fmt.Sprintf(`{"lemma":%q,"klassa":%q,"tydingar":[%q],`+
			`"upphav":[%q]}`, lemma, class, gloss, origin)
	}
	words := map[string]string{
		"naob|snik": entry("snik", "namnord", "ein annan", "") + "," +
			entry("snik", "namnord", "fals", "norrønt sník"),
		"naob|snig":  entry("snig", "namnord", "kvist", "norrønt sníg"),
		"dansk|snig": entry("snig", "namnord", "falskhed", ""),
		"naob|snige": entry("snige", "gjerningord", "aa bøya", ""),
		"dansk|gvim": entry("gvim", "namnord", "ein ting", ""),
		"naob|gvem":  entry("gvem", "namnord", "tingen", ""),
		"dansk|gvar": entry("gvar", "pronomen", "enhver", ""),
		"dansk|gveg": entry("gveg", "pronomen", "den der taler", ""),
		"naob|gveg":  entry("gveg", "pronomen", "talaren", ""),
		"naob|gvår":  entry("gvår", "determinativ", "kvar ein", ""),
		"aasen|gvår": entry("gvår", "pronomen", "kvar", ""),
		"dansk|gvon": entry("gvon", "pronomen", "han der", "") + "," +
			entry("gvon", "determinativ", "den der", ""),
		"naob|gvon": entry("gvon", "pronomen", "han", "") + "," +
			entry("gvon", "determinativ", "den", ""),
		"ordbokapi|gvelv": entry("gvelv", "namnord", "tak", "") + "," +
			entry("gvelve", "gjerningord", "aa gvelva", ""),
	}
	lemmas := map[string]string{
		"gvar": `{"lemma":"gvar","class":"pronomen",` +
			`"norwegian":["gvår"]},{"lemma":"gveg",` +
			`"class":"pronomen","norwegian":["gveg"]}`,
		"gvon": `{"lemma":"gvon","class":"pronomen",` +
			`"norwegian":["gvon"]}`,
		"gvim": `{"lemma":"gvim","class":"namnord",` +
			`"norwegian":["gvem"]}`,
		"snig": `{"lemma":"snig","class":"namnord",` +
			`"norwegian":["snik","snig"]}`,
		"gvankesnigen": `{"lemma":"gvankesnig","class":"namnord",` +
			`"norwegian":["gvankesnik"]},{"lemma":"snig",` +
			`"class":"namnord","norwegian":["snik"],"tail":true}`,
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/danish":
			if !danish {
				http.NotFound(w, r)
				return
			}
			fmt.Fprintf(w, `{"lemmas":[%s]}`, lemmas[q.Get("word")])
		case "/tyding":
			var k []string
			for _, n := range strings.Split(q.Get("kjelder"), ",") {
				if e := words[n+"|"+q.Get("ord")]; e != "" {
					k = append(k, fmt.Sprintf(
						`{"kjelde":%q,"uppslag":[%s]}`,
						n, e))
				}
			}
			fmt.Fprintf(w, `{"kjelder":[%s]}`, strings.Join(k, ","))
		case "/kjede":
			if q.Get("ord") == "snig" {
				io.WriteString(w, `{"kjeder":[{"maal":`+
					`"dansk","steg":[{"maal":"norrønt",`+
					`"ord":"sník"}]}]}`)
				return
			}
			io.WriteString(w, `{}`)
		case "/soga":
			if q.Get("ord") == "gvim" {
				io.WriteString(w, `{"ord":"gvim","matriser":[`+
					`{"klassa":"namnord","kolonnor":[`+
					`{"maal":"bokmål"},{"maal":"dansk"}],`+
					`"radar":[{"namn":"eintal ubunde",`+
					`"bolk":"bøygning","ruter":[{},`+
					`{"tekst":"gvim"}]},{"namn":`+
					`"eintal bunde","bolk":"bøygning",`+
					`"ruter":[{},{"tekst":"gvimen"}]}]}]}`)
				return
			}
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(s.Close)
	return &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}
}

// Det danske ordet og den danske tydingi stend fyrst. Til hjelp kjem det
// norske ordet for det same, og ikkje det norske som ser likt ut.
func TestDanishWord(t *testing.T) {
	for _, word := range []string{"Snig", "gvankesnigen"} {
		s := danishBooks(t, true).slaaUpp(context.Background(), word,
			"", "ibsen")
		pl := s.Plator()
		if p := pl[0]; len(pl) != 1 || p.Lemma != "snig" ||
			p.Tyding != "falskhed" || p.Kjelda != "Danske ordbøker" ||
			len(p.Steg) != 2 || p.Steg[0].Ord != "sník" {
			t.Errorf("%s: %+v", word, pl)
		}
		if s.grunnform() != "snig" || s.Norwegian != "snik" {
			t.Errorf("%s: %q, %q", word, s.Form, s.Norwegian)
		}
		if k := s.Kjelder; len(k) != 2 || k[0].Kjelde != "dansk" ||
			k[1].Uppslag[0].Lemma != "snik" {
			t.Errorf("%s: %+v", word, k)
		}
		// Utan ei dansk tyding forklaarar den norske det danske ordet.
		s.Kjelder = s.Kjelder[1:]
		if p := s.Plator()[0]; p.Lemma != "snig" || p.Tyding != "fals" {
			t.Errorf("%s: %+v", word, p)
		}
	}
}

// Danske ordbøker kallar «min» pronomen, og norske determinativ. Det er det
// same ordet, og stend paa éi fana med den danske tydingi fyrst. «jeg», som
// òg er eit svar paa «min», held fram som pronomen, og eit ord som er baae
// delar paa dansk, vert ikkje rørt.
func TestOneTabForAPossessive(t *testing.T) {
	b := danishBooks(t, true)
	tabs := func(word string) (ut string, s Ordside) {
		s = b.slaaUpp(context.Background(), word, "", "ibsen")
		for _, p := range s.Plator() {
			ut += p.Klassa + " " + p.Lemma + " " + p.Tyding + "; "
		}
		return ut, s
	}
	got, s := tabs("gvar")
	if got != "determinativ gvar enhver; pronomen gveg den der taler; " {
		t.Error(got)
	}
	if s.Heads["determinativ"] != (danishHead{"gvar", "gvår"}) ||
		s.Heads["pronomen"] != (danishHead{"gveg", "gveg"}) {
		t.Errorf("%+v", s.Heads)
	}
	n := 0
	for _, k := range s.Kjelder {
		for _, u := range k.Uppslag {
			if u.Klassa == "determinativ" {
				n++
			}
		}
	}
	if n != 3 { // den danske, NAOB og Aasen
		t.Errorf("%d uppslag under determinativ: %+v", n, s.Kjelder)
	}
	if s.savedSplit() {
		t.Error("eit nytt svar vert rekna for gamalt")
	}
	if got, s = tabs("gvon"); got != "pronomen gvon han der; "+
		"determinativ gvon den der; " || s.savedSplit() {
		t.Error(got)
	}
}

// Eit gøymt svar med «min» paa tvo faner vert henta att ved neste trykk,
// med upphavet.
func TestSavedPossessiveIsFetchedAgain(t *testing.T) {
	saved := func(danish string) string {
		return `{"Utg":10,"Lemmas":["min"],"Heads":{"pronomen":` +
			`{"danish":"min"},"determinativ":{"danish":"min"}},` +
			`"History":{"edition":3},"Kjelder":[{"kjelde":"dansk",` +
			`"uppslag":[` + danish + `]}]}`
	}
	const pronoun = `{"lemma":"min","klassa":"pronomen"}`
	path := filepath.Join(t.TempDir(), "uppslag.json")
	if err := os.WriteFile(path, []byte(`{"ibsen|min":`+saved(pronoun)+
		`,"ibsen|den":`+saved(pronoun+
		`,{"lemma":"min","klassa":"determinativ"}`)+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := readStore(path, time.Hour)
	if s, _ := m.hent("ibsen|min"); s.heil() || s.History.Edition != 0 {
		t.Errorf("%+v", s)
	}
	if s, _ := m.hent("ibsen|den"); !s.heil() {
		t.Errorf("%+v", s)
	}
}

// Den danske bøygningi er fremst, og dei norske stend attum.
func TestDanishFormsFirst(t *testing.T) {
	row := func(name string, cells ...[]string) SogaRad {
		return SogaRad{Namn: name, Ruter: cells}
	}
	norsk := Soga{Upphav: []SogaUpphav{{Klassa: "namnord", Ord: "snik"}},
		Boygning: []SogaTabell{{Klassa: "namnord · hankjøn",
			Spaltor: []string{"nynorsk", "dansk"},
			Former:  []string{"snik", "snikar"},
			Radar: []SogaRad{row("eintal", []string{"snik"}, nil),
				row("fleirtal", []string{"snikar"}, nil)}}}}
	dansk := Soga{Boygning: []SogaTabell{{Klassa: "namnord",
		Spaltor: []string{"bokmål", "dansk"}, Radar: []SogaRad{
			row("eintal", []string{"feil"}, []string{"snig"}),
			row("eigeform", nil, []string{"snigs"})}}}}
	s := norsk.withDanish(map[string]classStory{
		"namnord": {class: "snig", soga: dansk, ok: true}})
	b := s.Boygning[0]
	got := strings.Join(b.Spaltor, " ") + "; " + strings.Join(b.Former, " ")
	for _, r := range b.Radar {
		got += fmt.Sprint("; ", r.Namn, r.Ruter)
	}
	if got != "dansk nynorsk; snig snigs; eintal[[snig] [snik]]; "+
		"eigeform[[snigs] []]; fleirtal[[] [snikar]]" {
		t.Error(got)
	}
	if s.Upphav[0].Ord != "snig" || norsk.Upphav[0].Ord != "snik" ||
		norsk.Boygning[0].Spaltor[0] != "nynorsk" {
		t.Errorf("%+v", s.Upphav)
	}
}

// Danske former av eit anna ord skal aldri standa under ordet.
func TestDanishFormsAreOfTheWord(t *testing.T) {
	table := func(class string, langs []string, rows ...[][]string,
	) SogaTabell {
		t := SogaTabell{Klassa: class, Spaltor: langs}
		for i, r := range rows {
			t.Radar = append(t.Radar, SogaRad{Ruter: r,
				Namn: []string{"eintal ubunde", "eintal bunde",
					"fleirtal ubunde"}[i]})
		}
		return t
	}
	da, both := []string{"dansk"}, []string{"dansk", "nynorsk"}
	for _, c := range []struct {
		name, class, word string
		own, danish       []SogaTabell
		want              string
	}{
		{"same place in every cell", "namnord", "flås", nil,
			[]SogaTabell{table("namnord", da, [][]string{{"flå", "flås"}},
				[][]string{{"flåen", "flåsen"}})},
			"dansk: flås flåsen"},
		{"the first of two", "namnord", "flå", nil,
			[]SogaTabell{table("namnord", da, [][]string{{"flå", "flås"}},
				[][]string{{"flåen", "flåsen", "flåene"}})},
			"dansk: flå flåen +flåene"},
		{"old spelling", "namnord", "flaas", nil,
			[]SogaTabell{table("namnord", da, [][]string{{"flå", "flås"}},
				[][]string{{"flåen", "flåsen"}})},
			"dansk: flås flåsen"},
		{"the longest base owns the form", "namnord", "blører", nil,
			[]SogaTabell{table("namnord", da,
				[][]string{{"bløre", "blører"}}, [][]string{{"bløreren"}},
				[][]string{{"blørere"}})},
			"dansk: blører bløreren blørere"},
		{"cannot be told apart", "namnord", "flås",
			[]SogaTabell{table("namnord · hankjøn", both,
				[][]string{{"flå", "flås"}, {"flås"}},
				[][]string{{"flåen"}, {"flåsen"}})},
			[]SogaTabell{table("namnord", da, [][]string{{"flå", "flås"}},
				[][]string{{"flåen"}})},
			"nynorsk: flås flåsen"},
		{"only another word", "namnord", "flås",
			[]SogaTabell{table("namnord · inkjekjøn", da,
				[][]string{{"flå"}}, [][]string{{"flået"}})}, nil, ""},
		{"a verb with its particle", "gjerningord", "snåve", nil,
			[]SogaTabell{table("gjerningord", da,
				[][]string{{"at snåve"}}, [][]string{{"snåver"}})},
			"dansk: at snåve snåver"},
		{"another class is left alone", "namnord", "flås",
			[]SogaTabell{table("kjenneord", da, [][]string{{"flå"}},
				[][]string{{"flåt"}})}, nil, "dansk: flå flåt"},
	} {
		s := Soga{Boygning: c.own}.withDanish(map[string]classStory{
			c.class: {class: c.word, ok: true,
				soga: Soga{Boygning: c.danish}}})
		got := []string{}
		for _, b := range s.Boygning {
			first, alt := formsOf(b.Radar, 0)
			line := b.Spaltor[0] + ": " + strings.Join(first, " ")
			for _, a := range slices.Concat(alt...) {
				line += " +" + a
			}
			got = append(got, line)
		}
		if strings.Join(got, "; ") != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// Eit gøymt svar med former av eit anna ord vert henta paa nytt.
func TestSavedFormsOfAnotherWord(t *testing.T) {
	for word, kept := range map[string]bool{"flås": false, "Flaa": true} {
		h := &wordHistory{Edition: 3, Endings: []lineEnding{
			{Class: "namnord", Lang: "dansk", Forms: []string{"flå"}},
			{Class: "namnord", Lang: "nynorsk", Forms: []string{"flo"}}}}
		h.withoutOthers(map[string]danishHead{"namnord": {Danish: word}})
		if (len(h.Endings) == 2) != kept || (h.Edition == 3) != kept ||
			h.Endings[len(h.Endings)-1].Lang != "nynorsk" {
			t.Errorf("%s: %+v", word, h)
		}
	}
}

// Maalet høyrer til utgaava: det same verket kann vera dansk i ei og
// norsk i ei onnor, og kvar fær sine ordbøker.
func TestLanguageIsPerEdition(t *testing.T) {
	danish := "Jeg gik ud af Hvælvet, og de saa ikke paa Loket af Træ. "
	modern := "Jeg gikk ut av hvelvet, og de så ikke på lokket av tre. "
	var got []string
	for _, text := range []string{danish, modern} {
		b := &epub.Bok{Tittel: "Gvelven", Forfattar: "Gvo", Maal: "no",
			Kapittel: []epub.Kapittel{{Tekst: text}}}
		dict := bokmaalslag(maalAv(b))
		got = append(got, maalAv(b), kjeldeRekkje[dict][0])
	}
	if s := strings.Join(got, " "); s != "da dansk nb naob" {
		t.Error(s)
	}
}

// Eit svar fraa fyrr vert lagt i rett rekkja med det same, og spurt um att.
func TestSavedDanishWords(t *testing.T) {
	dir := t.TempDir()
	const rest = `"Kjelder":[{"kjelde":"naob"},{"kjelde":"dansk"}],` +
		`"Kjede":[{"Maal":"norrønt","Ord":"x"}]}`
	const k = `"Utg":9,` + rest
	// Utgaava 10 er gamal ho òg, um ho ikkje hev det danske grunnordet.
	const ten = `"Utg":10,"Lemmas":["snig"],`
	err := os.WriteFile(filepath.Join(dir, "uppslag.json"),
		[]byte(`{"ibsen|snig":{`+k+`,"nb|snig":{`+k+
			`,"ibsen|ten":{`+ten+rest+`,"ibsen|new":{`+ten+
			`"Heads":{"namnord":{"danish":"snig"}},`+rest+`}`),
		0o600)
	if err != nil {
		t.Fatal(err)
	}
	m := lesMinne(dir)
	da, _ := m.hent("ibsen|snig")
	nb, _ := m.hent("nb|snig")
	if da.heil() || da.Kjelder[0].Kjelde != "dansk" ||
		!nb.heil() || nb.Kjelder[0].Kjelde != "naob" {
		t.Errorf("%+v\n%+v", da, nb)
	}
	ten10, _ := m.hent("ibsen|ten")
	now, _ := m.hent("ibsen|new")
	if ten10.heil() || ten10.Kjelder[0].Kjelde != "dansk" || !now.heil() {
		t.Errorf("%+v\n%+v", ten10, now)
	}
}

// Ei gamal slaaupp kjenner ikkje /danish, og daa gjeld den gamle vegen.
func TestDanishWithoutRoute(t *testing.T) {
	s := danishBooks(t, false).slaaUpp(context.Background(), "gvelven",
		"", "ibsen")
	if s.Form != "gvelv" || len(s.Lemmas) > 0 {
		t.Errorf("fekk %+v", s)
	}
	// Kjenner ho ordet ikkje, er endingane alt prøvde.
	s = danishBooks(t, true).slaaUpp(context.Background(), "gvelven", "",
		"ibsen")
	if len(s.Kjelder) > 0 {
		t.Errorf("gissa paa %q", s.Form)
	}
}

// Upphavet segjer ikkje klassa, so er grunnordet likt i tvo klassor, lyt
// ordboki hava same upphavet.
func TestChainFits(t *testing.T) {
	kjede := []Kjedeledd{{"norrønt", "gvǫrr", ""}}
	entry := func(origin string) []Ordkjelda {
		return []Ordkjelda{{Kjelde: "naob", Uppslag: []Uppslag{
			{Lemma: "gvør", Upphav: []string{origin}}}}}
	}
	noun := danishLemma{Lemma: "gvør", Class: "namnord"}
	one := []danishLemma{noun}
	two := append(one, danishLemma{Lemma: "gvør", Class: "kjenneord"})
	for i, d := range []struct {
		alle   []danishLemma
		origin string
		vil    bool
	}{
		{one, "", true},
		{two, "", false},
		{two, "av norrønt gvörr", true},
		{one, "av norrønt snurr", false},
	} {
		if chainFits(noun, d.alle, kjede, entry(d.origin)) != d.vil {
			t.Errorf("%d: vilde ha %v", i, d.vil)
		}
	}
}

// I dei gamle utgaavone hev namnord stor bokstav, so «gvill» er eit
// kjenneord. I dei nye kann ein ikkje vita det.
func TestCapitalNouns(t *testing.T) {
	book := func(tekst string) *bok.Bok {
		return &bok.Bok{Maal: "da", Delar: []bok.Del{{Id: "a1",
			Blokker: []*bok.Blokk{{Id: "b1", Slag: bok.Avsnitt,
				Bitar: []bok.Bit{{T: tekst}}}}}}}
	}
	b := &Bibliotek{modell: modellar{
		"old": book("han gav en Gvank og en Snig til Gvolmen"),
		"new": book("han gav en gvank og en snig til gvolmen"),
	}}
	if !b.capitalNouns("old") || b.capitalNouns("new") {
		t.Fatal("tok feil av rettskrivingi")
	}
	tilbod := []string{"namnord", "kjenneord"}
	setning := []string{"han", "er", "gvill"}
	for id, vil := range map[string]string{"old": "kjenneord",
		"new": "namnord"} {
		r := b.danishOrder(slices.Clone(tilbod), tilbod, setning, 2, id)
		if r[0] != vil || len(r) != 2 {
			t.Errorf("%s: %v", id, r)
		}
	}
	// Retningi, og ikkje partiet.
	r := b.danishOrder(tilbod, tilbod, []string{"fra", "højre"}, 1, "new")
	if r[0] != "kjenneord" {
		t.Errorf("højre: %v", r)
	}
	r = b.danishOrder(tilbod, tilbod, []string{"Gvankeløs", "!"}, 0, "new")
	if r[0] != "kjenneord" {
		t.Errorf("-løs: %v", r)
	}
}
