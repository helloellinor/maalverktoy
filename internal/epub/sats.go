package epub

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"aasen/internal/bok"
)

// Kvart forlag kallar verslinene noko eige (vers, b1f, l, line …), so
// klassane seier lite. Det som held, er forma: ein klasse som kjem
// mange gonger, og som nesten berre ber stutte liner, er vers.
const (
	versLina = 70 // teikn; lengre enn dette er prosa
	versTal  = 8  // so mange liner fyrr me trur det er eit dikt
	versDel  = 85 // prosent av linene som maa vera stutte
)

// blokk er ei blokk i satsen fyrr ho vert skriven ut.
type blokk struct {
	slag   string // p, h2, h3, hr, table, figure, note
	klasse string // klassen i kjelda, til versgjetinga
	inn    bool   // i eit sitat (blockquote)
	boks   bool   // i ei ramma attmed teksten (aside)
	pre    bool   // <pre>
	item   bool   // eit punkt i ei lista
	opnar  bool   // den fyrste i ramma
	bitar  []bok.Bit
	rader  [][]bok.Celle
	bilete *bok.Picture
	tekst  strings.Builder
	ut     *bok.Blokk // blokka i modellen, nil naar ho ikkje er med
	// alle er ut og bileti som stod i blokka, i rekkja paa sida.
	alle []*bok.Blokk
}

// legg set bitar i blokka.
func (b *blokk) legg(bitar []bok.Bit) {
	b.bitar = append(b.bitar, bitar...)
	for _, x := range bitar {
		b.tekst.WriteString(x.T)
	}
}

// bilete tek dei store bileti ut or blokka: dei stend for seg sjølve,
// fyre teksten eller etter honom. Eit lite bilete, t.d. eit teikn eller
// ein formel, vert verande i lina.
func (b *blokk) storeBilete() (fyre, etter []*bok.Picture) {
	tom := rein(b.tekst.String()) == ""
	stend := b.bitar[:0:0]
	tekst := false
	for _, x := range b.bitar {
		tekst = tekst || strings.TrimSpace(x.T) != ""
		switch {
		case x.Picture == nil || !tom && !stort(x.Picture):
			stend = append(stend, x)
		case tekst:
			etter = append(etter, x.Picture)
		default:
			fyre = append(fyre, x.Picture)
		}
	}
	b.bitar = stend
	return fyre, etter
}

