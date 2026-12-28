package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"strings"
	"testing"
)

func TestEndingar(t *testing.T) {
	for _, d := range []struct {
		klassa string
		former []string
		vil    string
	}{
		{"namnord", []string{"hus", "huset", "hus", "husa"},
			"-et, –, -a"},
		{"namnord", []string{"bok", "boka", "bøker", "bøkene"},
			"-a, bøker, bøkene"},
		{"namnord", []string{"kvinne", "kvinna", "kvinner", "kvinnene"},
			"-a, -er, -ene"},
		{"namnord", []string{"kvinde", "kvinden", "kvinder", "kvinderne"},
			"-en, -er, -erne"},
		{"namnord", []string{"auge", "auget", "auge", "auga"},
			"-et, –, -a"},
		{"namnord", []string{"øye", "øyet", "øyne", "øynene"},
			"-et, øyne, øynene"},
		{"namnord", []string{"bonde", "bonden", "bønder", "bøndene"},
			"-en, bønder, bøndene"},
		{"namnord", []string{"jenta", "jentor", "jentone"}, "-or, -one"},
		{"namnord", []string{"kafe", "kafeen", "kafear"}, "-en, -ar"},
		{"namnord", []string{"sofa", "sofaen", "sofaer"}, "-en, -er"},
		{"namnord", []string{"tre", "treet", "trær", "trærne"},
			"-et, trær, trærne"},
		{"namnord", []string{"rom", "romen eller rommen"},
			"-en eller -men"},
		{"gjerningord", []string{"å gå", "går", "gjekk", "gått"},
			"-r, gjekk, -tt"},
		{"gjerningord", []string{"å kaste", "kastar", "kasta", "kasta"},
			"-ar, -a, -a"},
		{"gjerningord", []string{"at leve", "lever", "levde"}, "-er, -de"},
		{"gjerningord", []string{"att be", "ber", "bad"}, "-r, bad"},
		{"gjerningord", []string{"skrive", "skriv", "skreiv"},
			"skriv, skreiv"},
		{"kjenneord", []string{"fin", "finare", "finast"}, "-are, -ast"},
		{"kjenneord", []string{"gammel", "eldre", "eldst"},
			"eldre, eldst"},
		{"pronomen", []string{"de", "dem"}, "dem"},
		{"determinativ", []string{"min", "mi", "mitt", "mine"},
			"mi, mitt, mine"},
		{"determinativ", []string{"din", "di", "ditt", "dine"},
			"di, ditt, dine"},
		{"determinativ · eigedom", []string{"sin", "si", "sitt", "sine"},
			"si, sitt, sine"},
		{"kjenneord", []string{"open", "ope", "openare"}, "ope, -are"},
		{"namnord", []string{"hus"}, ""},
	} {
		s := SogaTabell{Klassa: d.klassa, Former: d.former}
		if e := s.Endingar(); e != d.vil {
			t.Errorf("%v: %q, vil ha %q", d.former, e, d.vil)
		}
	}
}

// Kortet lyt vita kva ord endingane høyrer til, og hava formene heile naar
// det hev eit anna ord øvst.
func TestEndingsKnowTheirWord(t *testing.T) {
	var b strings.Builder
	s := Soga{Boygning: []SogaTabell{
		{Klassa: "namnord", Former: []string{"gvik", "gviken", "gvikar"}},
		{Klassa: "gjerningord",
			Former: []string{"å gvika", "gvikar", "gvika"}},
		{Klassa: "biord", Former: []string{"gvo"}},
		{Klassa: "namnord · hokjøn",
			Former: []string{"gvinte", "gvinten", "gvinter"},
			Alt:    [][]string{{}, {"gvinta"}, {}}}}}
	mal := template.Must(template.New("").Funcs(template.FuncMap{
		"veg": base("").veg, "rom": func(s string) string { return s },
		"skil":    func(any) string { return "" },
		"punktum": func(s string) string { return s },
	}).Funcs(bibliotekFunc).ParseFS(malar, "malar/*.html"))
	if err := mal.ExecuteTemplate(&b, "soga.html", s); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(b.String()), " ")
	for _, want := range []string{
		`data-endingar="namnord" data-base="gvik" ` +
			`data-whole="gvik, gviken, gvikar">-en, -ar<`,
		`data-endingar="gjerningord" data-base="gvika" ` +
			`data-whole="gvika, gvikar, gvika">-r, –<`,
		`data-endingar="biord" data-base="gvo" data-whole=""><`,
		`data-endingar="namnord · hokjøn" data-base="gvinte" ` +
			`data-whole="gvinte, gvinten/gvinta, gvinter">-en/-a, -er<`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("vantar %s i\n%s", want, got)
		}
	}
}

