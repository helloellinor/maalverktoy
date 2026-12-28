package epub

// Notone. Merket i teksten er ei lenkja til noti, og noti hev gjerne ei
// lenkja attende. Kvart forlag kallar deim noko eige, so me ser paa
// korleis dei stend: merket er stutt, og stend heva, i klammer, tett
// innaat eit ord, eller med eit namn som segjer at det er ei note.
//
// Merket er ein bit utan tekst, so korkje uppslag, kort eller det ein
// kopierar, fær eit laust tal med seg.

import (
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"aasen/internal/bok"
)

// dokument er éi side i lesestigen.
type dokument struct {
	namn    string // stigen i arkivet
	body    *html.Node
	utanfor bool // linear="no": sida stend ikkje i lesestigen
	merkt   bool // fili byrjar med U+FEFF (lesXhtml)
	tittel  string
}

// note er éi note i boki.
type note struct {
	el    *html.Node
	merke string
	tilv  []*html.Node // lenkjone hit
	heim  int          // dokumentet ho skal standa sist i, eller -1
	bl    *bok.Blokk
}

type notar struct {
	tilv    map[*html.Node]*note // lenkja i teksten -> noti
	etter   map[*html.Node]*note // elementet noti stend i -> noti
	attende map[*html.Node]bool  // lenkja attende, som ikkje er tekst
	rekkja  []*note
}

var (
	// Eit merke: «12», «[3]», «*», «11a», «1*».
	erNotemerke = regexp.MustCompile(
		`^[\s\[(]*([a-z]?[0-9]{1,4}[a-z*]?|[a-z]|[*†‡§¶]{1,4})` +
			`[\s\])]*[.:]?$`)
	notenamn = regexp.MustCompile(
		`(?i)foot-?note|end-?note|note-?ref|rear-?note|fotnot|fodnot`)
	// Det som stend att fremst i noti naar merket er burte.
	leivning = regexp.MustCompile(
		`^\s*([\[(]\s*[\])])?[\s.:)\]*]*`)
	klammer = regexp.MustCompile(`^[\s\[\]().,*]*$`)
)

// stader er kvar kvart element stend, i den rekkja boki vert lesi.
type stader struct {
	nr  map[*html.Node]int
	dok map[*html.Node]int
	id  map[string]*html.Node // «fil#id»
}

func gjeng(n *html.Node, f func(*html.Node)) {
	if n == nil {
		return
	}
	f(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		gjeng(c, f)
	}
}

// lenkjemaal er «fil#id» ei lenkja peikar paa, eller tomt.
func lenkjemaal(a *html.Node, side string) string {
	href := attr(a, "href")
	sti, id, ok := strings.Cut(href, "#")
	if !ok || id == "" || strings.Contains(sti, ":") {
		return ""
	}
	if s, err := url.PathUnescape(sti); err == nil {
		sti = s
	}
	if s, err := url.PathUnescape(id); err == nil {
		id = s
	}
	if sti == "" {
		return side + "#" + id
	}
	return path.Join(path.Dir(side), sti) + "#" + id
}

