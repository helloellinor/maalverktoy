package article

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/unicode/norm"
)

// setter walks clean HTML and sets it as blocks. Text gathers in runs
// until something ends the line; then it joins the block of its group,
// or starts a new block.
type setter struct {
	base   *url.URL
	blocks []Block
	runs   []Run
	groups int
	breaks int // <br> in a row with no text between
}

// style is what the elements around a piece of text say about it.
type style struct {
	kind       string
	level      int
	ordered    bool
	group      int
	em, strong bool
	href       string
}

// toBlocks sets the article under n as blocks, without ids.
func toBlocks(n *html.Node, base *url.URL) []Block {
	s := &setter{base: base}
	st := s.newGroup(style{}, Para)
	s.walk(n, &st)
	s.endLine(&st)
	return s.blocks
}

func (s *setter) newGroup(st style, kind string) style {
	s.groups++
	st.kind, st.group, st.level, st.ordered = kind, s.groups, 0, false
	return st
}

// endLine puts the text so far into its block.
func (s *setter) endLine(st *style) {
	runs := cleanRuns(s.runs)
	s.runs = nil
	if len(runs) == 0 {
		return
	}
	s.breaks = 0
	line := Line{Runs: runs}
	if st.kind == Para && isBreak(line.Text()) {
		s.blocks = append(s.blocks, Block{Kind: Break})
		return
	}
	n := len(s.blocks)
	if n > 0 && s.blocks[n-1].group == st.group {
		s.blocks[n-1].Paras = append(s.blocks[n-1].Paras, line)
		return
	}
	s.blocks = append(s.blocks, Block{Kind: st.kind, Level: st.level,
		Ordered: st.ordered, group: st.group, Paras: []Line{line}})
}

var breakRE = regexp.MustCompile(`^[\s*•·⁂#~_—–-]+$`)

// isBreak: "* * *" or "—" alone on a line is a scene break.
func isBreak(t string) bool { return breakRE.MatchString(t) }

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

