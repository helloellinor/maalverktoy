package bok

// Sidone fyre og etter teksten: umslaget, tittelbladet og sida med
// rettane. Filene hev deim som vanlege delar, so dei vert kjende paa det
// som stend der. Forma stend i SPEC.md.

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Slag paa delar. Dei fleste hev ikkje noko.
const (
	CoverPart     = "cover"
	TitlePart     = "title"
	CopyrightPart = "copyright"
)

const (
	frontParts = 6    // so langt inn i boki kann ei slik sida standa
	backParts  = 3    // og so langt fraa enden
	titleSize  = 400  // det meste eit tittelblad hev av tekst
	rightsSize = 2500 // og det meste sida med rettane hev
	// Er sida kalla det i fili, kann ho standa lenger inn og vera lenger.
	namedParts = 10
	namedSize  = 4000
	footSize   = 60 // namnet paa forlaget nedst paa tittelbladet
)

// rights er det som stend der rettane stend. Ordet «copyright» aaleine
// stend òg i innhaldslista.
var rights = regexp.MustCompile(`©|\bISBN\b|` +
	`(?i:\bcopyright\b[\s:,]*(\(c\)|\d{4})|\brights reserved\b)`)

// aboutRights er det som i det minste stend paa ei sida som er kalla
// sida med rettane, løyvet eller kolofonen.
var aboutRights = regexp.MustCompile(`(?i)©|\bISBN|copyright|` +
	`åndsverk|\b(opp|op|upp)hav[os]|\brett(ar\b|ighe)|rättighet|` +
	`public domain|\be-?bo?ok|\bpublish|f[oö]rlag|\butg[ie]v`)

// contents er yverskrifti paa innhaldslista, som òg kann ha tittelen i seg.
var contents = regexp.MustCompile(`(?i)^\s*(table of )?contents\s*$|` +
	`^\s*(innh[ao]ld|indhold|innehåll)\pL*\s*$`)

func lettersOf(t string) string {
	var s strings.Builder
	for _, r := range t {
		if letterOrDigit(r) {
			s.WriteRune(unicode.ToLower(r))
		}
	}
	return s.String()
}

// isTitle segjer um blokki er tittelen paa boki. Den eine kann hava meir
// attaat enn den andre: «Huset» og «Huset: ei soga».
func isTitle(bl *Blokk, title string) bool {
	whole, text := lettersOf(title), bl.Tekst()
	head, _, more := strings.Cut(text, ":")
	t := lettersOf(text)
	return t != "" && (t == whole ||
		len([]rune(t)) >= 4 && strings.HasPrefix(whole, t) ||
		more && lettersOf(head) == whole)
}

// titleAt er plassen til tittelen paa tittelbladet. Han er -1 naar delen
// ikkje er eit slikt blad.
func titleAt(d *Del, title string) int {
	if d.size() > titleSize {
		return -1
	}
	for i, bl := range d.Blokker {
		if contents.MatchString(bl.Tekst()) {
			return -1
		}
		if isTitle(bl, title) {
			return i
		}
	}
	return -1
}

func (d *Del) size() (n int) {
	for _, bl := range d.Blokker {
		n += Lengd(bl.Tekst())
	}
	return n
}

// Before er kor stor deil av teksten som stend fyre blokki.
func (d *Del) Before(id string) float64 {
	n, all := 0, d.size()
	for _, bl := range d.Blokker {
		if bl.Id == id {
			return float64(n) / float64(max(1, all))
		}
		n += Lengd(bl.Tekst())
	}
	return 0
}

func (d *Del) hasRights() bool {
	for _, bl := range d.Blokker {
		if rights.MatchString(bl.Tekst()) {
			return d.size() <= rightsSize
		}
	}
	return false
}

// namedRights segjer um delen er ei slik sida etter fili sjølv.
func (d *Del) namedRights() bool {
	return d.Rights && d.size() <= namedSize &&
		slices.ContainsFunc(d.Blokker, func(bl *Blokk) bool {
			return aboutRights.MatchString(bl.Tekst())
		})
}

// SetKinds finn sidone fyre og etter teksten. cover: fyrste delen er
// umslaget. Tittelen paa boki lyt vera den rette.
func (b *Bok) SetKinds(cover bool) {
	found := false
	for i := range b.Delar[:min(frontParts, len(b.Delar))] {
		d := &b.Delar[i]
		switch {
		case i == 0 && cover:
			d.Slag = CoverPart
		case d.hasRights():
			d.setRights()
			found = true
		default:
			if at := titleAt(d, b.Tittel); at >= 0 {
				d.Slag = TitlePart
				d.setRoles(at)
			}
		}
	}
	// Ei bok kann hava fleire: løyvet fremst og kolofonen bak.
	for i := range b.Delar {
		d := &b.Delar[i]
		ends := i < namedParts || i >= len(b.Delar)-backParts
		if ends && d.Slag != CoverPart && d.Slag != CopyrightPart &&
			d.namedRights() {
			d.setNamedRights()
		}
	}
	// Stend rettane fremst, er det bak helst lysingar for andre bøker.
	for i := len(b.Delar) - 1; !found && i >= frontParts &&
		i >= len(b.Delar)-backParts; i-- {
		if d := &b.Delar[i]; d.hasRights() {
			d.setRights()
			found = true
		}
	}
}

func (d *Del) setRights() {
	d.Slag = CopyrightPart
	for _, bl := range d.Blokker {
		bl.Role = RoleRights
	}
}

