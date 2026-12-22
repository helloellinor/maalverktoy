package main

import (
	"strings"
	"testing"

	"aasen/internal/bok"
	"aasen/internal/tei"
	"aasen/internal/tekst"
)

func TestStykkemodell(t *testing.T) {
	s, err := tei.Les("prøve", strings.NewReader(`<TEI><teiHeader/>
<text><body><div><head>AKT</head>
<stage>Eit rom.</stage>
<sp who="#ola"><speaker>OLA.</speaker><p>Ein <emph>ku</emph>
<stage>(ler)</stage> der!</p><p>Ja.</p></sp></div></body></text></TEI>`))
	if err != nil {
		t.Fatal(err)
	}
	m := modellar{}
	m.leggStykke(s, t.TempDir())
	bl := m["prøve"].Delar[0].Blokker
	if len(bl) != 2 || bl[0].Slag != bok.Anvisning ||
		bl[1].Slag != bok.Replikk || bl[1].Kven[0] != "ola" {
		t.Fatalf("%+v", bl)
	}
	if g := bl[1].Tekst(); g != "Ein ku (ler) der!\nJa." {
		t.Errorf("%q", g)
	}
	if id := s.Akter[0].Blokker[1].Id; id != "a1.b2" || bl[1].Id != id {
		t.Errorf("id %q", id)
	}
	if st, ok := m.finn("prøve", "a1.b2"); !ok || st.Bl != bl[1] {
		t.Error("finn")
	}
}

func TestGrammatikkmodell(t *testing.T) {
	v := &Verk{Tittel: "G", Delar: []tekst.Del{{Blokker: []tekst.Blokk{
		{Slag: tekst.Paragraf, Nummer: "7", Stumpar: []tekst.Stump{
			{Tekst: "Um "}, {Tekst: "Ord", Kursiv: true}}},
		{Slag: tekst.Oppsett, Tabell: &tekst.Tabell{Rader: []tekst.Rad{
			{Celler: [][]tekst.Stump{{{Tekst: "ku"}},
				{{Tekst: "kyr"}}}}}}}}}}}
	m := modellar{}
	m.leggGrammatikk(v, "")
	bl := m[grammatikkId].Delar[0].Blokker
	if bl[0].Nr != "§ 7" || bl[0].Tekst() != "Um Ord" ||
		!bl[0].Bitar[1].Kursiv || v.Delar[0].Blokker[1].Id != "a1.b2" {
		t.Errorf("%+v", bl[0])
	}
	if bl[1].Slag != bok.Tabell || bl[1].Tekst() != "ku\tkyr\t\n" {
		t.Errorf("%+v", bl[1])
	}
}
