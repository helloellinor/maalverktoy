package article

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/unicode/norm"

	"aasen/internal/bok"
)

// setter walks clean HTML and sets it as blocks. Text gathers in runs
// until something ends the line; then it joins the block of its group,
// or starts a new block.
type setter struct {
	base   *url.URL
	blocks []*bok.Blokk
	runs   []bok.Bit
	groups int
	last   int    // the group of the last block, 0: none may join it
	mark   string // the mark of a list item, until its text comes
	breaks int    // <br> in a row with no text between
}

// style is what the elements around a piece of text say about it.
type style struct {
	level int // of a heading, 0 elsewhere
	quote bool
	list  *int // the next number in an ordered list, nil: none
	group int
	look  bok.Bit // em, bold, link; no text
}

// toBlocks sets the article under n as blocks, without ids.
func toBlocks(n *html.Node, base *url.URL) []*bok.Blokk {
	s := &setter{base: base}
	st := s.newGroup(style{})
	s.walk(n, &st)
	s.endLine(&st)
	return s.blocks
}

func (s *setter) newGroup(st style) style {
	s.groups++
	st.group, st.level = s.groups, 0
	return st
}

// add puts in a block that no text can join.
func (s *setter) add(b *bok.Blokk) {
	s.blocks = append(s.blocks, b)
	s.last = 0
}

// endLine puts the text so far into its block.
func (s *setter) endLine(st *style) {
	runs := bok.Reins(s.runs)
	s.runs = nil
	if len(runs) == 0 {
		return
	}
	s.breaks = 0
	b := &bok.Blokk{Slag: bok.Avsnitt, Nr: s.mark, Inn: st.quote,
		Bitar: runs}
	if st.level > 0 {
		b.Slag, b.Nivaa = bok.Yverskrift, st.level
	} else if s.mark == "" && breakRE.MatchString(b.Tekst()) {
		s.add(&bok.Blokk{Slag: bok.Skil})
		return
	}
	if s.last == st.group && s.mark == "" {
		old := s.blocks[len(s.blocks)-1]
		all := append(old.Bitar, bok.Bit{T: "\n"})
		old.Bitar = bok.Reins(append(all, runs...))
		return
	}
	s.mark = ""
	s.blocks = append(s.blocks, b)
	s.last = st.group
}

// "* * *" or "—" alone on a line is a scene break.
var breakRE = regexp.MustCompile(`^[\s*•·⁂#~_—–-]+$`)

func (s *setter) walk(n *html.Node, st *style) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			s.text(c.Data, st)
		case html.ElementNode:
			s.element(c, st)
		}
	}
}

// layout takes out the characters that are layout and never text, and
// the white space bok.Reins would take for a line break or a letter.
var layout = strings.NewReplacer("\u00ad", "", "\u200b", "",
	"\ufeff", "", "\u2060", "", "\n", " ", "\u00a0", " ")

func (s *setter) text(t string, st *style) {
	if strings.TrimSpace(t) != "" {
		s.breaks = 0
	}
	run := st.look
	run.T = norm.NFC.String(layout.Replace(t))
	s.runs = append(s.runs, run)
}

// within sets c on its own lines, in the style in.
func (s *setter) within(c *html.Node, st *style, in style) {
	s.endLine(st)
	s.walk(c, &in)
	s.endLine(&in)
}

