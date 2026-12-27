package bok

import (
	"slices"
	"strings"
	"testing"
)

func lines(texts ...string) (out []*Blokk) {
	for _, t := range texts {
		out = append(out, block(Avsnitt, t))
	}
	return out
}

func kinds(b *Bok) (out []string) {
	for _, d := range b.Delar {
		out = append(out, d.Slag)
	}
	return out
}

func TestSetKinds(t *testing.T) {
	long := strings.Repeat("Det snødde heile natti. ", 200)
	rights := lines("© Forlaget 1999", "ISBN 1-2")
	for _, x := range []struct {
		name  string
		cover bool
		parts [][]*Blokk
		want  []string
	}{
		{"alle tri", true, [][]*Blokk{lines(""),
			lines("KARI NES", "HUSET", "Fonna"), rights,
			lines(long)},
			[]string{"cover", "title", "copyright", ""}},
		{"utan umslag", false, [][]*Blokk{lines("Huset"), lines(long)},
			[]string{"title", ""}},
		{"undertittel", false, [][]*Blokk{
			lines("Huset ved elvi: ei soga"), lines(long)},
			[]string{"title", ""}},
		{"innhaldslista", false, [][]*Blokk{
			lines("Contents", "Copyright", "One"), lines(long)},
			[]string{"", ""}},
		{"tittelen i innhaldslista", false, [][]*Blokk{
			lines("Contents", "Huset", "One"), lines(long)},
			[]string{"", ""}},
		{"rettar i eit kapittel", false, [][]*Blokk{
			lines(long, "© Forlaget"), lines(long)},
			[]string{"", ""}},
		{"bak", false, [][]*Blokk{lines(long), lines(long), lines(long),
			lines(long), lines(long), lines(long), lines(long),
			rights},
			[]string{"", "", "", "", "", "", "", "copyright"}},
		{"lysing bak", false, [][]*Blokk{lines("© Forlaget"),
			lines(long), lines(long), lines(long), lines(long),
			lines(long), lines(long),
			lines("Ei onnor bok", "ISBN 3")},
			[]string{"copyright", "", "", "", "", "", "", ""}},
	} {
		b := &Bok{Tittel: "Huset", Maal: "nn"}
		if x.name == "undertittel" {
			b.Tittel = "Huset ved elvi"
		}
		for _, p := range x.parts {
			b.Delar = append(b.Delar, Del{Blokker: p})
		}
		b.SetKinds(x.cover)
		if got := kinds(b); !slices.Equal(got, x.want) {
			t.Errorf("%s: %q, ikkje %q", x.name, got, x.want)
		}
	}
}

// Ei sida fili sjølv kallar sida med rettane, treng korkje © eller ISBN.
func TestNamedRights(t *testing.T) {
	long := strings.Repeat("Det snødde heile natti. ", 200)
	page := func() []*Blokk {
		return append([]*Blokk{block(Yverskrift, "Rettar")}, lines(
			"Denne e-boki er til deg.", "Ho skal ikkje delast.")...)
	}
	parts := make([]Del, 20)
	for i := range parts {
		parts[i].Blokker = lines(long)
	}
	for i, p := range map[int]Del{
		1:  {Rights: true, Blokker: page()},
		2:  {Blokker: page()}, // fili segjer det ikkje
		3:  {Rights: true, Blokker: lines("Snø og is.")},
		4:  {Rights: true, Blokker: lines("© Fonna", long)},
		9:  {Blokker: lines("© Fonna")},
		12: {Rights: true, Blokker: page()}, // midt i boki
		18: {Blokker: lines("© Fonna", "ISBN 1-2")},
		19: {Rights: true, Blokker: page()},
	} {
		parts[i] = p
	}
	b := &Bok{Tittel: "Huset", Maal: "nn", Delar: parts}
	b.SetKinds(false)
	for i, d := range b.Delar {
		want := ""
		if i == 1 || i == 18 || i == 19 {
			want = CopyrightPart
		}
		if d.Slag != want {
			t.Errorf("del %d: %q, ikkje %q", i, d.Slag, want)
		}
	}
	var roles []Role
	for _, bl := range b.Delar[1].Blokker {
		roles = append(roles, bl.Role)
	}
	if !slices.Equal(roles, []Role{"", RoleRights, RoleRights}) {
		t.Errorf("%q", roles)
	}
}

func TestTitlePage(t *testing.T) {
	b := &Bok{Tittel: "Huset ved elvi", Forf: "Kari Nes", Maal: "nn",
		Delar: []Del{{Id: "a1", Tittel: "HUSET VED ELVI",
			Blokker: lines("KARI NES", "HUSET VED ELVI",
				"SOGA UM EIT HUS", "FONNA FORLAG")},
			{Id: "a2", Tittel: "FYRSTE KAPITTEL", Blokker: []*Blokk{
				block(Yverskrift, "FYRSTE KAPITTEL"),
				block(Avsnitt, "Det snødde. DETTE STEND.")}},
			{Id: "a3", Tittel: "Rettar",
				Blokker: lines("© FONNA FORLAG 1999")}}}
	if err := GjevIdar(b, ""); err != nil {
		t.Fatal(err)
	}
	h := NewHeadings(b)
	b.SetKinds(false)
	b.Ordinary(h)
	var got []string
	for _, d := range b.Delar {
		got = append(got, "= "+d.Tittel)
		for _, bl := range d.Blokker {
			got = append(got, string(bl.Role)+" "+bl.Tekst())
		}
	}
	want := []string{"= Huset ved elvi", "title-author Kari Nes",
		"title-main Huset ved elvi", "title-about Soga um eit hus",
		"title-publisher Fonna Forlag", "= Fyrste kapittel",
		" Fyrste kapittel", " Det snødde. DETTE STEND.",
		"= Rettar", "rights © FONNA FORLAG 1999"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

// Bitane held merkingi si naar bokstavane skifter.
func TestSpellKeepsRuns(t *testing.T) {
	bl := &Blokk{Slag: Yverskrift, Bitar: []Bit{{T: "HUSET "},
		{T: "VED", Kursiv: true}, {T: "\nÅI"}}}
	b := &Bok{Maal: "nn", Delar: []Del{{Tittel: "x",
		Blokker: []*Blokk{bl}}}}
	b.Ordinary(NewHeadings(b))
	if bl.Bitar[0].T != "Huset " || bl.Bitar[1].T != "ved" ||
		!bl.Bitar[1].Kursiv || bl.Bitar[2].T != "\nåi" {
		t.Errorf("%+v", bl.Bitar)
	}
}