// kapittel gjer ei side til flat sats. Notone som skal standa i dette
// kapitlet, kjem sist.
func (s *setjar) kapittel(body *html.Node, notar []*note) Kapittel {
	if body != nil {
		s.behaldar(body, false)
	}
	s.slutt()
	for _, o := range notar {
		s.setNote(o)
	}
	s.ventande()

	vers, kropp := versklassar(s.blokker)
	kven := talarklassar(s.blokker, vers)
	var ut []*bok.Blokk
	var tekst strings.Builder
	var tittel string
	legg := func(b *blokk, slag string) *bok.Blokk {
		if b.ut == nil {
			b.ut = &bok.Blokk{}
		}
		b.ut.Slag, b.ut.Inn, b.ut.Boks = slag, b.inn, b.boks
		b.ut.Fyrst, b.ut.Bitar = b.opnar, bok.Reins(b.bitar)
		b.ut.Rader, b.ut.Picture = b.rader, b.bilete
		b.alle = append(b.alle, b.ut)
		ut = append(ut, b.ut)
		return b.ut
	}
	bilete := func(b *blokk, pp []*bok.Picture) {
		for _, p := range pp {
			f := &bok.Blokk{Slag: bok.Figure, Inn: b.inn,
				Boks: b.boks, Picture: p}
			b.alle = append(b.alle, f)
			ut = append(ut, f)
		}
	}
	førre, after := "", false // after: blokki fyre var kode
	for _, b := range s.blokker {
		t := rein(b.tekst.String())
		if b.slag == "hr" {
			legg(b, bok.Skil)
			continue
		}
		kode := b.isCode()
		if b.slag == "figure" {
			legg(b, bok.Figure)
			if t != "" {
				tekst.WriteString(t + "\n")
			}
			førre = ""
			continue
		}
		var etter []*bok.Picture
		if b.slag != "table" && b.slag != "note" && !vers[b.klasse] {
			var fyre []*bok.Picture
			fyre, etter = b.storeBilete()
			bilete(b, fyre)
		}
		if t == "" && len(b.rader) == 0 {
			bilete(b, etter)
			continue
		}
		if tittel == "" && (b.slag == "h2" || b.slag == "h3") {
			tittel = t
		}
		var no string // versklassen til denne lina
		switch {
		case b.slag == "table":
			t = strings.TrimSpace(legg(b, bok.Tabell).Tekst())
		case b.slag == "note":
			legg(b, bok.Note)
		case b.slag == "h2":
			legg(b, bok.Yverskrift).Nivaa = 2
		case b.slag == "h3":
			legg(b, bok.Yverskrift).Nivaa = 3
		case kode:
			bl := legg(b, bok.Code)
			bl.Bitar = codeRuns(b.bitar, b.pre)
			bl.Fyrst = b.pre || !after
		case kven[b.klasse]:
			legg(b, bok.Talar)
		case vers[b.klasse]:
			no = b.klasse
			// Ein sjeldnare versklasse etter ei anna line er fyrste
			// lina i ei ny strofe (Edda: verse1 fyre verse).
			legg(b, bok.Vers).Fyrst = no != kropp && førre != ""
		default:
			legg(b, bok.Avsnitt)
		}
		bilete(b, etter)
		førre, after = no, kode
		tekst.WriteString(t)
		tekst.WriteString("\n")
	}
	bitar, maal := parvis(s.blokker, vers)
	return Kapittel{
		Tittel:  tittel,
		Blokker: ut,
		Tekst:   strings.TrimSpace(tekst.String()),
		Bitar:   bitar,
		Maal:    maal,
	}
}

// versklassar gjev versklassane, og den som er flest av (kroppen).
func versklassar(bb []*blokk) (map[string]bool, string) {
	tal, stutte := map[string]int{}, map[string]int{}
	for _, b := range bb {
		if b.slag != "p" || b.klasse == "" || b.isCode() {
			continue
		}
		tal[b.klasse]++
		n := len([]rune(rein(b.tekst.String())))
		if n > 0 && n <= versLina {
			stutte[b.klasse]++
		}
	}
	ut := map[string]bool{}
	kropp, mest := "", 0
	for k, n := range tal {
		if n >= versTal && stutte[k]*100 >= n*versDel {
			ut[k] = true
			if n > mest || (n == mest && k < kropp) {
				kropp, mest = k, n
			}
		}
	}
	return ut, kropp
}

// talarklassar finn klassane som ber namnet paa den som talar i eit
// skodespel. Forma røper dei: stutte liner som aldri stend tvo i rad,
// og der minst tvo namn kjem att og att. Det som stend i parentes
// («(hviskende)»), høyrer ikkje til namnet.
func talarklassar(bb []*blokk, vers map[string]bool) map[string]bool {
	ut, namn := map[string]bool{}, map[string]map[string]int{}
	tal, førre := map[string]int{}, ""
	rad := map[string]bool{}
	for _, b := range bb {
		t := rein(b.tekst.String())
		if t == "" {
			continue
		}
		k := b.klasse
		if b.slag != "p" || !vers[k] {
			førre = ""
			continue
		}
		if k == førre {
			rad[k] = true
		}
		førre = k
		t, _, _ = strings.Cut(t, "(")
		if namn[k] == nil {
			namn[k] = map[string]int{}
		}
		namn[k][strings.TrimRight(t, " .,:")]++
		tal[k]++
	}
	for k, n := range tal {
		if m := len(namn[k]); !rad[k] && m > 1 && m*3 <= n {
			ut[k] = true
		}
	}
	return ut
}

