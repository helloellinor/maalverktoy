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
		} else if s, ok := strings.CutPrefix(t, "### "); ok {
			t, level = s, 3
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
		{"I", "# I|1", "Del 1|Kapittel 1"},
		{"II", "18", "Kapittel 18"},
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
			"Del 1: Kari og Ola|Kapittel 1: Kari"},
		{"I. Kari og Ola", "2. Ola", "Kapittel 2: Ola"},
		{"III", "# III|Etterord", "Del 3|Etterord"},
		{"III", "Etterord", ""},
		{"I fjøsen", "# I fjøsen|1", "I fjøsen|Kapittel 1"},
		{"I", "# I", "Del 1"},
		{"", "Anden del|1|2", "Del 2|Kapittel 1|Kapittel 2"},
		{"", "Fyrste Del", "Del 1"},
		{"", "— Del to —", "Del 2"},
		{"", "— Del ein —|1", "Del 1|Kapittel 1"},
		{"", "Siste del", ""},
		{"", "Del av fjøset", ""},
		{"", "Part Two|Chapter Nine", "Part Two|Chapter Nine"},
		{"Part Two", "Chapter Ten", "Chapter Ten"},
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

func TestIsCountedChapter(t *testing.T) {
	for s, want := range map[string]bool{"1": true, "2.": true,
		"1. Kari": true, "3 kyr": true, "Kapittel 1": true,
		"Chapter One: Kari": true, "1.1 Kari": false, "I": false,
		"Kapitlet": false, "Kari": false, "": false} {
		if got := IsCountedChapter(s); got != want {
			t.Errorf("%q: %v", s, got)
		}
	}
}
