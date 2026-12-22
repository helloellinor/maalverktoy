package epub

// HTML-en vert teikna av blokkene i den sams modellen (internal/bok),
// so sida og ein lesar som hentar boki som data, hev same teksten og
// same id-ane.

import (
	"html/template"
	"strconv"
	"strings"

	"aasen/internal/bok"
)

// teikn er satsen av blokkene.
func teikn(bb []*bok.Blokk) template.HTML {
	var s strings.Builder
	for _, b := range bb {
		teiknBlokk(&s, b)
	}
	return template.HTML(s.String())
}

func teiknBlokk(s *strings.Builder, b *bok.Blokk) {
	tag, klasse := "p", "tekst"
	switch b.Slag {
	case bok.Skil:
		s.WriteString(`<hr class="skil">` + "\n")
		return
	case bok.Yverskrift:
		switch b.Nivaa {
		case 1:
			klasse = "bokbolk"
		case 2, 3:
			tag = "h" + strconv.Itoa(b.Nivaa)
		}
	case bok.Talar:
		klasse += " kven"
	case bok.Vers:
		klasse += " vers"
		if b.Fyrst {
			klasse += " strofe"
		}
	}
	if b.Inn {
		klasse += " inn"
	}
	s.WriteString("<" + tag + ` class="` + klasse + `"`)
	if b.Id != "" {
		s.WriteString(` id="` + b.Id + `"`)
	}
	s.WriteString(">")
	teiknBitar(s, b.Bitar)
	s.WriteString("</" + tag + ">\n")
}

func teiknBitar(s *strings.Builder, bitar []bok.Bit) {
	for _, b := range bitar {
		if b.Side > 0 {
			// Talet ligg i ein attributt og vert teikna av
			// stilarket, so det korkje kjem med i uppslag, i kort
			// eller i det ein kopierar.
			nr := strconv.Itoa(b.Side)
			s.WriteString(`<span class="sidetal" id="side` + nr +
				`" data-side="` + nr + `"></span>`)
			continue
		}
		slutt := ""
		if b.Href != "" {
			s.WriteString(`<a class="i-tekst" href="` +
				template.HTMLEscapeString(b.Href) +
				`" target="_blank" rel="noreferrer">`)
			slutt = "</a>"
		}
		for _, m := range []struct {
			er        bool
			opn, latt string
		}{
			{b.Kursiv, "<em>", "</em>"},
			{b.Feit, "<strong>", "</strong>"},
			{b.Kapiteel, `<span class="kap">`, "</span>"},
			{b.Heva, "<sup>", "</sup>"},
			{b.Senka, "<sub>", "</sub>"},
		} {
			if m.er {
				s.WriteString(m.opn)
				slutt = m.latt + slutt
			}
		}
		s.WriteString(strings.ReplaceAll(
			template.HTMLEscapeString(b.T), "\n", "<br>"))
		s.WriteString(slutt)
	}
}

// Runs is the HTML of the runs in one block.
func Runs(runs []bok.Bit) template.HTML {
	var s strings.Builder
	teiknBitar(&s, runs)
	return template.HTML(s.String())
}

// Sats er blokkene i kapitlet, ferdig sette.
func (k Kapittel) Sats() template.HTML { return teikn(k.Blokker) }

// Sats er den vanlege satsen i biten, naar han ikkje er eit par.
func (b Bit) Sats() template.HTML { return teikn(b.Blokker) }

// Liner er strofa, line for line.
func (s Strofe) Liner() template.HTML { return teikn(s.liner) }
