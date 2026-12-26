package main

import (
	"encoding/json"
	"fmt"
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
		{"namnord", []string{"hus"}, ""},
	} {
		s := SogaTabell{Klassa: d.klassa, Former: d.former}
		if e := s.Endingar(); e != d.vil {
			t.Errorf("%v: %q, vil ha %q", d.former, e, d.vil)
		}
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
	ut := reineLinor([]string{"Ordbok  hus", "former: hus, huset",
		"artikkel: hus", "https://example.org", "1. bygning",
		"upphav: ikkje lagra", "hent sida"})
	if len(ut) != 2 || ut[1] != "1. bygning" {
		t.Errorf("%q", ut)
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

// Uttalen fylgjer plata: fraa uppslaget med lemmaet hennar, eller fraa
// grunnforma i same klassa, med ordet framfyre (sak 312).
func TestPlateUttale(t *testing.T) {
	p := platone(t, `[{"kjelde":"ordbokapi","uppslag":[
		{"lemma":"dukker","klassa":"gjerningord",
		 "tydingar":["bøygja seg"]},
		{"lemma":"dukker","klassa":"namnord",
		 "tydingar":["ein som dukkar"]}]},
		{"kjelde":"naob","uppslag":[
		{"lemma":"dukker","klassa":"namnord",
		 "uttale":"[du`+"`"+`k:ər]"},
		{"lemma":"dukke","klassa":"gjerningord",
		 "uttale":"[du`+"`"+`k:ə]"}]}]`)
	vil := map[string]string{
		"gjerningord": "dukke [du`k:ə]",
		"namnord":     "[du`k:ər]",
	}
	for _, pl := range p {
		if pl.Uttale != vil[pl.Klassa] {
			t.Errorf("%s: %q, vil ha %q", pl.Klassa, pl.Uttale,
				vil[pl.Klassa])
		}
	}
}
