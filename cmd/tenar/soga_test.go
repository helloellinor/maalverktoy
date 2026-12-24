package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// Talet paa knappen er det ein kann blada i: sitat utan aar eller
// forfattar er med, sist, og berre det altfor lange fell burt.
func TestVeljSitat(t *testing.T) {
	fram, ut := veljSitat([]Sitat{
		{Tekst: "utan aar", Forfattar: "N. N."},
		{Tekst: "utan namn", Aar: "1928"},
		{Tekst: strings.Repeat("x", quoteMax+1), Aar: "1900"},
		{Tekst: "heilt", Aar: "2009", Forfattar: "M. M."},
		{Tekst: "eldst", Aar: "1850", Forfattar: "M. M."},
	})
	if fram == nil {
		t.Fatal("ingen fram")
	}
	fekk := fram.Tekst
	for _, s := range ut {
		fekk += ", " + s.Tekst
	}
	if fekk != "heilt, eldst, utan namn, utan aar" {
		t.Error(fekk)
	}
}

// Eit norrønt ord skal ikkje faa upphavet, bøygningi eller sitati til
// eit moderne ord som liknar.
func TestBerreNorrønt(t *testing.T) {
	upphav := func(klassa, ord, maal, rot string) SogaUpphav {
		return SogaUpphav{Klassa: klassa, Ord: ord,
			Stamme: []SogaLedd{{Maal: maal, Ord: rot}}}
	}
	s := Soga{Ord: "prøva", SitatTal: 4, Fram: &Sitat{Tekst: "nei"},
		Upphav: []SogaUpphav{
			upphav("a", "prøve", "norrønt", "prøva"),
			upphav("b", "prov", "norrønt", "prov"),
			upphav("c", "prøva", "latin", "prøva"),
		},
		Boygning: []SogaTabell{
			{Klassa: "a", Former: []string{"prøve"},
				Kasus: &Kasus{Ord: "prøva"}},
			{Klassa: "b", Former: []string{"prov"}},
		}}
	u := berreNorrønt(s, "prøva")
	if len(u.Upphav) != 1 || u.Upphav[0].Klassa != "a" ||
		u.Upphav[0].Ord != "" {
		t.Errorf("upphav: %+v", u.Upphav)
	}
	if len(u.Boygning) != 1 || u.Boygning[0].Former != nil ||
		u.Boygning[0].Kasus == nil {
		t.Errorf("bøygning: %+v", u.Boygning)
	}
	if u.Fram != nil || u.SitatTal != 0 {
		t.Error("moderne sitat paa eit norrønt ord")
	}
	if s.Upphav[0].Ord != "prøve" {
		t.Error("minnet vart endra")
	}
}

// Endingane attmed ordet kjem av den fyrste spalta som hev former; ei
// tom spalta fyrst skal ikkje taka deim burt.
func TestFormerTomSpalta(t *testing.T) {
	var m sogaMatrise
	err := json.Unmarshal([]byte(`{"klassa":"namnord","kolonnor":[
		{"maal":"landsmål"},{"maal":"nynorsk"}],"radar":[
		{"bolk":"bøygning","namn":"eintal ubunde",
		 "ruter":[{"tekst":""},{"tekst":"prøve"}]},
		{"bolk":"bøygning","namn":"eintal bunde",
		 "ruter":[{"tekst":""},{"tekst":"prøva"}]}]}`), &m)
	if err != nil {
		t.Fatal(err)
	}
	if f := boygning(m).Former; len(f) != 2 || f[0] != "prøve" {
		t.Errorf("former %q", f)
	}
}

// Eit smaaord med same formi yveralt fær ingen tabell; eit som bøygjer
// seg, fær sin eigen attmed verbet sin.
func TestBoygningPerKlassa(t *testing.T) {
	var svar sogaSvar
	err := json.Unmarshal([]byte(`{"ord":"meg","matriser":[
		{"klassa":"pronomen","kolonnor":[{"maal":"nynorsk"}],"radar":[
		{"bolk":"bøygning","namn":"nominativ","ruter":[{"tekst":"eg"}]},
		{"bolk":"bøygning","namn":"akkusativ","ruter":[{"tekst":"meg"}]}]},
		{"klassa":"determinativ","kolonnor":[{"maal":"nynorsk"}],"radar":[
		{"bolk":"bøygning","namn":"hankjøn","ruter":[{"tekst":"hans"}]},
		{"bolk":"bøygning","namn":"fleirtal","ruter":[{"tekst":"hans"}]}]},
		{"klassa":"kjenneord","kolonnor":[{"maal":"nynorsk"}],"radar":[
		{"bolk":"bøygning","namn":"positiv","ruter":[{"tekst":"god"}]},
		{"bolk":"bøygning","namn":"fleirtal","ruter":[{"tekst":"gode"}]},
		{"bolk":"bøygning","namn":"komparativ",
		 "ruter":[{"tekst":"betre"}]}]},
		{"klassa":"gjerningord","kolonnor":[{"maal":"bokmål"}],"radar":[
		{"bolk":"bøygning","namn":"presens","ruter":[{"tekst":"miger"}]}]}
		]}`), &svar)
	if err != nil {
		t.Fatal(err)
	}
	var fekk []string
	for _, b := range byggSoga(svar).Boygning {
		fekk = append(fekk, b.Klassa+" "+strings.Join(b.Former, " "))
	}
	if s := strings.Join(fekk, "; "); s != "pronomen eg meg; "+
		"kjenneord god betre; gjerningord miger" {
		t.Errorf("fekk %q", s)
	}
}
