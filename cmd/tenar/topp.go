package main

// Det som stend ikring teksten. Ei bok ligg open: hyrno er vegen heim og
// korti, og millom deim ligg bokryggen i sin eigen farge. Han segjer kva
// bok ein er i, kvar og kor langt, og slepper innhaldslista ned
// (malar/topp.html, plass.js).

import "aasen/internal/tekst"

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

	// Other is the translation, on a page that has one (pairs.go).
	Other *besides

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

// Namn er det som stend fremst paa ryggen, stytt som paa hylla.
func (t toppdata) Namn() string {
	if t.Kjelde != "" {
		return t.Kjelde
	}
	return ryggtittel(t.Bok.Rund())
}

// Spine: ryggen ligg yver sida. Paa tittelbladet stend baade namnet og
// innhaldslista paa sida alt.
func (t toppdata) Spine() bool {
	return t.Del >= 0 || t.Cover
}

// Delnamn er det andre paa ryggen: kapitlet, eller yverskrifti aat ein
// artikkel. Eit stykke i éin del heiter det same som delen.
func (t toppdata) Delnamn() string {
	if t.Cover {
		return "Omslag"
	}
	if t.Del < 0 {
		return ""
	}
	n := t.Bok.Delar[t.Del].Namn
	if n == t.Bok.Rund() && t.Kjelde == "" {
		return ""
	}
	return n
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

// Syner: det er noko aa segja um kor langt ein er komen.
func (t toppdata) Syner() bool { return t.Del >= 0 || t.Stad != nil }

const (
	faaDelar  = 8   // so faa delar stend i éi spalta, og er store
	minstHakk = 1.5 // prosent millom tvo hakk, og ut til endane
)

// Hakk er kvar dei store delane byrjar, i prosent: bolkane i boki, eller
// aktene naar det er faa av deim. Elles er framgangslina heil.
func (t toppdata) Hakk() (ut []float64) {
	delar, alt := t.Bok.Delar, float64(t.Bok.Ord)
	if alt == 0 {
		return nil
	}
	sist, iBolk, fyre := 0.0, false, 0
	for i, d := range delar {
		stor := len(delar) <= faaDelar ||
			iBolk && d.Bolk != delar[i-1].Bolk
		iBolk = iBolk || d.Bolk != ""
		p := 100 * float64(fyre) / alt
		fyre += d.Ord
		if stor && p-sist >= minstHakk && 100-p >= minstHakk {
			ut = append(ut, p)
			sist = p
		}
	}
	return ut
}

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
