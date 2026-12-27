package bok

// Yverskrifti slik ho skal lesast. I prenten stend «1» øvst paa sida;
// paa ein skjerm vert det «Kapittel 1». Bolkane heiter det boki sjølv
// kallar deim: «I», «Fyrste del». Der legg me aldri «Del» til.
// Teksten i blokkene er urørd, so merki held plassen sin.

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// mostChapters: eit større tal er eit aarstal, og ikkje eit kapittel.
const mostChapters = 200

var (
	// Eit tal hev punktum eller lineskifte etter seg, eller stend aaleine.
	// «I» i «I skogen» er eit ord.
	reNumbered = regexp.MustCompile(
		`^([IVXLC]+|\d+)(?:\.?$|\.\s+|[^\S\n]*\n\s*)(.*)$`)
	reOrdinalPart = regexp.MustCompile(`(?i)^(\pL+) del\.?$`)
	reCountedPart = regexp.MustCompile(`(?i)^del (\pL+)\.?$`)
	rePartWord    = regexp.MustCompile(`(?i)^(?:del|part) \w+\.?$`)
	reChapterWord = regexp.MustCompile(`(?i)^(?:chapter|kapit\w+) \S+$`)
	// «1», «1. Siss» og «Chapter One: Siss», men ikkje «1.1 Siss».
	reCountedChapter = regexp.MustCompile(
		`(?i)^(?:(?:kapit\pL*|chapter)\s+\S|\d+\.?(?:\s|$))`)
	ordinals = map[string]int{"første": 1, "fyrste": 1, "andre": 2,
		"anden": 2, "annen": 2, "annan": 2, "tredje": 3, "fjerde": 4,
		"femte": 5, "sjette": 6, "sjuande": 7}
	counts = map[string]int{"ein": 1, "en": 1, "to": 2, "tre": 3,
		"fire": 4, "fem": 5, "seks": 6, "sju": 7, "syv": 7}
)

// numbered er talet fremst i s, og namnet etter det.
func numbered(s string) (n int, name string) {
	m := reNumbered.FindStringSubmatch(s)
	if m == nil {
		return 0, ""
	}
	if n, _ = strconv.Atoi(m[1]); n == 0 {
		n = romanNumber(m[1])
	}
	if n > mostChapters {
		return 0, ""
	}
	return n, m[2]
}

// IsNumbered segjer um s er «I», «1» eller «1. Jord».
func IsNumbered(s string) bool {
	n, _ := numbered(s)
	return n > 0
}

// IsCountedChapter segjer um s er eit kapittel med nummeret sitt.
func IsCountedChapter(s string) bool {
	return reCountedChapter.MatchString(s)
}

// romanNumber er 0 naar s ikkje er skrive som eit romartal skal.
func romanNumber(s string) (n int) {
	left := s
	for _, v := range []struct {
		s string
		n int
	}{{"C", 100}, {"XC", 90}, {"L", 50}, {"XL", 40}, {"X", 10},
		{"IX", 9}, {"V", 5}, {"IV", 4}, {"I", 1}} {
		for i := 0; i < 3 && strings.HasPrefix(left, v.s); i++ {
			n, left = n+v.n, left[len(v.s):]
			if len(v.s) == 2 {
				break
			}
		}
	}
	if left != "" {
		return 0
	}
	return n
}

const partDashes = " —–-"

// partNumber les «Fyrste del» og «— Del ein —», og er 0 for alt anna.
func partNumber(s string) int {
	s = strings.ToLower(strings.Trim(s, partDashes))
	if m := reOrdinalPart.FindStringSubmatch(s); m != nil {
		return ordinals[m[1]]
	}
	if m := reCountedPart.FindStringSubmatch(s); m != nil {
		return counts[m[1]]
	}
	return 0
}

// PartMark er merket paa ein bolk som ikkje hev anna namn: «I», «[ I ]»,
// «Del 1» og «Fyrste del», utan pynten ikring. Elles er det tomt.
func PartMark(s string) string {
	s = strings.Trim(s, partDashes+"[]")
	n, name := numbered(s)
	if n > 0 && name == "" || partNumber(s) > 0 ||
		rePartWord.MatchString(s) {
		return s
	}
	return ""
}