func (s *setter) element(c *html.Node, st *style) {
	in := *st
	switch c.DataAtom {
	case atom.Script, atom.Style, atom.Noscript, atom.Template,
		atom.Button, atom.Form, atom.Input, atom.Select, atom.Nav,
		atom.Iframe, atom.Svg, atom.Video, atom.Audio, atom.Object,
		atom.Embed, atom.Head, atom.Source:
	case atom.Em, atom.I, atom.Cite:
		in.look.Kursiv = true
		s.inline(c, st, in)
	case atom.Strong, atom.B:
		in.look.Feit = true
		s.inline(c, st, in)
	case atom.Sup:
		in.look.Heva = true
		s.inline(c, st, in)
	case atom.Sub:
		in.look.Senka = true
		s.inline(c, st, in)
	case atom.A:
		in.look.Href = webLink(s.base, attr(c, "href"))
		s.inline(c, st, in)
	case atom.Br:
		s.lineBreak(st)
	case atom.Hr:
		s.endLine(st)
		s.add(&bok.Blokk{Slag: bok.Skil})
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		in = s.newGroup(in)
		in.level = 2
		if c.DataAtom == atom.H1 || c.DataAtom == atom.H2 {
			in.level = 1
		}
		s.within(c, st, in)
	case atom.Blockquote:
		in = s.newGroup(in)
		in.quote = true
		s.within(c, st, in)
	case atom.Ul, atom.Ol:
		in = s.newGroup(in)
		in.list = nil
		if c.DataAtom == atom.Ol {
			n, err := strconv.Atoi(attr(c, "start"))
			if err != nil {
				n = 1
			}
			in.list = &n
		}
		s.within(c, st, in)
	case atom.Li:
		s.item(c, st)
	case atom.Table:
		s.table(c, st)
	case atom.Figure:
		s.figure(c, st)
	case atom.Img:
		s.picture(c, nil, st)
	case atom.P, atom.Pre, atom.Div, atom.Section, atom.Article,
		atom.Main, atom.Header, atom.Footer, atom.Aside, atom.Dl,
		atom.Dt, atom.Dd, atom.Address, atom.Center, atom.Details,
		atom.Summary, atom.Figcaption, atom.Caption, atom.Tr,
		atom.Td, atom.Th, atom.Tbody:
		if st.level == 0 {
			in = s.newGroup(in)
		}
		s.within(c, st, in)
	default:
		s.inline(c, st, in)
	}
}

// inline walks an element inside a line. A <br> in it may start a new
// block, and the text after the element belongs to that one too.
func (s *setter) inline(c *html.Node, st *style, in style) {
	s.walk(c, &in)
	st.group = in.group
}

// lineBreak: one <br> is a new line, two are a new paragraph. A heading
// stays one line.
func (s *setter) lineBreak(st *style) {
	if st.level > 0 {
		s.text(" ", st)
		return
	}
	s.endLine(st)
	s.breaks++
	if s.breaks == 2 {
		*st = s.newGroup(*st)
	}
}

// item: a list item is a paragraph with its mark as the number, so any
// reader of the model can show it.
func (s *setter) item(c *html.Node, st *style) {
	s.endLine(st)
	in := s.newGroup(*st)
	s.mark = "•"
	if in.list != nil {
		s.mark = strconv.Itoa(*in.list) + "."
		*in.list++
	}
	s.within(c, st, in)
	s.mark = "" // left when the item was empty
}