func finn(n *html.Node, a atom.Atom) *html.Node {
	if n.Type == html.ElementNode && n.DataAtom == a {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := finn(c, a); f != nil {
			return f
		}
	}
	return nil
}

// har seier um klassen k ber eitt av orda.
func har(k string, ord ...string) bool {
	for _, o := range ord {
		if strings.Contains(k, o) {
			return true
		}
	}
	return false
}

// setjar gjeng gjenom treet og samlar blokkene.
type setjar struct {
	blokker []*blokk
	no      *blokk  // blokka me skriv i, eller nil
	merk    bok.Bit // merkingi teksten hev no
	boks    int     // 0: utanfor; 1: ho opnar no; 2: i henne
	pre     bool    // lineskift og innrykk gjeld (<pre>)

	ark   *arkiv
	namn  string // stigen til sida i arkivet
	notar *notar
	// inni: me set ei ruta, ein bilettekst eller ei note. Stend det ei
	// (onnor) note der, lyt ho venta til blokki er ferdig.
	inni bool
	vent []*note
}

func (s *setjar) ny(slag, klasse string, inn bool) *blokk {
	s.slutt()
	b := &blokk{slag: slag, klasse: klasse, inn: inn,
		boks: s.boks > 0, opnar: s.boks == 1}
	if b.boks {
		// Versgjetinga skal ikkje blanda ramma og bokteksten.
		s.boks = 2
		if klasse != "" {
			b.klasse = "boks " + klasse
		}
	}
	s.blokker = append(s.blokker, b)
	s.no = b
	return b
}

func (s *setjar) slutt() { s.no = nil }

// open gjev blokka laus tekst skal i; finst ingi, vert det eit avsnitt.
func (s *setjar) open(inn bool) *blokk {
	if s.no == nil {
		return s.ny("p", "", inn)
	}
	return s.no
}

// flatt set innhaldet i n i ei einaste blokk, til ei ruta, ein
// bilettekst eller ei note. Avsnitti vert skilde med lineskift.
func (s *setjar) flatt(n *html.Node) (ut []bok.Bit) {
	inni := &setjar{ark: s.ark, namn: s.namn, notar: s.notar,
		merk: s.merk, inni: true}
	inni.behaldar(n, false)
	s.vent = append(s.vent, inni.vent...)
	legg := func(b []bok.Bit) {
		if len(b) == 0 {
			return
		}
		if len(ut) > 0 {
			ut = append(ut, bok.Bit{T: "\n"})
		}
		ut = append(ut, b...)
	}
	for _, b := range inni.blokker {
		if b.bilete != nil {
			legg([]bok.Bit{{Picture: b.bilete}})
		}
		legg(bok.Reins(b.bitar))
		for _, rad := range b.rader {
			var l []bok.Bit
			for _, c := range rad {
				l = append(l, c.Bitar...)
				l = append(l, bok.Bit{T: " "})
			}
			legg(bok.Reins(l))
		}
	}
	return ut
}

// burt er det som ikkje høyrer til teksten.
func burt(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Nav, atom.Head, atom.Math:
		return true
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		return false // «1» i ei yverskrift er kapitlet, ikkje sida
	}
	// Merket der ei prenta sida byrjar. Sume set klassen paa heile
	// kapitlet i staden, for der byrjar òg ei ny sida.
	k := strings.ToLower(attr(n, "class") + " " + attr(n, "type"))
	return har(k, "pagebreak") && len(tekstAv(n)) <= 12
}

