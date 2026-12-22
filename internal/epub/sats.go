package epub

import (
	"html/template"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Kvart forlag kallar verslinene noko eige (vers, b1f, l, line …), so
// klassane seier lite. Det som held, er forma: ein klasse som kjem
// mange gonger, og som nesten berre ber stutte liner, er vers.
const (
	versLina  = 70 // teikn; lengre enn dette er prosa
	versTal   = 8  // so mange liner fyrr me trur det er eit dikt
	versDel   = 85 // prosent av linene som maa vera stutte
	notemerke = `^[\s\[\(]*[0-9*†a-z]{1,3}[\]\)]?\s*$`
)

var erNotemerke = regexp.MustCompile(notemerke)

// blokk er ei blokk i satsen fyrr ho vert skriven ut.
type blokk struct {
	slag   string // p, h2, h3, hr
	klasse string // klassen i kjelda, til versgjetinga
	inn    bool   // i eit sitat (blockquote)
	html   strings.Builder
	tekst  strings.Builder
	bitar  []Bit // same teksten, med utheving
	uthevd int   // djupna i <em>
}

// reineBitar slær saman kvitt rom og tek det burt i endane, som rein
// gjer for heile teksten.
func reineBitar(bb []Bit) []Bit {
	var ut []Bit
	for _, b := range bb {
		t := strings.Join(strings.Fields(b.Tekst), " ")
		if strings.TrimSpace(b.Tekst) != "" {
			if unicode.IsSpace(rune(b.Tekst[0])) {
				t = " " + t
			}
			if unicode.IsSpace(rune(b.Tekst[len(b.Tekst)-1])) {
				t += " "
			}
		} else if b.Tekst != "" {
			t = " "
		}
		if t == "" {
			continue
		}
		n := len(ut)
		if n > 0 && strings.HasSuffix(ut[n-1].Tekst, " ") &&
			strings.HasPrefix(t, " ") {
			t = t[1:]
		}
		if n > 0 && ut[n-1].Uthevd == b.Uthevd {
			ut[n-1].Tekst += t
		} else if t != "" {
			ut = append(ut, Bit{Tekst: t, Uthevd: b.Uthevd})
		}
	}
	if n := len(ut); n > 0 {
		ut[0].Tekst = strings.TrimLeft(ut[0].Tekst, " ")
		ut[n-1].Tekst = strings.TrimRight(ut[n-1].Tekst, " ")
	}
	reine := ut[:0]
	for _, b := range ut {
		if b.Tekst != "" {
			reine = append(reine, b)
		}
	}
	return reine
}

// kapittel gjer eit XHTML-dokument til flat sats.
func kapittel(raatt []byte) Kapittel {
	rot, err := html.Parse(strings.NewReader(string(raatt)))
	if err != nil {
		return Kapittel{}
	}
	s := &setjar{}
	if body := finn(rot, atom.Body); body != nil {
		s.behaldar(body, false)
	}
	s.slutt()

	vers, kropp := versklassar(s.blokker)
	var ut, tekst strings.Builder
	var tittel string
	var blokker []Blokk
	førre := ""
	for _, b := range s.blokker {
		t := rein(b.tekst.String())
		if b.slag == "hr" {
			ut.WriteString(`<hr class="skil">` + "\n")
			blokker = append(blokker, Blokk{Slag: "hr"})
			continue
		}
		if t == "" {
			continue
		}
		if tittel == "" && (b.slag == "h2" || b.slag == "h3") {
			tittel = t
		}
		klasse := "tekst"
		bl := Blokk{Slag: b.slag, Inn: b.inn,
			Bitar: reineBitar(b.bitar)}
		if b.slag == "p" && vers[b.klasse] {
			klasse += " vers"
			bl.Vers = true
			// Ein sjeldnare versklasse etter ei anna line er fyrste
			// lina i ei ny strofe (Edda: verse1 fyre verse).
			if b.klasse != kropp && førre != "" {
				klasse += " strofe"
				bl.Strofe = true
			}
		}
		blokker = append(blokker, bl)
		førre = ""
		if b.slag == "p" && vers[b.klasse] {
			førre = b.klasse
		}
		if b.inn {
			klasse += " inn"
		}
		ut.WriteString("<" + b.slag + ` class="` + klasse + `">`)
		ut.WriteString(strings.TrimSpace(b.html.String()))
		ut.WriteString("</" + b.slag + ">\n")
		tekst.WriteString(t)
		tekst.WriteString("\n")
	}
	return Kapittel{
		Tittel:  tittel,
		Sats:    template.HTML(ut.String()),
		Tekst:   strings.TrimSpace(tekst.String()),
		Blokker: blokker,
	}
}

// versklassar gjev versklassane, og den som er flest av (kroppen).
func versklassar(bb []*blokk) (map[string]bool, string) {
	tal, stutte := map[string]int{}, map[string]int{}
	for _, b := range bb {
		if b.slag != "p" || b.klasse == "" {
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
	no      *blokk // blokka me skriv i, eller nil
}

func (s *setjar) ny(slag, klasse string, inn bool) *blokk {
	s.slutt()
	b := &blokk{slag: slag, klasse: klasse, inn: inn}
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

// burt er det som ikkje høyrer til teksten.
func burt(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Script, atom.Style, atom.Img, atom.Svg, atom.Figure,
		atom.Table, atom.Nav, atom.Aside, atom.Head, atom.Math:
		return true
	}
	k := strings.ToLower(attr(n, "class") + " " + attr(n, "type"))
	return har(k, "footnote", "endnote", "pagebreak")
}

// behaldar set innhaldet i ein behaldar (body, div, section …).
func (s *setjar) behaldar(n *html.Node, inn bool) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			if strings.TrimSpace(c.Data) != "" {
				s.open(inn).tekstbit(c.Data)
			}
			continue
		case html.ElementNode:
		default:
			continue
		}
		if burt(c) {
			continue
		}
		switch c.DataAtom {
		case atom.P, atom.Li, atom.Dd, atom.Dt, atom.Pre:
			s.inline(c, s.ny("p", attr(c, "class"), inn))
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
				s.no.skil()
			}
		case atom.Div, atom.Section, atom.Article, atom.Header,
			atom.Footer, atom.Main, atom.Ul, atom.Ol, atom.Dl,
			atom.Body, atom.Center:
			s.slutt()
			s.behaldar(c, inn)
			s.slutt()
		default:
			s.inline(c, s.open(inn))
		}
	}
}

