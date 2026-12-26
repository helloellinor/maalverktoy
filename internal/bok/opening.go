package bok

// Korleis ein bolk og eit kapittel opnar seg paa sida: nummeret i smaatt
// millom tvo linor, og namnet i stort under. Bolken er mykje større enn
// kapitlet. Nettlesaren og telefonen teiknar etter dette.

import "strings"

// Opening er linone ei yverskrift vert vist som. Tome linor er burte.
type Opening struct {
	Part  bool   `json:"part,omitempty"`  // ein bolk
	Over  string `json:"over,omitempty"`  // «I», «Kapittel 2»
	Title string `json:"title,omitempty"` // «Siss og Unn», «Unn»
}

// setOpenings set Opening paa yverskriftene som opnar eit kapittel: dei
// som hev ein Label, den fyrste i delen, og «Chapter 3» midt i ein del.
func (d *Del) setOpenings() {
	bb, start := d.Blokker, true
	for i, x := range bb {
		if !x.heading() || x.Boks {
			start = start && x.Slag == Figure
			continue
		}
		text := strings.TrimSpace(x.Tekst())
		opens := start || x.Nivaa < 3 && isChapterLine(firstLine(text))
		start = false
		var next *Blokk
		if i+1 < len(bb) && bb[i+1].heading() && !bb[i+1].Boks {
			next = bb[i+1]
		}
		if x.Opening == nil {
			if !opens {
				continue
			}
			x.Opening = openingOf(text)
			x.Opening.Part = x.Nivaa == 1 || isPartLine(firstLine(text))
		}
		if next == nil || next.Label != "" || !x.isOver(next) {
			continue
		}
		// Namnet stend i ei yverskrift for seg.
		if x.Label != "" {
			text = x.Opening.Title
		}
		part := x.Opening.Part
		x.Opening = &Opening{Part: part, Over: text}
		next.Opening = &Opening{Part: part,
			Title: strings.TrimSpace(next.Tekst())}
	}
}

// isOver segjer um x er lina yver namnet, og next er namnet.
func (x *Blokk) isOver(next *Blokk) bool {
	t := x.Opening.Title
	if next.Nivaa > max(x.Nivaa, 2) ||
		isLineOver(strings.TrimSpace(next.Tekst())) {
		return false
	}
	return next.Nivaa == 2 && x.Nivaa == 3 || isLineOver(t)
}

// openingOf er linone i ei yverskrift som stend som i boki. Ei line som
// «Chapter 1» fremst høyrer yver namnet.
func openingOf(text string) *Opening {
	over, title, cut := strings.Cut(text, "\n")
	over, title = strings.TrimSpace(over), strings.TrimSpace(title)
	if cut && title != "" && isLineOver(over) {
		return &Opening{Over: over, Title: title}
	}
	return &Opening{Title: text}
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return strings.TrimSpace(s)
}

// isLineOver: «3», «Chapter 3», «Part II», «Spotlight on:».
func isLineOver(s string) bool {
	n, name := numbered(s)
	return n > 0 && name == "" || isChapterLine(s) ||
		strings.HasSuffix(s, ":")
}

func isChapterLine(s string) bool {
	return reChapterWord.MatchString(s) || isPartLine(s)
}

func isPartLine(s string) bool { return rePartWord.MatchString(s) }