// table: one column is layout and is walked like any box.
func (s *setter) table(c *html.Node, st *style) {
	wide := false
	var rows [][]bok.Celle
	for _, r := range findAll(c, atom.Tr) {
		row := s.row(r)
		wide = wide || len(row) > 1
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	if !wide {
		s.within(c, st, *st)
		return
	}
	s.endLine(st)
	for _, n := range findAll(c, atom.Caption) {
		s.within(n, st, s.newGroup(*st))
	}
	s.add(&bok.Blokk{Slag: bok.Tabell, Rader: rows})
}

func (s *setter) row(tr *html.Node) []bok.Celle {
	var out []bok.Celle
	for c := tr.FirstChild; c != nil; c = c.NextSibling {
		if c.DataAtom != atom.Td && c.DataAtom != atom.Th {
			continue
		}
		cell := bok.Celle{Bitar: lineOf(c, s.base)}
		if n, _ := strconv.Atoi(attr(c, "colspan")); n > 1 {
			cell.Spenn = min(n, 99)
		}
		out = append(out, cell)
	}
	return out
}

// lineOf sets everything under n as one line.
func lineOf(n *html.Node, base *url.URL) []bok.Bit {
	var runs []bok.Bit
	for _, b := range toBlocks(n, base) {
		if len(runs) > 0 {
			runs = append(runs, bok.Bit{T: " "})
		}
		for _, r := range b.Bitar {
			r.T = strings.ReplaceAll(r.T, "\n", " ")
			runs = append(runs, r)
		}
	}
	return bok.Reins(runs)
}

// figure: the pictures in it, the last one with the caption. Without a
// picture it is a box like any other (a pull quote, a table).
func (s *setter) figure(c *html.Node, st *style) {
	imgs := findAll(c, atom.Img)
	if len(imgs) == 0 {
		s.within(c, st, *st)
		return
	}
	var caption []bok.Bit
	if f := findAll(c, atom.Figcaption); len(f) > 0 {
		caption = lineOf(f[0], s.base)
	}
	s.endLine(st)
	for i, img := range imgs {
		if i == len(imgs)-1 {
			s.picture(img, caption, st)
		} else {
			s.picture(img, nil, st)
		}
	}
}

var logoRE = regexp.MustCompile(`(?i)[-_/]logo[-_.]|\.svg$`)

// picture sets a figure. Its src is the address on the web until the
// picture has been fetched (save.go).
func (s *setter) picture(img *html.Node, caption []bok.Bit, st *style) {
	src := bestSource(img, s.base)
	bare := len(caption) == 0
	if src == "" && bare {
		return
	}
	s.endLine(st)
	w, _ := strconv.Atoi(attr(img, "width"))
	h, _ := strconv.Atoi(attr(img, "height"))
	least := minPicture
	if bare {
		least = smallPicture // a face by the byline, a logo
	}
	if w > 0 && w < least || h > 0 && h < minPicture ||
		bare && logoRE.MatchString(src) {
		return // an icon or a counting pixel
	}
	b := &bok.Blokk{Slag: bok.Figure, Bitar: caption}
	if src != "" {
		b.Picture = &bok.Picture{Src: src,
			Alt: oneLine(attr(img, "alt"))}
	}
	s.add(b)
}

const (
	minPicture   = 32   // smaller is not a picture
	smallPicture = 200  // smaller needs a caption to be one
	goodPicture  = 1600 // wide enough for the page on a sharp screen
)

// bestSource picks the smallest source that is wide enough, else the
// widest there is.
func bestSource(img *html.Node, base *url.URL) string {
	best, width := "", 0
	try := func(srcset string) {
		for _, c := range splitSrcset(srcset) {
			better := c.width > width && width < goodPicture ||
				c.width >= goodPicture && c.width < width
			if better {
				best, width = c.url, c.width
			}
		}
	}
	try(attr(img, "srcset"))
	if p := img.Parent; p != nil && p.DataAtom == atom.Picture {
		for _, src := range findAll(p, atom.Source) {
			t := attr(src, "type")
			if t == "" || t == "image/jpeg" || t == "image/png" ||
				t == "image/webp" {
				try(attr(src, "srcset"))
			}
		}
	}
	if best == "" {
		best = attr(img, "src")
	}
	return webLink(base, best)
}

type candidate struct {
	url   string
	width int
}

// The addresses themselves may hold commas (NRK's do), so a comma only
// ends a candidate after its width.
var srcsetRE = regexp.MustCompile(`\s*(\S+)\s+([0-9.]+)([wx])\s*(?:,|$)`)

func splitSrcset(s string) []candidate {
	var out []candidate
	for _, m := range srcsetRE.FindAllStringSubmatch(s, -1) {
		n, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			continue
		}
		if m[3] == "x" { // 1x, 2x: times an ordinary column
			n *= 700
		}
		out = append(out, candidate{m[1], int(n)})
	}
	return out
}

// webLink makes href absolute; only the web is let through.
func webLink(base *url.URL, href string) string {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") {
		return ""
	}
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return u.String()
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(layout.Replace(s)), " ")
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func findAll(n *html.Node, a atom.Atom) []*html.Node {
	var out []*html.Node
	for c := range n.Descendants() {
		if c.Type == html.ElementNode && c.DataAtom == a {
			out = append(out, c)
		}
	}
	return out
}
