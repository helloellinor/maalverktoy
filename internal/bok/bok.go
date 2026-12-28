// Package bok er den eine forma alle bøkene hev, same um teksten kjem
// fraa TEI, EPUB, Markdown eller Grammatikken: ei bok er delar, ein del
// er blokker, og ei blokk er bitar av tekst med same merking.
//
// Forma er skildra i SPEC.md, og JSON-namni her er dei som stend der.
// Teksten er NFC, og plassar i henne vert talde i UTF-16-einingar, slik
// JavaScript og Kotlin tel.
package bok

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode/utf16"
)

// Slag paa blokker.
const (
	Yverskrift = "heading"
	Replikk    = "speech"
	Anvisning  = "direction"
	Avsnitt    = "para"
	Vers       = "verse"
	Talar      = "speaker" // namnet paa den som talar, i ei EPUB
	Merknad    = "remark"
	Tabell     = "table"
	Skil       = "break"  // eit skil i teksten, utan ord
	Figure     = "figure" // a picture; the runs are its caption
	Note       = "note"   // ei note; Nr er merket hennar
	// Code er programkode: kvart mellomrom og kvart lineskift gjeld.
	Code = "code"
)

// Bok er ei heil bok.
type Bok struct {
	Id       string   `json:"id"`
	Slag     string   `json:"kind"` // «play», «grammar», «book», «article»
	Tittel   string   `json:"title"`
	Forf     string   `json:"author"`
	Maal     string   `json:"lang"`
	Aar      int      `json:"year,omitempty"`
	Kjelde   string   `json:"source,omitempty"`
	Personar []Person `json:"cast,omitempty"`
	Delar    []Del    `json:"parts"`
	// Extent is "opening" or "unsure" when an article may not be here
	// in full (internal/article).
	Extent string `json:"extent,omitempty"`
}

// Person er éi rolla i eit skodespel.
type Person struct {
	Id        string `json:"id"`
	Namn      string `json:"name"`
	Skildring string `json:"desc,omitempty"`
	Replikkar int    `json:"speeches"`
	Ord       int    `json:"words"`
}

// Del er ei akt, eit kapittel eller ein del av Grammatikken.
type Del struct {
	Id     string `json:"id"` // «a3»: den tridje delen i boki
	Tittel string `json:"title"`
	Slag   string `json:"kind,omitempty"` // front.go
	// Section er heile namnet paa bolken delen høyrer til. PartPage: delen
	// er sida til bolken sjølv, og hev berre namnet hans.
	Section  string   `json:"section,omitempty"`
	PartPage bool     `json:"partPage,omitempty"`
	Rights   bool     `json:"-"` // fili kallar han sida med rettane
	Blokker  []*Blokk `json:"blocks"`
}

// Blokk er ei eining i satsen.
type Blokk struct {
	// Id vert gjeven éin gong og aldri bytt (idar.go).
	Id    string `json:"id"`
	Slag  string `json:"kind"`
	Nivaa int    `json:"level,omitempty"` // yverskrifter, fraa 1
	Label string `json:"label,omitempty"` // «Kapittel 1: Siss»
	// Opening er yverskrifti delt i linor (opening.go).
	Opening *Opening  `json:"opening,omitempty"`
	Nr      string    `json:"n,omitempty"` // «112», «a», «76»
	Kven    []string  `json:"who,omitempty"`
	Talar   string    `json:"speaker,omitempty"`
	Maal    string    `json:"lang,omitempty"`  // naar han er ein annan
	Par     string    `json:"pair,omitempty"`  // strofa i eit tvimaalt dikt
	Fyrst   bool      `json:"start,omitempty"` // opnar strofa, ramma, koden
	Inn     bool      `json:"quote,omitempty"` // sitat, med innrykk
	Boks    bool      `json:"box,omitempty"`   // i ei ramma attmed
	Bitar   []Bit     `json:"runs,omitempty"`
	Rader   [][]Celle `json:"rows,omitempty"`

	Picture *Picture `json:"picture,omitempty"`

	Role Role `json:"-"` // paa sidone fyre teksten (front.go)
}