func finnNotar(dok []*dokument) *notar {
	n := &notar{tilv: map[*html.Node]*note{},
		etter:   map[*html.Node]*note{},
		attende: map[*html.Node]bool{}}
	st := stader{map[*html.Node]int{}, map[*html.Node]int{},
		map[string]*html.Node{}}
	til := map[*html.Node]string{} // lenkja -> «fil#id»
	var lenkjor []*html.Node
	for i, d := range dok {
		gjeng(d.body, func(e *html.Node) {
			if e.Type != html.ElementNode {
				return
			}
			st.nr[e], st.dok[e] = len(st.nr), i
			for _, a := range []string{"id", "name"} {
				id := attr(e, a)
				k := d.namn + "#" + id
				if id != "" && st.id[k] == nil {
					st.id[k] = e
				}
			}
			if e.DataAtom != atom.A {
				return
			}
			k := lenkjemaal(e, d.namn)
			if k != "" && erNotemerke.MatchString(tekstAv(e)) {
				til[e] = k
				lenkjor = append(lenkjor, e)
			}
		})
	}

	// Ei note kann ikkje standa i ei onnor, og det som ber merket til
	// ei note, er ikkje sjølv noti.
	maalet := map[*html.Node]bool{}
	for _, l := range lenkjor {
		if t := st.id[til[l]]; t != nil {
			maalet[t] = true
		}
	}
	for _, l := range lenkjor {
		t := st.id[til[l]]
		if t == nil {
			continue
		}
		el := noteelement(t, maalet)
		if el == nil || inni(l, el) {
			continue
		}
		var att *html.Node // lenkja attende
		gjeng(el, func(e *html.Node) {
			if k := til[e]; k != "" && nær(st.id[k], l) {
				att = e
			}
		})
		if !merkt(l) && (att == nil || !inniTekst(l)) {
			continue
		}
		// Peikar tvo lenkjor paa kvarandre, er merket den som stend
		// etter eit ord; noti byrjar med si. Elles kjem noti sist.
		fram := st.nr[t] > st.nr[l]
		if att != nil && inniTekst(l) != inniTekst(att) {
			fram = inniTekst(l)
		}
		if !fram {
			continue
		}
		o := n.etter[el]
		if o == nil {
			o = &note{el: el, heim: -1,
				merke: strings.Trim(tekstAv(l), " [](.):"),
				bl:    &bok.Blokk{Slag: bok.Note}}
			if st.dok[el] == st.dok[l] || dok[st.dok[el]].utanfor {
				o.heim = st.dok[l]
			}
			n.etter[el] = o
			n.rekkja = append(n.rekkja, o)
		}
		o.tilv = append(o.tilv, l)
		n.tilv[l] = o
	}
	for _, o := range n.rekkja {
		o.bl.Nr = o.merke
		gjeng(o.el, func(e *html.Node) {
			t := st.id[lenkjemaal(e, dok[st.dok[o.el]].namn)]
			if e.DataAtom != atom.A || t == nil ||
				utf8.RuneCountInString(tekstAv(e)) > 6 {
				return
			}
			for _, l := range o.tilv {
				if nær(t, l) {
					n.attende[e] = true
				}
			}
		})
	}
	return n
}

// inni segjer um n stend i eller er rot.
func inni(n, rot *html.Node) bool {
	for ; n != nil; n = n.Parent {
		if n == rot {
			return true
		}
	}
	return false
}

// nær segjer um maalet t er lenkja sjølv, eller noko lite kring henne.
func nær(t, l *html.Node) bool {
	if t == nil {
		return false
	}
	return t == l || inni(t, l) ||
		inni(l, t) && utf8.RuneCountInString(tekstAv(t)) <= 8 ||
		t.NextSibling == l && tekstAv(t) == ""
}

// notenamna segjer um eit namn paa elementet segjer at det er ei note.
func notenamna(n *html.Node) bool {
	return notenamn.MatchString(attr(n, "class") + " " +
		attr(n, "type") + " " + attr(n, "role") + " " + attr(n, "id"))
}

// merkt segjer um lenkja syner at ho er eit notemerke.
func merkt(l *html.Node) bool {
	if _, id, _ := strings.Cut(attr(l, "href"), "#"); notenamn.
		MatchString(id) {
		return true
	}
	if finn(l, atom.Sup) != nil ||
		strings.HasPrefix(strings.TrimSpace(tekstAv(l)), "[") {
		return true
	}
	for p, i := l, 0; p != nil && i < 4; p, i = p.Parent, i+1 {
		if i > 0 && erBlokk(p) {
			return false
		}
		if p.DataAtom == atom.Sup || notenamna(p) {
			return true
		}
	}
	return false
}

// inniTekst segjer um det stend ord fyre lenkja i same blokki.
func inniTekst(l *html.Node) bool {
	for n := l; n != nil && !erBlokk(n); n = n.Parent {
		for p := n.PrevSibling; p != nil; p = p.PrevSibling {
			t := p.Data
			if p.Type == html.ElementNode {
				t = tekstAv(p)
			} else if p.Type != html.TextNode {
				continue
			}
			if strings.IndexFunc(t, func(r rune) bool {
				return unicode.IsLetter(r) || unicode.IsDigit(r)
			}) >= 0 {
				return true
			}
		}
	}
	return false
}