func (s *setter) text(t string, st *style) {
	if t == "" {
		return
	}
	if strings.TrimSpace(t) != "" {
		s.breaks = 0
	}
	s.runs = append(s.runs,
		Run{T: t, Em: st.em, Strong: st.strong, Href: st.href})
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
		in.em = true
		s.inline(c, st, in)
	case atom.Strong, atom.B:
		in.strong = true
		s.inline(c, st, in)
	case atom.A:
		in.href = webLink(s.base, attr(c, "href"))
		s.inline(c, st, in)
	case atom.Br:
		s.lineBreak(st)
	case atom.Hr:
		s.endLine(st)
		s.blocks = append(s.blocks, Block{Kind: Break})
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		in = s.newGroup(in, Heading)
		in.level = 2
		if c.DataAtom == atom.H1 || c.DataAtom == atom.H2 {
			in.level = 1
		}
		s.within(c, st, in)
	case atom.P, atom.Pre:
		if st.kind == Para {
			in = s.newGroup(in, Para)
		}
		s.within(c, st, in)
	case atom.Blockquote:
		s.within(c, st, s.newGroup(in, Quote))
	case atom.Ul, atom.Ol, atom.Dl:
		if st.kind != List { // a list in a list joins it
			in = s.newGroup(in, List)
			in.ordered = c.DataAtom == atom.Ol
		}
		s.within(c, st, in)
	case atom.Table:
		s.table(c, st)
	case atom.Figure:
		s.figure(c, st)
	case atom.Img:
		s.picture(c, nil, st)
	case atom.Div, atom.Section, atom.Article, atom.Main, atom.Header,
		atom.Footer, atom.Aside, atom.Li, atom.Dt, atom.Dd,
		atom.Address, atom.Center, atom.Details, atom.Summary,
		atom.Figcaption, atom.Tr, atom.Td, atom.Th, atom.Tbody:
		if st.kind == Para {
			in = s.newGroup(in, Para)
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
// or a list item stays one line.
func (s *setter) lineBreak(st *style) {
	if st.kind == Heading || st.kind == List {
		s.text(" ", st)
		return
	}
	s.endLine(st)
	s.breaks++
	if s.breaks == 2 && st.kind == Para {
		*st = keepLook(s.newGroup(*st, Para), *st)
	}
}

func keepLook(to, from style) style {
	to.em, to.strong, to.href = from.em, from.strong, from.href
	return to
}

// table: one column is layout and is walked like any box. A real table
// becomes a list, one row an item, so no number is lost.
func (s *setter) table(c *html.Node, st *style) {
	rows := findAll(c, atom.Tr)
	wide := false
	for _, r := range rows {
		wide = wide || len(cells(r)) > 1
	}
	if !wide {
		s.within(c, st, *st)
		return
	}
	s.endLine(st)
	in := s.newGroup(*st, List)
	for _, r := range rows {
		for i, cell := range cells(r) {
			if i > 0 {
				s.text(" · ", &in)
			}
			for _, run := range lineOf(cell, s.base).Runs {
				s.runs = append(s.runs, run)
			}
		}
		s.endLine(&in)
	}
}

func cells(row *html.Node) []*html.Node {
	var out []*html.Node
	for c := row.FirstChild; c != nil; c = c.NextSibling {
		if c.DataAtom == atom.Td || c.DataAtom == atom.Th {
			out = append(out, c)
		}
	}
	return out
}

// lineOf sets everything under n as one line.
func lineOf(n *html.Node, base *url.URL) Line {
	var runs []Run
	for _, b := range toBlocks(n, base) {
		for _, l := range b.Paras {
			if len(runs) > 0 {
				runs = append(runs, Run{T: " "})
			}
			runs = append(runs, l.Runs...)
		}
	}
	return Line{Runs: cleanRuns(runs)}
}

// figure: the pictures in it, the last one with the caption. Without a
// picture it is a box like any other (a pull quote, a table).
func (s *setter) figure(c *html.Node, st *style) {
	imgs := findAll(c, atom.Img)
	if len(imgs) == 0 {
		s.within(c, st, *st)
		return
	}
	var caption []Line
	if f := findAll(c, atom.Figcaption); len(f) > 0 {
		if l := lineOf(f[0], s.base); len(l.Runs) > 0 {
			caption = []Line{l}
		}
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

func (s *setter) picture(img *html.Node, caption []Line, st *style) {
	src := bestSource(img, s.base)
	if src == "" && caption == nil {
		return
	}
	s.endLine(st)
	w, _ := strconv.Atoi(attr(img, "width"))
	h, _ := strconv.Atoi(attr(img, "height"))
	least := minPicture
	if caption == nil {
		least = smallPicture // a face by the byline, a logo
	}
	if w > 0 && w < least || h > 0 && h < minPicture ||
		caption == nil && logoRE.MatchString(src) {
		return // an icon or a counting pixel
	}
	s.blocks = append(s.blocks, Block{Kind: Figure, remote: src,
		Alt: oneLine(attr(img, "alt")), Paras: caption})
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

// invisible are characters that are layout, and never text (SPEC §1).
var invisible = strings.NewReplacer("\u00ad", "", "\u200b", "",
	"\ufeff", "", "\u2060", "")

// cleanRuns folds white space across the runs, joins runs that look the
// same, and trims the ends.
func cleanRuns(runs []Run) []Run {
	var out []Run
	space := true // at the start, or after a space
	for _, r := range runs {
		var b strings.Builder
		for _, c := range norm.NFC.String(invisible.Replace(r.T)) {
			if strings.ContainsRune(" \t\n\r\f\u00a0", c) {
				if !space {
					b.WriteByte(' ')
				}
				space = true
				continue
			}
			b.WriteRune(c)
			space = false
		}
		r.T = b.String()
		if r.T == "" {
			continue
		}
		if n := len(out); n > 0 && sameLook(out[n-1], r) {
			out[n-1].T += r.T
		} else {
			out = append(out, r)
		}
	}
	for n := len(out); n > 0; n = len(out) {
		out[n-1].T = strings.TrimRight(out[n-1].T, " ")
		if out[n-1].T != "" {
			break
		}
		out = out[:n-1]
	}
	return out
}

func sameLook(a, b Run) bool {
	return a.Em == b.Em && a.Strong == b.Strong && a.Href == b.Href
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(invisible.Replace(s)), " ")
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