func (b *blokk) tekstbit(t string) {
	b.html.WriteString(template.HTMLEscapeString(t))
	b.tekst.WriteString(t)
	b.bitar = append(b.bitar, Bit{Tekst: t, Uthevd: b.uthevd > 0})
}

// skil er eit linebrot (<br>): eit mellomrom i teksten.
func (b *blokk) skil() {
	b.html.WriteString("<br>")
	b.tekst.WriteString(" ")
	b.bitar = append(b.bitar, Bit{Tekst: " ", Uthevd: b.uthevd > 0})
}

func (b *blokk) rundt(tag, open string, s *setjar, c *html.Node) {
	b.html.WriteString(open)
	if tag == "em" {
		b.uthevd++
		defer func() { b.uthevd-- }()
	}
	s.inline(c, b)
	b.html.WriteString("</" + tag + ">")
}

// notetilvising er eit lite merke som peikar paa ei note. Noti sjølv
// er burte (burt), so merket skal burt med.
func notetilvising(c *html.Node, k string) bool {
	if har(k, "fotnote", "noteref") {
		return true
	}
	if c.DataAtom != atom.A && c.DataAtom != atom.Sup {
		return false
	}
	if c.DataAtom == atom.Sup && finn(c, atom.A) == nil {
		return false
	}
	return erNotemerke.MatchString(tekstAv(c))
}

// inline skriv innhaldet i n inn i b, med enkel utheving.
func (s *setjar) inline(n *html.Node, b *blokk) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			b.tekstbit(c.Data)
			continue
		case html.ElementNode:
		default:
			continue
		}
		if burt(c) {
			continue
		}
		k := strings.ToLower(attr(c, "class"))
		a := c.DataAtom
		switch {
		case a == atom.Br:
			b.skil()
		case notetilvising(c, k):
		case a == atom.Em || a == atom.I || har(k, "kursiv", "italic"):
			b.rundt("em", "<em>", s, c)
		case a == atom.Strong || a == atom.B || har(k, "bold", "fet"):
			b.rundt("strong", "<strong>", s, c)
		case a == atom.Sup || a == atom.Sub:
			b.rundt(a.String(), "<"+a.String()+">", s, c)
		case har(k, "smallcap", "kapit"):
			b.rundt("span", `<span class="kap">`, s, c)
		default:
			s.inline(c, b)
		}
	}
}