// erBlokk segjer um elementet stend for seg sjølv og ikkje i ei line.
func erBlokk(n *html.Node) bool {
	switch n.DataAtom {
	case atom.P, atom.Li, atom.Dd, atom.Dt, atom.Pre, atom.H1, atom.H2,
		atom.H3, atom.H4, atom.H5, atom.H6, atom.Hr, atom.Blockquote,
		atom.Div, atom.Section, atom.Article, atom.Header,
		atom.Footer, atom.Main, atom.Ul, atom.Ol, atom.Dl, atom.Body,
		atom.Center, atom.Aside, atom.Figure, atom.Figcaption,
		atom.Table, atom.Td, atom.Th, atom.Tr, atom.Caption,
		atom.Address, atom.Details, atom.Summary, atom.Form,
		atom.Fieldset, atom.Legend, atom.Menu, atom.Dir:
		return true
	}
	return false
}

func harBlokk(n *html.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && (erBlokk(c) || harBlokk(c)) {
			return true
		}
	}
	return false
}

// noteelement er heile noti kring maalet for lenkja: blokki det stend i,
// og ramma kring henne naar ho berre held denne eine noti.
func noteelement(t *html.Node, maalet map[*html.Node]bool) *html.Node {
	el := t
	for el != nil && !erBlokk(el) {
		el = el.Parent
	}
	if el == nil {
		return nil
	}
	switch el.DataAtom {
	case atom.Body, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5,
		atom.H6, atom.Section, atom.Article, atom.Main, atom.Table,
		atom.Figure, atom.Td, atom.Th, atom.Tr:
		return nil
	}
	for p := el.Parent; p != nil; p = p.Parent {
		k := strings.ToLower(attr(p, "class"))
		ramma := p.DataAtom == atom.Li || p.DataAtom == atom.Aside ||
			p.DataAtom == atom.Dd || p.DataAtom == atom.Div &&
			notenamna(p) && !har(k, "notes", "noter", "notar")
		if !ramma {
			break
		}
		tal := 0
		gjeng(p, func(e *html.Node) {
			if maalet[e] {
				tal++
			}
		})
		if tal != 1 {
			break
		}
		el = p
	}
	const storstNote = 12000 // teikn
	if tekst := tekstAv(el); len(tekst) > storstNote ||
		strings.IndexFunc(tekst, unicode.IsLetter) < 0 {
		return nil
	}
	return el
}

// setNote set noti til éi blokk; avsnitti vert skilde med lineskift.
func (s *setjar) setNote(o *note) *blokk {
	b := s.ny("note", "", false)
	bitar := s.flatt(o.el)
	lenkja := false // merket var ei lenkja attende, og er burte
	gjeng(o.el, func(e *html.Node) {
		lenkja = lenkja || s.notar.attende[e]
	})
	for i := range bitar {
		if bitar[i].Note != nil || bitar[i].Picture != nil {
			break
		}
		t := strings.TrimLeftFunc(bitar[i].T, unicode.IsSpace)
		if u, ok := strings.CutPrefix(t, o.merke); ok && !lenkja {
			// Berre merket sjølv: «1 Sjaa», og ikkje «1864».
			r, _ := utf8.DecodeRuneInString(u)
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				t = u
			}
		}
		t = leivning.ReplaceAllString(t, "")
		bitar[i].T = t
		if t != "" {
			break
		}
	}
	b.legg(bitar)
	b.ut = o.bl
	s.slutt()
	return b
}

// baremerke segjer um det heva berre held notemerke og klammer, som
// «[1]» og «1)». Daa stend merki aaleine.
func (s *setjar) baremerke(sup *html.Node) (merke []*note) {
	if s.notar == nil {
		return nil
	}
	rest := ""
	var gaa func(*html.Node)
	gaa = func(n *html.Node) {
		if o := s.notar.tilv[n]; o != nil {
			merke = append(merke, o)
			return
		}
		if n.Type == html.TextNode {
			rest += n.Data
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			gaa(c)
		}
	}
	gaa(sup)
	if !klammer.MatchString(rest) {
		return nil
	}
	return merke
}

func (s *setjar) notemerke(b *blokk, o *note, merke string) {
	b.bitar = append(b.bitar, bok.Bit{Note: &bok.NoteRef{
		Mark: strings.Trim(merke, " [](.):"), Til: o.bl}})
}
