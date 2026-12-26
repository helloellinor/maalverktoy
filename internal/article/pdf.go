package article

import (
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PDF is a web page that was printed to PDF, read back as a page Save
// can take. A site that lets in browsers only can be saved that way.
type PDF struct {
	URL  string // in the header or footer the browser prints; or ""
	body string
}

// pdfPiece is text in one font as pdftohtml -xml gives it: a line, or a
// part of one.
type pdfPiece struct {
	Top    int    `xml:"top,attr"`
	Left   int    `xml:"left,attr"`
	Width  int    `xml:"width,attr"`
	Height int    `xml:"height,attr"`
	HTML   string `xml:",innerxml"` // <i>, <b> and <a> only
}

type pdfLine struct {
	page, top, left, right, height int
	edge                           bool // at the top or the foot
	html, text                     string
}

var (
	pdfTag     = regexp.MustCompile(`<[^>]*>`)
	pdfDigits  = regexp.MustCompile(`[0-9]+`)
	pdfAddress = regexp.MustCompile(`https?://[^\s<>"]+`)
)

// ReadPDF reads what `pdftohtml -xml -i` makes of a PDF with one
// column. title is left out of the text, for the page has it on top.
func ReadPDF(r io.Reader, title string) (*PDF, error) {
	var doc struct {
		Pages []struct {
			Height int        `xml:"height,attr"`
			Pieces []pdfPiece `xml:"text"`
		} `xml:"page"`
	}
	d := xml.NewDecoder(r)
	d.Strict = false
	if err := d.Decode(&doc); err != nil {
		return nil, fmt.Errorf("pdftohtml: %w", err)
	}
	var lines []pdfLine
	for i, p := range doc.Pages {
		edge := p.Height * 8 / 100
		for _, l := range pdfLines(p.Pieces) {
			l.page = i
			l.edge = l.top < edge || l.top > p.Height-edge
			lines = append(lines, l)
		}
	}
	size := bodySize(lines)
	lines, furniture := splitFurniture(lines, size, len(doc.Pages))
	out := &PDF{body: pdfBody(lines, size, title)}
	for _, l := range furniture {
		if a := pdfAddress.FindString(l.text); a != "" {
			out.URL = a
			break
		}
	}
	return out, nil
}

// Page is the PDF as a web page.
func (p *PDF) Page(title, author string) string {
	title = html.EscapeString(title)
	return "<html><head><title>" + title +
		`</title><meta name="author" content="` +
		html.EscapeString(author) + `"></head><body><article><h1>` +
		title + "</h1>\n" + p.body + "</article></body></html>"
}

// pdfLines puts the pieces of a page together to lines.
func pdfLines(pieces []pdfPiece) []pdfLine {
	slices.SortStableFunc(pieces, func(a, b pdfPiece) int {
		return a.Top - b.Top
	})
	var out []pdfLine
	for i := 0; i < len(pieces); {
		j := i + 1
		for j < len(pieces) &&
			pieces[j].Top-pieces[i].Top <= pieces[i].Height/3 {
			j++
		}
		row := pieces[i:j]
		i = j
		slices.SortStableFunc(row, func(a, b pdfPiece) int {
			return a.Left - b.Left
		})
		l := pdfLine{top: row[0].Top, left: row[0].Left}
		for _, p := range row {
			if l.html != "" && p.Left-l.right > p.Height/5 {
				l.html += " "
			}
			l.html += p.HTML
			l.right = max(l.right, p.Left+p.Width)
			l.height = max(l.height, p.Height)
		}
		l.text = strings.Join(strings.Fields(html.UnescapeString(
			pdfTag.ReplaceAllString(l.html, ""))), " ")
		if l.text != "" {
			out = append(out, l)
		}
	}
	return out
}

// bodySize is the height most of the text is set in.
func bodySize(lines []pdfLine) int {
	letters, best := map[int]int{}, 0
	for _, l := range lines {
		letters[l.height] += len(l.text)
		if letters[l.height] > letters[best] {
			best = l.height
		}
	}
	return best
}

// splitFurniture takes out what is printed around the text: date, title,
// address and page number. It stands on the edge, and is small or comes
// back on most pages with other numbers.
func splitFurniture(all []pdfLine, size, pages int) (text,
	furniture []pdfLine) {
	key := func(l pdfLine) string {
		return pdfDigits.ReplaceAllString(l.text, "#")
	}
	seen := map[string]int{}
	for _, l := range all {
		if l.edge {
			seen[key(l)]++
		}
	}
	for _, l := range all {
		again := pages > 1 && seen[key(l)]*2 > pages
		if l.edge && (again || l.height*5 < size*4) {
			furniture = append(furniture, l)
		} else {
			text = append(text, l)
		}
	}
	return text, furniture
}

// pdfBody sets the lines as paragraphs and headings.
func pdfBody(lines []pdfLine, size int, title string) string {
	var steps []int
	right, words := 0, map[string]bool{}
	for i, l := range lines {
		if l.height == size {
			right = max(right, l.right)
		}
		if i > 0 && lines[i-1].page == l.page && l.height == size &&
			lines[i-1].height == size {
			steps = append(steps, l.top-lines[i-1].top)
		}
		for _, w := range strings.FieldsFunc(l.text, notLetter) {
			words[strings.ToLower(w)] = true
		}
	}
	step := size
	if len(steps) > 0 {
		slices.Sort(steps)
		step = steps[len(steps)/2]
	}
	var out strings.Builder
	for i := 0; i < len(lines); {
		first, j := lines[i], i+1
		whole, plain := first.html, first.text
		for ; j < len(lines) &&
			!startsBlock(lines[j-1], lines[j], step, right); j++ {
			whole = joinLines(whole, plain, lines[j], words)
			plain += " " + lines[j].text
		}
		i = j
		tag := "p"
		if first.height*5 > size*6 {
			tag = "h2"
		}
		if tag == "p" || !strings.EqualFold(plain, title) {
			fmt.Fprintf(&out, "<%s>%s</%s>\n", tag, whole, tag)
		}
	}
	return out.String()
}

func notLetter(r rune) bool { return !unicode.IsLetter(r) }

// startsBlock says whether a new paragraph or heading begins with b. On
// a new page the space above it is lost; there a paragraph has ended if
// the first word of b had room on the line before.
func startsBlock(a, b pdfLine, step, right int) bool {
	if d := a.height - b.height; d*5 > a.height || -d*5 > a.height {
		return true // another size
	}
	if a.page != b.page {
		word, _, _ := strings.Cut(b.text, " ")
		letter := (b.right - b.left) / utf8.RuneCountInString(b.text)
		need := letter * (utf8.RuneCountInString(word) + 2)
		return a.right+need < right
	}
	if b.left-a.left > b.height/2 {
		return true // indented
	}
	return (b.top-a.top)*10 > max(step, a.height)*14
}

// joinLines sets l after what is there. A hyphen at the end of the line
// goes when the word is found whole elsewhere in the text; otherwise it
// may belong to the word, and stays.
func joinLines(whole, plain string, l pdfLine,
	words map[string]bool) string {
	last, n := utf8.DecodeLastRuneInString(plain)
	before, _ := utf8.DecodeLastRuneInString(plain[:len(plain)-n])
	cut := func() string {
		i := strings.LastIndex(whole, string(last))
		return whole[:i] + whole[i+n:] + l.html
	}
	switch last {
	case '\u00ad', '\u2010':
		if strings.ContainsRune(whole, last) { // no &#173;
			return cut()
		}
	case '-', '–', '—', '/':
		if unicode.IsSpace(before) {
			break // a dash between words
		}
		heads := strings.FieldsFunc(plain, notLetter)
		tails := strings.FieldsFunc(l.text, notLetter)
		if last == '-' && len(heads) > 0 && len(tails) > 0 &&
			words[strings.ToLower(heads[len(heads)-1]+tails[0])] {
			return cut()
		}
		return whole + l.html
	}
	return whole + "\n" + l.html
}
