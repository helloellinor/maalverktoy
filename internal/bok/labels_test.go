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
		{"I", "# I|1", "I|Kapittel 1"},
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
		{"", "# I. I skogen", "I. I skogen"},
		{"", "# I\nI skogen", "I\nI skogen"},
		{"", "# 2 \n Skogen", "2 \n Skogen"},
		{"I. Kari og Ola", "# I. Kari og Ola|1. Kari",
			"I. Kari og Ola|Kapittel 1: Kari"},
		{"I. Kari og Ola", "2. Ola", "Kapittel 2: Ola"},
		{"III", "# III|Etterord", "III|Etterord"},
		{"III", "Etterord", ""},
		{"I fjøsen", "# I fjøsen|1", "I fjøsen|Kapittel 1"},
		{"I", "# I", "I"},
		{"", "Anden del|1|2", "Anden del|Kapittel 1|Kapittel 2"},
		{"", "Fyrste Del", "Fyrste Del"},
		{"", "— Del to —", "Del to"},
		{"", "— Del ein —|1", "Del ein|Kapittel 1"},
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

// Boki segjer sjølv kva bolkane heiter; me legg aldri «Del» til.
func TestPartName(t *testing.T) {
	for s, want := range map[string]string{"I": "I",
		"I. Kari og Ola": "I. Kari og Ola", "Fyrste del": "Fyrste del",
		"Fyrste Del": "Fyrste Del", "— Del ein —": "Del ein",
		"Part Two": "Part Two", "Del 1": "Del 1",
		"Den gamle brua": "Den gamle brua",
		"— Kua —":        "— Kua —", "": ""} {
		if got := PartName(s); got != want {
			t.Errorf("%q: %q, venta %q", s, got, want)
		}
		label, o := partHeading(s)
		if label != want || !o.Part {
			t.Errorf("%q: yverskrifti er %q", s, label)
		}
		for _, line := range []string{o.Over, o.Title} {
			if !strings.Contains(s, line) {
				t.Errorf("%q: «%s» stend ikkje i boki", s, line)
			}
		}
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