// serskilt set det som ikkje er vanleg tekst: notar, bilete, tabellar
// og rammor. Han segjer um han tok elementet.
func (s *setjar) serskilt(c *html.Node, inn bool) bool {
	if s.notar != nil {
		if o := s.notar.etter[c]; o != nil {
			if o.heim < 0 {
				s.vent = append(s.vent, o)
				s.ventande()
			}
			return true
		}
	}
	defer s.ventande()
	switch c.DataAtom {
	case atom.Img, atom.Image:
		s.bilete(c, s.open(inn))
	case atom.Svg:
		gjeng(c, func(e *html.Node) {
			if e.Data == "image" {
				s.bilete(e, s.open(inn))
			}
		})
	case atom.Table:
		s.tabell(c, inn)
	case atom.Figure:
		s.figur(c, inn)
	case atom.Aside:
		s.slutt()
		if s.boks == 0 {
			s.boks = 1
			s.behaldar(c, inn)
			s.boks = 0
		} else {
			s.behaldar(c, inn)
		}
		s.slutt()
	default:
		return false
	}
	return true
}

// ventande set notone som ventar paa at blokki skal verta ferdig.
func (s *setjar) ventande() {
	for !s.inni && len(s.vent) > 0 {
		o := s.vent[0]
		s.vent = s.vent[1:]
		s.setNote(o)
	}
}

func (s *setjar) bilete(n *html.Node, b *blokk) {
	if p := s.ark.bilete(n, s.namn); p != nil {
		b.bitar = append(b.bitar, bok.Bit{Picture: p})
	}
}

// avsnittslag: sume forlag set kapitteltittelen i eit vanleg avsnitt
// og let klassen segja at det er ein tittel (Edda: chaptitle, og
// chapauthor um undertittelen).
func avsnittslag(n *html.Node) string {
	k := strings.ToLower(attr(n, "class"))
	switch {
	case har(k, "chaptitle", "chapter-title", "kapitteltittel"):
		return "h2"
	case har(k, "chapauthor", "chapsubtitle"):
		return "h3"
	}
	return "p"
}

// behaldar set innhaldet i ein behaldar (body, div, section …).
func (s *setjar) behaldar(n *html.Node, inn bool) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			if strings.TrimSpace(c.Data) != "" {
				s.tekstbit(s.open(inn), c.Data)
			}
			continue
		case html.ElementNode:
		default:
			continue
		}
		if burt(c) {
			continue
		}
		fyrr := s.merk.Code
		s.merk.Code = fyrr || s.ark.mono(c)
		s.barn(c, inn)
		s.merk.Code = fyrr
	}
}

// barn set eitt element i ein behaldar.
func (s *setjar) barn(c *html.Node, inn bool) {
	if s.serskilt(c, inn) || s.innlina(c, inn) {
		return
	}
	switch c.DataAtom {
	case atom.P, atom.Li, atom.Dd, atom.Dt, atom.Pre:
		// Eit listepunkt med avsnitt i er ein behaldar.
		if harBlokk(c) {
			s.slutt()
			s.behaldar(c, inn)
			s.slutt()
			return
		}
		b := s.ny(avsnittslag(c), attr(c, "class"), inn)
		s.pre = c.DataAtom == atom.Pre
		b.pre, b.item = s.pre, c.DataAtom != atom.P
		s.inline(c, b)
		s.pre = false
		s.slutt()
	case atom.H1, atom.H2:
		s.inline(c, s.ny("h2", "", inn))
		s.slutt()
	case atom.H3, atom.H4, atom.H5, atom.H6:
		s.inline(c, s.ny("h3", "", inn))
		s.slutt()
	case atom.Hr:
		s.ny("hr", "", inn)
		s.slutt()
	case atom.Blockquote:
		s.slutt()
		s.behaldar(c, true)
		s.slutt()
	case atom.Br:
		if s.no != nil {
			s.brot(s.no)
		}
	case atom.Div, atom.Section, atom.Article, atom.Header,
		atom.Footer, atom.Main, atom.Ul, atom.Ol, atom.Dl,
		atom.Body, atom.Center, atom.Figcaption, atom.Address,
		atom.Details, atom.Summary, atom.Form, atom.Fieldset,
		atom.Legend, atom.Menu, atom.Dir:
		s.slutt()
		s.behaldar(c, inn)
		s.slutt()
	}
}

