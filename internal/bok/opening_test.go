package bok

import (
	"strings"
	"testing"
)

// «over/title» for kvar yverskrift, med «P:» fyre ein bolk; tomt naar ho
// ikkje opnar noko.
func TestOpenings(t *testing.T) {
	for _, v := range []struct{ section, heads, want string }{
		{"I", "# I|1", "P:/I|/Kapittel 1"},
		{"II", "18", "/Kapittel 18"},
		{"", "4", "/Kapittel 4"},
		{"I. Kari og Ola", "# I. Kari og Ola|1. Kari",
			"P:I/Kari og Ola|Kapittel 1/Kari"},
		{"I. Kari og Ola", "2. Ola", "Kapittel 2/Ola"},
		{"III", "# III|Etterord", "P:/III|/Etterord"},
		{"I fjøsen", "# I fjøsen|1", "P:/I fjøsen|/Kapittel 1"},
		{"Part Two", "Chapter Ten", "/Chapter Ten"},
		{"", "# I. I skogen", "P:I/I skogen"},
		{"I", "# I", "P:/I"},
		{"", "# 2 \n Skogen", "P:2/Skogen"},
		{"", "# IC. Skogen", "P:/IC. Skogen"}, // ikkje eit tal
		{"", "Anden del|1|2", "P:/Anden del|/Kapittel 1|/Kapittel 2"},
		{"", "Fyrste Del", "P:/Fyrste Del"},
		{"", "— Del to —", "P:/Del to"},
		{"", "Siste del", "/Siste del"},
		{"", "3|Fjøset", "Kapittel 3/|/Fjøset"},
		{"I", "3|Fjøset", "Kapittel 3/|/Fjøset"},
		{"I", "# I|3|Fjøset", "P:/I|Kapittel 3/|/Fjøset"},
		{"", "Chapter 1|The Barn", "Chapter 1/|/The Barn"},
		{"", "Chapter 1\nThe Barn", "Chapter 1/The Barn"},
		{"", "Part I|The Barn", "P:Part I/|P:/The Barn"},
		{"", "Part I\nThe Barn", "P:Part I/The Barn"},
		{"", "# Part I|The Barn", "P:/Part I|/The Barn"},
		{"", "Fjøset", "/Fjøset"},
		{"", "4. Fjøset", "/4. Fjøset"},
		{"", "Fjøset\nog kua", "/Fjøset\nog kua"},
		{"", "Fjøset|Um kua", "/Fjøset|"},
		{"", "### Um dyr|Kua", "Um dyr/|/Kua"},
		{"", "Fjøset|### Um kua", "/Fjøset|"},
		{"", "Chapter 1|### Um kua", "/Chapter 1|"},
	} {
		d := heads(v.section, strings.Split(v.heads, "|")...)
		var got []string
		for _, b := range d.Blokker[:len(d.Blokker)-1] {
			s := ""
			if o := b.Opening; o != nil {
				s = o.Over + "/" + o.Title
				if o.Part {
					s = "P:" + s
				}
			}
			got = append(got, s)
		}
		if s := strings.Join(got, "|"); s != v.want {
			t.Errorf("%q i %q: %q, venta %q", v.heads, v.section, s,
				v.want)
		}
	}
}

// Paa sida til ein bolk er namnet under merket bolken sitt, og ikkje det
// fyrste kapitlet.
func TestPartPageOpenings(t *testing.T) {
	for _, v := range []struct {
		page  bool
		heads []string
		want  []Opening
	}{
		{true, []string{"VI", "Kua"}, []Opening{
			{Part: true, Over: "VI"}, {Part: true, Title: "Kua"}}},
		{true, []string{"[ VI ]", "Kua"}, []Opening{
			{Part: true, Over: "VI"}, {Part: true, Title: "Kua"}}},
		{true, []string{"Part One", "Kua"}, []Opening{
			{Part: true, Over: "Part One"},
			{Part: true, Title: "Kua"}}},
		{true, []string{"VI"}, []Opening{{Part: true, Title: "VI"}}},
		{false, []string{"VI", "Kua"}, []Opening{
			{Part: true, Title: "VI"}, {Title: "Kua"}}},
	} {
		d := Del{PartPage: v.page}
		for i, s := range v.heads {
			d.Blokker = append(d.Blokker, &Blokk{Slag: Yverskrift,
				Nivaa: i + 1, Bitar: []Bit{{T: s}}})
		}
		b := &Bok{Delar: []Del{d}}
		b.LabelHeadings([]string{"VI. Kua"})
		for i, want := range v.want {
			bl := d.Blokker[i]
			if bl.Opening == nil || *bl.Opening != want {
				t.Errorf("%v %q: %+v", v.page, v.heads[i], bl.Opening)
			}
			if bl.Label == "" || bl.Tekst() != v.heads[i] {
				t.Errorf("%q: %q", bl.Tekst(), bl.Label)
			}
		}
	}
}

// Midt i ein del opnar berre eit nytt kapittel seg.
func TestOpeningsWithin(t *testing.T) {
	d := &Del{}
	for _, s := range []string{"Fjøset", "", "Um kua", "", "Chapter 3"} {
		b := &Blokk{Slag: Yverskrift, Nivaa: 2, Bitar: []Bit{{T: s}}}
		if s == "" {
			b.Slag, b.Bitar = Avsnitt, []Bit{{T: "Ho rauta."}}
		}
		d.Blokker = append(d.Blokker, b)
	}
	d.setOpenings()
	for i, want := range []bool{true, false, false, false, true} {
		if got := d.Blokker[i].Opening != nil; got != want {
			t.Errorf("blokk %d: %v", i, got)
		}
	}
}