// setNamedRights let yverskrifti standa: slike sidor hev gjerne ei.
func (d *Del) setNamedRights() {
	d.Slag = CopyrightPart
	for _, bl := range d.Blokker {
		if bl.Role = RoleRights; bl.Slag == Yverskrift {
			bl.Role = ""
		}
	}
}

// Role er kva ei blokk er paa tittelbladet og paa sida med rettane.
type Role string

const (
	RoleAuthor    Role = "title-author" // det som stend yver tittelen
	RoleTitle     Role = "title-main"
	RoleAbout     Role = "title-about"     // det som er sagt um boki
	RolePublisher Role = "title-publisher" // forlaget, nedst
	RoleRights    Role = "rights"
)

// setRoles merkjer blokkene paa tittelbladet; tittelen er blokk at.
func (d *Del) setRoles(at int) {
	foot := at
	for i, bl := range d.Blokker {
		switch {
		case i < at:
			bl.Role = RoleAuthor
		case i == at:
			bl.Role = RoleTitle
		default:
			bl.Role = RoleAbout
			if bl.Tekst() != "" || bl.Picture != nil {
				foot = i
			}
		}
	}
	if last := d.Blokker[foot]; foot > at &&
		Lengd(last.Tekst()) <= footSize {
		last.Role = RolePublisher
	}
}

// Ordinary skriv titlar, yverskrifter og namn i vanlege bokstavar. Det
// skal gjerast etter at blokkene hev fenge id, for idtavla held merket av
// teksten slik han er prenta.
func (b *Bok) Ordinary(h *Headings) {
	for i := range b.Personar {
		b.Personar[i].Namn = Name(b.Personar[i].Namn, "")
	}
	for i := range b.Delar {
		d := &b.Delar[i]
		title := h.PartTitle(b, d, d.Tittel)
		switch d.Slag {
		case CopyrightPart: // stend som prenta
		case CoverPart:
			for _, bl := range d.Blokker {
				bl.spell(b.Forf, func(t, _ string) string {
					return h.bookTitle(b, t, Name)
				})
			}
		case TitlePart:
			b.titlePage(h, d)
		default:
			h.chapter(d)
		}
		d.Tittel = title
	}
}

// chapter skriv yverskriftene og namni i eit vanleg kapittel.
func (h *Headings) chapter(d *Del) {
	for _, bl := range d.Blokker {
		bl.Talar = Name(bl.Talar, "")
		switch bl.Slag {
		case Yverskrift:
			bl.spell(d.Tittel, func(t, s string) string {
				return h.Spell(t, s, bl.Maal)
			})
		case Talar:
			bl.spell("", Name)
		}
	}
}

// PartTitle er title, namnet paa delen, skrive som i yverskrifti naar ho
// er i vanlege bokstavar.
func (h *Headings) PartTitle(b *Bok, d *Del, title string) string {
	source, lang := b.Tittel, ""
	for _, bl := range d.Blokker {
		if bl.Slag != Yverskrift {
			continue
		}
		if t := bl.Tekst(); !IsCaps(t) {
			if _, ok := Like(title, t); ok {
				return h.Spell(title, t, bl.Maal)
			}
		} else if lang == "" {
			lang = bl.Maal
		}
	}
	return h.Spell(title, source, lang)
}

// bookTitle er teksten skriven som tittelen paa boki, naar det er han, og
// elles slik other segjer.
func (h *Headings) bookTitle(b *Bok, t string,
	other func(t, source string) string) string {
	if s, ok := Like(t, b.Tittel); ok {
		if IsCaps(s) {
			s = t
		}
		return h.Spell(s, b.Forf, "")
	}
	return other(t, b.Forf)
}

func (b *Bok) titlePage(h *Headings, d *Del) {
	for _, bl := range d.Blokker {
		spell := func(t, s string) string { return h.Spell(t, s, "") }
		switch about := spell; bl.Role {
		case RoleAuthor, RolePublisher:
			spell = Name
		case RoleTitle:
			spell = func(t, _ string) string {
				return h.bookTitle(b, t, about)
			}
		}
		bl.spell(b.Forf, spell)
	}
}

// spell byter bokstavane i blokki; f fær teksten og source. Lengdi er
// den same, so kvar bit held sine.
func (b *Blokk) spell(source string, f func(t, source string) string) {
	var s strings.Builder
	for _, x := range b.Bitar {
		s.WriteString(x.T)
	}
	was := s.String()
	now := f(was, source)
	if now == was || Lengd(now) != Lengd(was) {
		return
	}
	rest := []rune(now)
	for i := range b.Bitar {
		n := len([]rune(b.Bitar[i].T))
		b.Bitar[i].T, rest = string(rest[:n]), rest[n:]
	}
}

// FindTitle er tittelen skriven som boki sjølv skriv honom, naar han er i
// versalar i fili.
func (h *Headings) FindTitle(b *Bok) string {
	if !IsCaps(b.Tittel) {
		return b.Tittel
	}
	for i := range b.Delar {
		for _, bl := range b.Delar[i].Blokker {
			t := bl.Tekst()
			if IsCaps(t) || len(t) > len(b.Tittel)+footSize {
				continue
			}
			if s, ok := Like(b.Tittel, t); ok {
				return s
			}
		}
	}
	return h.Spell(b.Tittel, "", "")
}