// PartName er namnet paa ein bolk, med ordi i boki. Strekane kring «— Del
// ein —» og klamrone kring «[ I ]» er pynt.
func PartName(s string) string {
	if strings.HasPrefix(s, "[") && PartMark(s) != "" {
		return PartMark(s)
	}
	if partNumber(s) > 0 {
		return strings.Trim(s, partDashes)
	}
	return s
}

func withName(label, name string) string {
	if name == "" {
		return label
	}
	return label + ": " + name
}

// partHeading er yverskrifti til ein bolk. «I. Siss og Unn» hev nummeret
// yver namnet. Hev han ikkje namn, er nummeret tittelen hans.
func partHeading(s string) (string, *Opening) {
	label := PartName(s)
	if n, name := numbered(s); n > 0 && name != "" {
		over := strings.TrimRight(strings.TrimSuffix(s, name), ". \t\n")
		return label, &Opening{Part: true, Over: over, Title: name}
	}
	return label, &Opening{Part: true, Title: label}
}

// chapterHeading er yverskrifti til eit kapittel, eller "" naar ho skal
// standa som i boki. first: bolken byrjar her.
func chapterHeading(part, chapter string, first bool) (string, *Opening) {
	n, name := numbered(chapter)
	if chapter == "" || chapter[0] > '9' {
		n = 0 // romartal paa kapittel stend som i boki
	}
	switch {
	case part == "" && (n == 0 || name != ""):
		return "", nil
	case n > 0:
		label := fmt.Sprintf("Kapittel %d", n)
		if name == "" {
			return label, &Opening{Title: label}
		}
		return withName(label, name), &Opening{Over: label, Title: name}
	case first || reChapterWord.MatchString(chapter):
		return chapter, &Opening{Title: chapter}
	}
	return "", nil
}

// isPartHeading segjer um s er namnet paa ein bolk og next eit kapittel.
func isPartHeading(s, next string) bool {
	if !rePartWord.MatchString(s) && partNumber(s) == 0 {
		return false
	}
	n, name := numbered(next)
	return n > 0 && name == "" || reChapterWord.MatchString(next)
}

// LabelHeadings set Label paa yverskriftene til kapitli. sections er
// bolken kvar del av boki høyrer til, eller "".
func (b *Bok) LabelHeadings(sections []string) {
	for i := range b.Delar {
		d := &b.Delar[i]
		// Paa sida med rettane er det berre ei yverskrift utan Role.
		if d.Slag == "" || d.Slag == CopyrightPart {
			d.labelHeadings(sections[i])
			d.setOpenings()
		}
	}
}

func (d *Del) labelHeadings(section string) {
	bb := d.Blokker
	for len(bb) > 0 && bb[0].Slag == Figure {
		bb = bb[1:]
	}
	if len(bb) == 0 || !bb[0].heading() {
		return
	}
	h, first := bb[0], false
	text := strings.TrimSpace(h.Tekst())
	if len(bb) > 1 && bb[1].heading() {
		next := strings.TrimSpace(bb[1].Tekst())
		if h.Nivaa == 1 || isPartHeading(text, next) {
			h.Nivaa, first, section = 1, true, text
			h.Label, h.Opening = partHeading(text)
			if d.PartPage {
				// Sida hev berre bolken: merket, og namnet hans.
				h.Opening = &Opening{Part: true, Over: h.Label}
				bb[1].Label = next
				bb[1].Opening = &Opening{Part: true, Title: next}
				return
			}
			h, text, bb = bb[1], next, bb[1:]
		}
	} else if h.Nivaa == 1 || partNumber(text) > 0 {
		h.Nivaa = 1
		h.Label, h.Opening = partHeading(text)
		return
	}
	h.Label, h.Opening = chapterHeading(section, text, first)
	if !first {
		return
	}
	// Sume filer hev alle kapitli i bolken.
	for _, x := range bb[1:] {
		t := strings.TrimSpace(x.Tekst())
		if n, name := numbered(t); x.heading() &&
			x.Nivaa == h.Nivaa && n > 0 && name == "" {
			x.Label, x.Opening = chapterHeading(section, t, false)
		}
	}
}

func (b *Blokk) heading() bool {
	return b.Slag == Yverskrift && b.Role == ""
}