// innlina set eit element som stend i ei line, med merkingi si. Hev det
// blokker i seg (<a> kring eit avsnitt), er det ein behaldar.
func (s *setjar) innlina(c *html.Node, inn bool) bool {
	if erBlokk(c) || c.DataAtom == atom.Br {
		return false
	}
	if harBlokk(c) {
		s.slutt()
		s.behaldar(c, inn)
		s.slutt()
		return true
	}
	s.element(c, s.open(inn))
	return true
}

// Eit linebrot i kjelda er berre eit mellomrom; «\n» i modellen er <br>.
var tilRom = strings.NewReplacer("\r\n", " ", "\n", " ")

func (s *setjar) tekstbit(b *blokk, t string) {
	bit := s.merk
	if s.pre && !s.inni {
		bit.T = strings.ReplaceAll(t, "\r", "")
	} else if s.pre {
		// Reins slær saman vanlege mellomrom; innrykket i eit
		// program skal standa.
		bit.T = strings.ReplaceAll(strings.ReplaceAll(t, "\r", ""),
			"  ", "\u00a0\u00a0")
	} else {
		bit.T = tilRom.Replace(t)
	}
	b.bitar = append(b.bitar, bit)
	b.tekst.WriteString(t)
}

func (s *setjar) brot(b *blokk) {
	bit := s.merk
	bit.T = "\n"
	b.bitar = append(b.bitar, bit)
	b.tekst.WriteString(" ")
}

// rundt set det som stend i c, med merkingi sett sann.
func (s *setjar) rundt(c *html.Node, b *blokk, merk *bool) {
	fyrr := *merk
	*merk = true
	s.inline(c, b)
	*merk = fyrr
}

// laustMerke er eit notemerke me ikkje fann noti til. Eit laust tal
// midt i teksten segjer ingen ting, so det er ikkje med.
func laustMerke(c *html.Node) bool {
	if !erNotemerke.MatchString(tekstAv(c)) {
		return false
	}
	return c.DataAtom == atom.A && attr(c, "href") != "" && merkt(c) ||
		c.DataAtom == atom.Sup && finn(c, atom.A) != nil
}

// inline skriv innhaldet i n inn i b, med enkel utheving.
func (s *setjar) inline(n *html.Node, b *blokk) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			s.tekstbit(b, c.Data)
			continue
		case html.ElementNode:
			s.element(c, b)
		}
	}
}

// element skriv eitt element inn i b.
func (s *setjar) element(c *html.Node, b *blokk) {
	if burt(c) {
		return
	}
	if s.notar != nil {
		if o := s.notar.tilv[c]; o != nil {
			s.notemerke(b, o, tekstAv(c))
			return
		}
		if s.notar.attende[c] {
			return
		}
	}
	k := strings.ToLower(attr(c, "class"))
	a := c.DataAtom
	if !s.merk.Code && s.ark.mono(c) {
		s.merk.Code = true
		defer func() { s.merk.Code = false }()
	}
	if a == atom.Sup {
		if merke := s.baremerke(c); merke != nil {
			for _, o := range merke {
				s.notemerke(b, o, o.merke)
			}
			return
		}
	}
	switch {
	case a == atom.Br:
		s.brot(b)
	case a == atom.Img || a == atom.Image:
		s.bilete(c, b)
	case a == atom.Svg:
		gjeng(c, func(e *html.Node) {
			if e.Data == "image" {
				s.bilete(e, b)
			}
		})
	case laustMerke(c):
	case a == atom.Em || a == atom.I || har(k, "kursiv", "italic"):
		s.rundt(c, b, &s.merk.Kursiv)
	case a == atom.Strong || a == atom.B ||
		har(k, "bold", "fet", "codestrong"):
		s.rundt(c, b, &s.merk.Feit)
	case a == atom.Sup:
		s.rundt(c, b, &s.merk.Heva)
	case a == atom.Sub:
		s.rundt(c, b, &s.merk.Senka)
	case har(k, "smallcap", "kapit"):
		s.rundt(c, b, &s.merk.Kapiteel)
	default:
		s.inline(c, b)
	}
}
