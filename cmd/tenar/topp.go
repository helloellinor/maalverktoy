package main

// Det som stend ikring teksten. Ei bok ligg open: hyrno er vegen heim og
// korti, namnet øvst paa sida slepper innhaldslista ned, og nedst stend
// kor langt ein er komen (malar/topp.html, plass.js).

import (
	"strings"

	"aasen/internal/tekst"
)

type toppdata struct {
	Bok      *hyllebok
	Del      int // indeks i Bok.Delar; -1 paa tittelbladet
	Stad     *lesestad
	Forfalne int
	Read     bool        // marked as read (read.go)
	Kjelde   string      // ein artikkel syner kvar han kjem ifraa
	Lang     string      // maalet i namnet paa artikkelen
	Cover    bool        // sida med umslaget, fyre fyrste delen
	Home     []*hyllebok // homeSpines

	// Berre i Grammatikken (grammar.go): den siste §, og yverskriftene i
	// delen ein er i.
	LastParagraph string
	Headings      []tekst.Peikar
}

// topp er stonga paa ei side i boki id.
func (b *Bibliotek) topp(id string, del int) toppdata {
	_, read := b.readMarks()[id]
	return toppdata{Bok: b.anyBook(id), Del: del, Read: read,
		Stad: b.plass.hent(id), Forfalne: b.kort.forfalne(),
		Home: b.homeSpines()}
}

// Merkt: eit merkeband ligg i boki naar ein er inne i henne.
func (t toppdata) Merkt() bool { return t.Del >= 0 || t.Stad != nil }

// brote er ein tekst med det siste ordet for seg, so pili etter det
// aldri vert ståande aaleine paa ei line.
type brote struct{ Fyre, Siste string }

func brjot(s string) brote {
	i := strings.LastIndexByte(s, ' ') + 1
	return brote{s[:i], s[i:]}
}

// Namn er det som stend fremst paa ryggen, stytt som paa hylla.
func (t toppdata) Namn() brote {
	if t.Kjelde != "" {
		return brjot(t.Kjelde)
	}
	return brjot(ryggtittel(t.Bok.Rund()))
}

// ordFyre er talet paa ord fyre del i.
func (bk *hyllebok) ordFyre(i int) (n int) {
	for _, d := range bk.Delar[:i] {
		n += d.Ord
	}
	return n
}

// Fyre og DelOrd er det plass.js treng til aa rekna prosenten medan ein
// rullar.
func (t toppdata) Fyre() int { return t.Bok.ordFyre(max(0, t.Del)) }

func (t toppdata) DelOrd() int {
	if t.Del < 0 {
		return 0
	}
	return t.Bok.Delar[t.Del].Ord
}

// Prosent er kor langt ein er komen: til bokmerket paa tittelbladet, og
// til byrjingi av delen elles, til plass.js hev maalt.
func (t toppdata) Prosent() int {
	if t.Del < 0 {
		return t.Bok.Prosent(t.Stad)
	}
	return t.Bok.Prosent(&lesestad{Del: t.Del})
}

// faaDelar: so faa delar stend i éi spalta.
const faaDelar = 8

// toppbit er ei rad i innhaldslista.
type toppbit struct {
	*bokdel
	No     bool // sida ein er paa
	Her    bool // der ein er komen: sida, eller bokmerket
	Lesen  bool
	Fyrst  bool   // fyrste i bolken sin
	Attaat string // «§ 1–12», og lengdi paa tittelbladet
}

func (t toppdata) Bitar() []toppbit {
	ut := make([]toppbit, len(t.Bok.Delar))
	her := t.Del
	if her < 0 && t.Stad != nil {
		her = t.Stad.Del
	}
	bolk := ""
	for i := range t.Bok.Delar {
		d := &t.Bok.Delar[i]
		ut[i] = toppbit{bokdel: d, No: i == t.Del, Her: i == her,
			Lesen: i < her, Fyrst: d.Bolk != bolk, Attaat: d.Merk}
		if t.Del < 0 && !t.Cover && d.Merk == "" {
			ut[i].Attaat = d.Lengd
		}
		bolk = d.Bolk
	}
	return ut
}

// Mange: ei lang liste vert sett i spaltor.
func (t toppdata) Mange() bool { return len(t.Bok.Delar) > faaDelar }

// Rutor: kapitli heiter berre 1, 2, 3 …, og stend i rutor i staden for
// kvar si line.
func (t toppdata) Rutor() bool {
	for _, d := range t.Bok.Delar {
		if !d.Tal {
			return false
		}
	}
	return true
}
