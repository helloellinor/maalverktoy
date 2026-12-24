package bok

import (
	"strings"
	"testing"
)

func heads(section string, tt ...string) *Del {
	d := &Del{}
	for _, t := range tt {
		level := 2
		if s, ok := strings.CutPrefix(t, "# "); ok {
			t, level = s, 1
		}
		d.Blokker = append(d.Blokker, &Blokk{Slag: Yverskrift,
			Nivaa: level, Bitar: []Bit{{T: t}}})
	}
	d.Blokker = append(d.Blokker, &Blokk{Slag: Avsnitt,
		Bitar: []Bit{{T: "Kua rauta."}}})
	b := &Bok{Delar: []Del{*d}}
	b.LabelHeadings([]string{section})
	return d
}

func TestLabelHeadings(t *testing.T) {
	for _, v := range []struct {
		section, heads, want string
	}{
		{"I", "# I|1", "|Del 1, kapittel 1"},
		{"II", "18", "Del 2, kapittel 18"},
		{"", "4", "Kapittel 4"},
		{"", "4.", "Kapittel 4"},
		{"", "1912", ""},
		{"", "4. Fjøset", ""},
		{"", "XXVI.", ""},
		{"", "I fjøsen", ""},
		{"", "3 kyr", ""},
		{"", "# I skogen", "I skogen"},
		{"", "# I.skogen", "I.skogen"},
		{"", "# I. I skogen", "Del 1: I skogen"},
		{"", "# I\nI skogen", "Del 1: I skogen"},
		{"", "# 2 \n Skogen", "Del 2: Skogen"},
		{"I. Kari og Ola", "# I. Kari og Ola|1. Kari",
			"|Del 1: Kari og Ola\nKapittel 1: Kari"},
		{"I. Kari og Ola", "2. Ola", "Del 1, kapittel 2: Ola"},
		{"III", "# III|Etterord", "|Del 3, Etterord"},
		{"III", "Etterord", ""},
		{"I fjøsen", "# I fjøsen|1", "|I fjøsen, kapittel 1"},
		{"I", "# I", "Del 1"},
		{"", "Anden del|1|2", "|Del 2, kapittel 1|Del 2, kapittel 2"},
		{"", "Part Two|Chapter Nine", "|Part Two, Chapter Nine"},
		{"Part Two", "Chapter Ten", "Part Two, Chapter Ten"},
		{"", "Part I|The Barn", "|"},
		{"", "3|Fjøset", "Kapittel 3|"},
	} {
		d := heads(v.section, strings.Split(v.heads, "|")...)
		var got []string
		for _, b := range d.Blokker[:len(d.Blokker)-1] {
			got = append(got, b.Label)
		}
		if s := strings.Join(got, "|"); s != v.want {
			t.Errorf("%q i %q: %q, venta %q", v.heads, v.section, s,
				v.want)
		}
	}
	if d := heads("", "Anden del", "1"); d.Blokker[0].Nivaa != 1 {
		t.Error("bolken er ikkje øvst")
	}
}

func TestRomanNumber(t *testing.T) {
	for s, n := range map[string]int{"I": 1, "IV": 4, "XIX": 19,
		"XLII": 42, "CXC": 190, "IIII": 0, "IC": 0, "VX": 0} {
		if got := romanNumber(s); got != n {
			t.Errorf("%s: %d, venta %d", s, got, n)
		}
	}
}