// Picture is the picture in a figure. Src is a file name.
type Picture struct {
	Src    string `json:"src"`
	Alt    string `json:"alt,omitempty"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}

// Celle er éi ruta i ein tabell.
type Celle struct {
	Spenn int   `json:"span,omitempty"`
	Ned   int   `json:"down,omitempty"` // so mange rader fyller ho
	Hovud bool  `json:"head,omitempty"`
	Bitar []Bit `json:"runs"`
}

// NoteRef er merket i teksten som viser til ei note. Noti kann standa i
// ein annan del av boki.
type NoteRef struct {
	Part  string `json:"part"`
	Block string `json:"block"`
	Mark  string `json:"mark"`
	Til   *Blokk `json:"-"` // noti sjølv
}

// Bit er tekst med same merking. «\n» skil linone i ei blokk.
type Bit struct {
	T        string `json:"t"`
	Anv      bool   `json:"dir,omitempty"` // sceneanvisning
	Kursiv   bool   `json:"em,omitempty"`
	Feit     bool   `json:"b,omitempty"`
	Kapiteel bool   `json:"sc,omitempty"`
	Heva     bool   `json:"sup,omitempty"`
	Senka    bool   `json:"sub,omitempty"`
	Code     bool   `json:"code,omitempty"` // skrivemaskinskrift
	Side     int    `json:"page,omitempty"` // her byrjar sida; T er tom
	Href     string `json:"href,omitempty"` // a link to the web
	// Eit bilete i lina, og eit notemerke. T er tom hjaa baae, so
	// plassane i teksten er dei same med og utan.
	Picture *Picture `json:"picture,omitempty"`
	Note    *NoteRef `json:"note,omitempty"`
}

// utanTekst segjer um biten er eit merke i teksten og ikkje tekst.
func (b *Bit) utanTekst() bool {
	return b.Side > 0 || b.Picture != nil || b.Note != nil
}

// Tekst er blokki som rein tekst, slik plassane i henne vert talde. I ein
// tabell endar yverskrifti og kvar rad med «\n», og kvar ruta med ein
// tabulator, so tvo ord aldri vert til eitt.
func (b *Blokk) Tekst() string { return b.joined("\n") }

// joined er teksten med sep millom yverskrifti yver ein tabell og den
// fyrste ruta.
func (b *Blokk) joined(sep string) string {
	var s strings.Builder
	for _, x := range b.Bitar {
		s.WriteString(x.T)
	}
	if s.Len() > 0 && len(b.Rader) > 0 {
		s.WriteString(sep)
	}
	for _, r := range b.Rader {
		for _, c := range r {
			for _, x := range c.Bitar {
				s.WriteString(x.T)
			}
			s.WriteString("\t")
		}
		s.WriteString("\n")
	}
	return s.String()
}

// CaptionEnd er plassen til skiljet etter yverskrifti i ein tabell, eller
// -1 utan. Fram til 2026-12-27 var det ikkje noko skilje, og ein plass som
// er skriven ned fyrr, er éin mindre etter denne staden.
func (b *Blokk) CaptionEnd() int {
	n := 0
	for _, x := range b.Bitar {
		n += Lengd(x.T)
	}
	if n == 0 || len(b.Rader) == 0 {
		return -1
	}
	return n
}

// Lengd er talet paa UTF-16-einingar i s.
func Lengd(s string) int { return len(utf16.Encode([]rune(s))) }

// merke er fingeravtrykket av blokki. Det gjeng i idtavla; teksten
// sjølv gjer det ikkje. Skiljet etter yverskrifti i ein tabell er ikkje med:
// det kom seinare, og blokki skal halda id-en sin.
func (b *Blokk) merke() string {
	slag := b.Slag
	if slag == Code {
		slag = Avsnitt // det var koden fyrr han fekk sitt eige slag
	}
	h := sha256.Sum256([]byte(slag + "\x00" + b.Talar + "\x00" +
		strings.Join(strings.Fields(b.joined("")), " ")))
	return hex.EncodeToString(h[:6])
}

// like segjer um tvo bitar hev same merkingi.
func like(a, b Bit) bool {
	a.T, b.T = "", ""
	return a == b && !a.utanTekst()
}

// Merge slær saman bitar med same merking.
func Merge(inn []Bit) []Bit {
	var ut []Bit
	for _, b := range inn {
		if n := len(ut); n > 0 && like(ut[n-1], b) {
			ut[n-1].T += b.T
			continue
		}
		ut = append(ut, b)
	}
	return ut
}

// Reins trekkjer i hop mellomrom slik ein nettlesar gjer det, og slær
// saman bitar med same merking. Etterpaa er teksten i modellen den same
// som teksten paa sida, so plassar i den eine gjeld i den andre.
func Reins(inn []Bit) []Bit {
	var ut []Bit
	rom := true // eit mellomrom her er alt teke med
	for _, b := range inn {
		if b.utanTekst() {
			b.T = ""
			rom = rom && b.Side > 0
			ut = append(ut, b)
			continue
		}
		var s strings.Builder
		for _, r := range b.T {
			switch r {
			case ' ', '\t', '\r', '\f':
				if !rom {
					s.WriteByte(' ')
				}
				rom = true
				continue
			case '\n':
				rom = true
			default:
				rom = false
			}
			s.WriteRune(r)
		}
		b.T = s.String()
		if b.T == "" {
			continue
		}
		if n := len(ut); n > 0 && like(ut[n-1], b) {
			ut[n-1].T += b.T
			continue
		}
		ut = append(ut, b)
	}
	// Romet i enden av blokki syner ikkje.
	for i := len(ut) - 1; i >= 0; i-- {
		if ut[i].utanTekst() {
			if ut[i].Side > 0 {
				continue
			}
			break // romet fyre biletet syner
		}
		ut[i].T = strings.TrimRight(ut[i].T, " \n")
		if ut[i].T != "" {
			break
		}
		ut = append(ut[:i], ut[i+1:]...)
	}
	return ut
}