// Flisa Bøygning og kasustabellen fylgjer same regelen som framsida, og
// formene kjem fraa den spalta som hev ordet i yverskrifti.
func TestShortFormsInTables(t *testing.T) {
	var m sogaMatrise
	if err := json.Unmarshal([]byte(`{"klassa":"namnord · hokjøn",
		"kolonnor":[{"maal":"landsmål"},{"maal":"nynorsk"}],"radar":[
		{"namn":"eintal ubunde","bolk":"bøygning","ruter":[
			{"tekst":""},{"tekst":"jente · gjente"}]},
		{"namn":"eintal bunde","bolk":"bøygning","ruter":[
			{"tekst":"jenta"},{"tekst":"jenta · gjenta"}]},
		{"namn":"fleirtal ubunde","bolk":"bøygning","ruter":[
			{"tekst":"jentor"},{"tekst":"jenter · gjenter"}]}]}`),
		&m); err != nil {
		t.Fatal(err)
	}
	b := boygning(m)
	b.Former, b.Alt, b.Lang = b.lead("jente")
	if e := b.Endingar(); e != "-a, -er" || b.Lang != "nynorsk" {
		t.Errorf("framsida: %q, %s", e, b.Lang)
	}
	got := fmt.Sprint(b.Paradigme())
	want := "[{landsmål [{bunde jenta  false} {fleirtal jentor  true}]} " +
		"{nynorsk [{eintal jente gjente false} {bunde -a gjenta false} " +
		"{fleirtal -er gjenter true}]}]"
	if got != want {
		t.Errorf("flisa:\n%s\nvil ha\n%s", got, want)
	}
	k := Kasus{Ord: "hestr", Radar: []SogaRad{
		{Ruter: [][]string{{"hestr"}, {"hestrinn"}, {"hestar"}}},
		{Ruter: [][]string{{"hest"}, {"hestinn"}, {"hesta"}}}}}
	got = ""
	for _, r := range k.Short() {
		got += fmt.Sprint(r.Ruter)
	}
	if got != "[[hestr] [-rinn] [-ar]][[hest] [-inn] [-a]]" {
		t.Errorf("kasus: %s", got)
	}
}

func platone(t *testing.T, kjelder string) []Ordplate {
	t.Helper()
	s := Ordside{Ord: "huset", Form: "hus",
		Kjede: []Kjedeledd{{"norrønt", "hús", ""},
			{"urgermansk", "*hūsą", ""}}}
	if err := json.Unmarshal([]byte(kjelder), &s.Kjelder); err != nil {
		t.Fatal(err)
	}
	return s.Plator()
}

// Tydingi stend heil paa framsida, òg etter eit semikolon.
func TestWholeMeaningOnTheCard(t *testing.T) {
	const whole = "bølgjerørsle som verkar på høyreorgana, og som breier " +
		"seg i luft og vatn; høyrselsinntrykk; tone eller klang"
	p := platone(t, `[{"kjelde":"ordbokapi","uppslag":[
		{"lemma":"ljod","klassa":"namnord",
		 "tydingar":["`+whole+`"],"tal":1}]}]`)
	if len(p) != 1 || p[0].Tyding != whole {
		t.Errorf("%+v", p)
	}
}

// Ei plata per ordklassa, og den som hev tyding, fyrst.
func TestPlator(t *testing.T) {
	p := platone(t, `[{"kjelde":"naob","uppslag":[
		{"lemma":"huse","klassa":"gjerningord"},
		{"lemma":"hus","klassa":"namnord","kjoen":"inkjekjøn",
		 "tydingar":["bygning; bustad"],"tal":4}]}]`)
	if len(p) != 2 || p[0].Lemma != "hus" || p[0].Tal != 4 ||
		p[0].Tyding == "" || p[1].Lemma != "huse" {
		t.Fatalf("%+v", p)
	}
	if s := p[0].Steg; len(s) != 2 || s[0].Ord != "hús" ||
		s[1].Maal != "i dag" || s[1].Ord != "hus" {
		t.Errorf("steg: %+v", s)
	}
	// Eit norrønt ord er ikkje i dag.
	p = platone(t, `[{"kjelde":"zoega","uppslag":[
		{"lemma":"hús","klassa":"namnord","tydingar":["house"]}]}]`)
	if s := p[0].Steg; len(s) != 2 || s[1].Maal != "norrønt" {
		t.Errorf("norrønt steg: %+v", s)
	}
}

// Grunnordet i ei dansk bok vinn, kor mange ordbøker som enn hev eit anna.
func TestPlatorLemmas(t *testing.T) {
	s := Ordside{Ord: "gvave", Lemmas: []string{"gva", "gvave"}}
	err := json.Unmarshal([]byte(`[{"kjelde":"naob","uppslag":[
		{"lemma":"gvave","klassa":"gjerningord","tydingar":["slaa"]},
		{"lemma":"gva","klassa":"gjerningord","tydingar":["eiga"]}]},
		{"kjelde":"dansk","uppslag":[{"lemma":"gvave",
		 "klassa":"gjerningord","tydingar":["slaa"]}]}]`), &s.Kjelder)
	if err != nil {
		t.Fatal(err)
	}
	if p := s.Plator()[0]; p.Lemma != "gva" || p.Tyding != "eiga" {
		t.Errorf("%+v", p)
	}
}

func TestSpreidde(t *testing.T) {
	var alle []Sitat
	for i := 0; i < 50; i++ {
		alle = append(alle, Sitat{Klassa: "namnord",
			Tekst: fmt.Sprint(i)})
	}
	alle = append(alle, Sitat{Klassa: "gjerningord", Tekst: "x"})
	ut := spreidde(alle)
	if len(ut) != sogaSitat+1 || ut[0].Tekst != "0" ||
		ut[len(ut)-1].Tekst != "x" {
		t.Errorf("%d sitat: %+v", len(ut), ut)
	}
}

func TestReineLinor(t *testing.T) {
	for _, s := range []string{"opphav", "upphav"} {
		ut := reineLinor([]string{"Ordbok  hus", "former: hus, huset",
			"artikkel: hus", "https://example.org", "1. bygning",
			s + ": ikkje lagra", "hent sida"})
		if len(ut) != 2 || ut[1] != "1. bygning" {
			t.Errorf("%s: %q", s, ut)
		}
	}
}

// Ingi ordklassa vert burte, korkje i kvar ordbok eller i fanone.
func TestAlleKlassor(t *testing.T) {
	klassor := []string{"namnord", "namnord", "namnord", "namnord",
		"namnord", "gjerningord", "kjenneord", "biord", "pronomen"}
	var u []string
	for i, k := range klassor {
		u = append(u, fmt.Sprintf(`{"lemma":"gvo%d","klassa":"%s",`+
			`"tydingar":["gvo"]}`, i, k))
	}
	var k []Ordkjelda
	err := json.Unmarshal([]byte(`[{"kjelde":"naob","uppslag":[`+
		strings.Join(u, ",")+`]}]`), &k)
	if err != nil {
		t.Fatal(err)
	}
	s := Ordside{Ord: "gvo", Kjelder: ordna(k, nil)}
	if n := len(s.Kjelder[0].Uppslag); n != 8 {
		t.Errorf("%d uppslag, vil ha 4 namnord og 4 til", n)
	}
	var fekk []string
	for _, p := range s.Plator() {
		fekk = append(fekk, p.Klassa)
	}
	if f := strings.Join(fekk, " "); f !=
		"namnord gjerningord kjenneord biord pronomen" {
		t.Errorf("platone er %s", f)
	}
}
