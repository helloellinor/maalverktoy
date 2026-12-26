package main

// Assembly: from Vision's rows to a book in Markdown.
//
//	# I. Vinteren         a part page (headings only)
//	## 1. BRUA            a chapter or section heading
//	* * *                 a gap in the text
//	[s. 12]               printed page 12 starts here
//
// Paragraphs are separated by a blank line; a paragraph starts where
// a line is indented. Page numbers, library stamps and the
// publisher's lists at the back go; words split with a hyphen at the
// line end are joined; chapter numbers OCR lost are put back.

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// row is one line of text as Vision saw it on the page. Coordinates
// are fractions of the page, y counted from the top.
type row struct {
	x, top, bottom, h float64
	text              string
}

var (
	digitsOnly = regexp.MustCompile(`^\d{1,3}\.?$`)
	roman      = regexp.MustCompile(`^[IVX]{1,4}\.?$`)
	lookNum    = regexp.MustCompile(`^[SlIOo]\.?$`) // misread digits
	punctOnly  = regexp.MustCompile(`^[\p{P}\p{S}\s]+$`)
	yearLine   = regexp.MustCompile(`^1[89]\d\d\b`)
	listLine   = regexp.MustCompile(`^[A-Z]?\s?\d+\s[^:]{2,30}:`)
	// «-Men»: no printed line starts with a hyphen, so it is a dash.
	gluedDash  = regexp.MustCompile(`^[-–—](\p{L})`)
	speech     = regexp.MustCompile(`^[-–—] [\p{Lu}«]`)
	spacedDash = regexp.MustCompile(` -([ ,.:;!?)»])`)
	signature  = regexp.MustCompile(`^\d+\.\s`) // "3. Sol-huset"
	stamps     = regexp.MustCompile(
		`(?i)skole|lesesal|bibliotek|trykkeri|depot|NB Rana`)
	wordRE = regexp.MustCompile(`[\p{L}]+(?:-[\p{L}]+)*`)
	reStop = regexp.MustCompile(`[.!?…][»)]*$`)
)

// Gaps between lines, in line heights.
const (
	breakGap   = 1.2 // a blank line in the text: "* * *"; see -blank
	sectionGap = 3.5 // room for a lost section number
	lowGap     = 1.8 // a page starting this low lost its number
	titleSize  = 1.2 // a part title is set this much larger
)

// layout is what assembly must know about the whole book's pages.
type layout struct {
	top   float64 // where the first line usually stands
	blank float64 // gap that counts as a blank line, in line heights
}

// usualTop is the median place of the first line on pages of prose.
func usualTop(pages map[string][]row) float64 {
	var tops []float64
	for _, rows := range pages {
		if m, _ := measure(rows); m >= 0 && len(rows) >= 8 {
			tops = append(tops, rows[0].top)
		}
	}
	if len(tops) == 0 {
		return 0.1
	}
	sort.Float64s(tops)
	return tops[len(tops)/2]
}

// markOpen and markClose fence a page mark while lines are joined, so
// a word split over two pages is joined before the mark is placed.
const markOpen, markClose = "\x00", "\x01"

func assembleBook(o nbOptions, pages []nbPage, md nbMeta) error {
	byName, order, err := readRows(o.ocrFile())
	if err != nil {
		return err
	}
	labels := map[string]string{}
	for _, p := range pages {
		labels[p.num+".jpg"] = p.label
	}
	top := usualTop(byName)
	for name, rows := range byName {
		byName[name] = straighten(clean(rows, top))
	}
	j := newJoiner(byName)
	body := assemble(byName, order, labels, j, layout{top, o.blank})
	head := frontMatter(md, o.urn(), o.lang)
	text := head + body
	if err := os.WriteFile(o.book(), []byte(text), 0o644); err != nil {
		return err
	}
	fmt.Printf("wrote %s\n", o.book())
	return nil
}

// frontMatter is the metadata block on top of the book.
func frontMatter(md nbMeta, urn string, lang language) string {
	var b strings.Builder
	line := func(k, v string) {
		if v != "" {
			fmt.Fprintf(&b, "%s: %s\n", k, v)
		}
	}
	b.WriteString("---\n")
	line("title", md.Title)
	line("subtitle", md.Subtitle)
	line("author", md.Author)
	line("year", md.Year)
	line("published", md.Published)
	line("extent", md.Extent)
	line("urn", urn)
	line("source", "https://urn.nb.no/"+urn)
	line("text", "OCR (Apple Vision, "+lang.vision[0]+
		") of the nb.no scan, proofread")
	line("pages", "'[s. N] stands before the first word of "+
		"printed page N'")
	b.WriteString("---\n\n")
	return b.String()
}

func assemble(pages map[string][]row, order []string,
	labels map[string]string, j *joiner, lay layout) string {
	bare, titled := countNumerals(pages)
	numbered := bare >= 3 && bare > titled // sections "1", "2", …
	var b strings.Builder
	var para []string // lines of the paragraph being built
	flush := func() {
		if len(para) > 0 {
			b.WriteString(j.join(para) + "\n\n")
			para = nil
		}
	}
	var n numbering
	heading := func(mark string, heads []string) {
		flush()
		heads = n.fix(mark, heads)
		b.WriteString(mark + " " + strings.Join(heads, ". ") + "\n\n")
	}
	started := false
	for _, name := range order {
		rows := pages[name]
		if !started && !opensText(rows) {
			continue // title pages and the like
		}
		started = true
		if isBackMatter(rows) {
			break // lists of other books: the story is over
		}
		pageMark := ""
		if l := labels[name]; l != "" {
			pageMark = markOpen + "[s. " + l + "]" + markClose
		}
		margin, lineH := measure(rows)
		if margin < 0 && len(rows) > 3 {
			heads, verse := splitVerse(rows)
			if len(heads) > 0 {
				heading("##", heads)
			}
			flush()
			b.WriteString(unfence(pageMark) + verse)
			continue
		}
		title := partTitle(rows, lineH)
		lost := numbered &&
			(sunk(rows) || startsLow(rows, lineH, lay))
		if len(title) > 0 {
			rows = rows[len(title):]
			flush()
			n.titledPart()
			b.WriteString("# " + j.join(title) + "\n\n")
			lost = !digitsOnly.MatchString(rows[0].text)
		}
		if lost {
			heading("##", nil) // its number was lost
		}
		var heads []string
		body := false
		var prevBottom float64
		for _, r := range rows {
			if digitsOnly.MatchString(r.text) ||
				(!body && isHeading(r, margin)) {
				heads = append(heads, r.text)
				continue
			}
			gap := 0.0
			if body {
				gap = (r.top - prevBottom) / lineH
			}
			switch {
			case len(heads) > 0:
				heading("##", heads)
				heads = nil
			case numbered && gap > sectionGap:
				heading("##", nil) // its number was lost
			case gap > lay.blank,
				!body && lay.blank < 1 && paraEnded(para) &&
					r.x-margin < 0.02:
				flush()
				b.WriteString("* * *\n\n")
			case r.x-margin > 0.02, // indent: a new paragraph
				body && newSpeech(para, r.text):
				flush()
			}
			para = append(para, pageMark+r.text)
			pageMark = ""
			body = true
			prevBottom = r.bottom
		}
		if len(heads) > 0 { // headings only: a part title page
			heading("#", heads)
		}
	}
	flush()
	text := strings.TrimSpace(b.String()) + "\n"
	if n.lostFirstPart {
		text = "# I\n\n" + text
	}
	return text
}

// partTitle gives the lines of a title set large on top of a page of
// prose, over the chapter number: a part that starts on the same page
// as its first chapter. The number, or room for a lost one, follows.
func partTitle(rows []row, lineH float64) []string {
	var title []string
	for i, r := range rows {
		number := digitsOnly.MatchString(r.text)
		large := r.bottom-r.top > titleSize*lineH
		if !large || number || roman.MatchString(r.text) ||
			utf8.RuneCountInString(r.text) >= 40 {
			if i == 0 || len(rows)-i < 8 {
				return nil // no title, or no prose below it
			}
			gap := (r.top - rows[i-1].bottom) / lineH
			if !number && gap < sectionGap {
				return nil
			}
			return title
		}
		title = append(title, r.text)
	}
	return nil
}

// paraEnded: the page before ended with a short last line and a stop.
// Paragraphs are indented, so a new page that then starts at the
// margin has a blank line in front of it. Only for a book with -blank
// under 1, one that sets off its sections by a single blank line.
func paraEnded(para []string) bool {
	if len(para) < 2 {
		return false
	}
	last := para[len(para)-1]
	return utf8.RuneCountInString(last) < 45 &&
		reStop.MatchString(last)
}

// startsLow: prose that starts a number's height below the usual top.
func startsLow(rows []row, lineH float64, lay layout) bool {
	return len(rows) >= 8 && !digitsOnly.MatchString(rows[0].text) &&
		rows[0].top-lay.top > lowGap*lineH
}

func unfence(mark string) string {
	if mark == "" {
		return ""
	}
	return strings.Trim(mark, markOpen+markClose) + " "
}

// clean drops page numbers, lone marks and library stamps in the top
// or bottom margin. A stamp is a short line; a full line of prose may
// well speak of a school or a library. top is where the text usually
// starts.
func clean(rows []row, top float64) []row {
	noteTop := min(0.06, top-0.015)
	var keep []row
	for i, r := range rows {
		t := strings.TrimSpace(r.text)
		t = strings.ReplaceAll(t, "ı", "i") // no dotless i in Norwegian
		t = gluedDash.ReplaceAllString(t, "– $1")
		edge := r.top < 0.1 || r.top > 0.85
		last := i == len(rows)-1
		short := utf8.RuneCountInString(t) < 25
		switch {
		case last && r.top > 0.75 && digitsOnly.MatchString(t):
		case r.top > 0.83 && digitsOnly.MatchString(t):
		case r.top > 0.83 && short && signature.MatchString(t):
		case short && strings.Contains(t, "×"): // printer's mark
		case punctOnly.MatchString(t):
		case edge && utf8.RuneCountInString(t) < 32 &&
			stamps.MatchString(t):
		// Pencil notes above the text («Merk:»).
		case r.top < noteTop && !digitsOnly.MatchString(t) &&
			utf8.RuneCountInString(t) < 40:
		default:
			r.text = t
			keep = append(keep, r)
		}
	}
	return keep
}

// straighten takes the tilt out of a page. On a page scanned askew the
// margin drifts sideways from top to bottom, by more than an indent, and
// lines far down pass for new paragraphs. The right tilt is the one that
// puts most lines straight under each other, at the margin or the indent.
func straighten(rows []row) []row {
	if len(rows) < 12 {
		return rows // too little to measure
	}
	const step, reach = 0.002, 50 // up to a tenth of the page width
	const near = 0.004            // Vision's own wobble
	best, bestHits := 0, 0
	for i := 0; i <= 2*reach; i++ {
		n := (i + 1) / 2 // 0, 1, -1, 2, -2, …: the least tilt wins
		if i%2 == 0 {
			n = -n
		}
		hits := 0
		for a, r := range rows {
			for _, q := range rows[:a] {
				d := r.x - q.x - float64(n)*step*(r.top-q.top)
				if math.Abs(d) < near {
					hits++
				}
			}
		}
		if hits > bestHits {
			best, bestHits = n, hits
		}
	}
	out := make([]row, len(rows))
	for i, r := range rows {
		r.x -= float64(best) * step * (r.top - 0.5)
		out[i] = r
	}
	return out
}

// countNumerals counts lone numbers followed straight by text, the
// mark of a book in numbered sections (Fuglane); chapters with a
// title under the number (Is-slottet) do not count.
func countNumerals(pages map[string][]row) (bare, titled int) {
	for _, rows := range pages {
		for i := 0; i+1 < len(rows); i++ {
			if !digitsOnly.MatchString(rows[i].text) {
				continue
			}
			if utf8.RuneCountInString(rows[i+1].text) >= 40 {
				bare++
			} else {
				titled++
			}
		}
	}
	return bare, titled
}

// isBackMatter: a page that lists books, by year or by series number.
func isBackMatter(rows []row) bool {
	hits := 0
	for _, r := range rows {
		if yearLine.MatchString(r.text) ||
			listLine.MatchString(r.text) {
			hits++
		}
	}
	return hits >= 5
}

// opensText: the page starts a part or a chapter: a numeral on top,
// or prose that starts low on the page (the numeral lost by OCR).
func opensText(rows []row) bool {
	for _, r := range rows {
		numeral := roman.MatchString(r.text) ||
			digitsOnly.MatchString(r.text)
		if r.top < 0.4 && numeral {
			return true
		}
	}
	return sunk(rows)
}

// sunk: a page of prose whose first line sits well down the page,
// as a chapter's first page does.
func sunk(rows []row) bool {
	return len(rows) >= 8 && rows[0].top > 0.2 &&
		!digitsOnly.MatchString(rows[0].text)
}

// isHeading: a short line well in from the left margin.
func isHeading(r row, margin float64) bool {
	short := utf8.RuneCountInString(r.text) < 40
	return short && (margin < 0 || r.x > margin+0.06)
}

// splitVerse reads a page of short lines: a numbered title on top,
// then verse with its line breaks and stanza gaps kept.
func splitVerse(rows []row) (heads []string, verse string) {
	i := 0
	for i < len(rows) && rows[i].top < 0.22 && i < 2 {
		heads = append(heads, rows[i].text)
		i++
	}
	var b strings.Builder
	prev := -1.0
	for _, r := range rows[i:] {
		if prev >= 0 && r.top-prev > 0.8*r.h {
			b.WriteString("\n")
		}
		b.WriteString(r.text + "  \n")
		prev = r.bottom
	}
	return heads, b.String() + "\n"
}

// numbering puts back part and chapter numbers OCR lost or misread:
// parts count I, II, III; chapters 1, 2, 3 within a part, or on
// through the whole book (Fuglane 1957). A number OCR did read sets
// the count.
type numbering struct {
	part, chapter int
	newPart       bool // a part heading came, no chapter yet
	runOn         bool // chapters run on across parts
	lostFirstPart bool // the first part page OCR read is II
}

// titledPart: a part with a name and no number begins.
func (n *numbering) titledPart() {
	n.part++
	n.newPart = n.chapter > 0
}

func (n *numbering) fix(mark string, heads []string) []string {
	read := -1 // the number OCR read, if any
	if len(heads) > 0 {
		h := strings.TrimSuffix(heads[0], ".")
		if v, err := strconv.Atoi(h); err == nil {
			read = v
		}
		if mark == "#" && n.part == 0 && h == "II" {
			n.lostFirstPart = true
			n.part = 1
		}
	}
	if mark == "#" {
		n.part++
		n.newPart = n.chapter > 0
		return renumber(heads, romanOf(n.part))
	}
	switch {
	case n.newPart && read == 1:
		n.chapter = 1
	case n.newPart && read == n.chapter+1:
		n.runOn = true
		n.chapter = read
	case n.newPart && !n.runOn:
		n.chapter = 1
	default:
		n.chapter++
		if read > n.chapter && read <= n.chapter+3 {
			n.chapter = read // OCR saw it; trust it
		}
	}
	n.newPart = false
	return renumber(heads, strconv.Itoa(n.chapter))
}

// renumber sets the numeral in front of a heading to want, whether
// OCR read it right, misread it ("S" for 5) or lost it.
func renumber(heads []string, want string) []string {
	if len(heads) > 0 {
		h := heads[0]
		misread := len(heads) > 1 && lookNum.MatchString(h)
		if digitsOnly.MatchString(h) || roman.MatchString(h) ||
			misread {
			heads[0] = want
			return heads
		}
	}
	return append([]string{want}, heads...)
}

func romanOf(n int) string {
	r := []string{"", "I", "II", "III", "IV", "V", "VI", "VII",
		"VIII", "IX", "X"}
	if n < len(r) {
		return r[n]
	}
	return strconv.Itoa(n)
}

// measure finds the left margin and the usual line height of a page
// from its long lines. margin is -1 when the page has no long lines.
func measure(rows []row) (margin, lineH float64) {
	var xs, hs []float64
	for _, r := range rows {
		if utf8.RuneCountInString(r.text) >= 40 {
			xs = append(xs, r.x)
			hs = append(hs, r.bottom-r.top)
		}
	}
	if len(xs) == 0 {
		return -1, 0.025
	}
	sort.Float64s(xs)
	sort.Float64s(hs)
	return leftOf(rows, xs[len(xs)/5], len(xs)), hs[len(hs)/2]
}

// leftOf looks for a truer margin a step to the left of x. On a page of
// short speeches most long lines are indented, and the indent passes for
// the margin; the lines that run on then stand left of it. One such line
// may be a slip of the OCR, unless the page has hardly any long lines.
func leftOf(rows []row, x float64, long int) float64 {
	var left []float64
	for _, r := range rows {
		if d := x - r.x; d > 0.02 && d < 0.05 &&
			!digitsOnly.MatchString(r.text) {
			left = append(left, r.x)
		}
	}
	if len(left) == 0 || len(left) == 1 && long > 4 {
		return x
	}
	sort.Float64s(left)
	return left[len(left)/2]
}

// newSpeech: a line of speech the printer forgot to indent. The line
// before is short and ends with a stop, so its paragraph is over.
func newSpeech(para []string, text string) bool {
	if len(para) == 0 || !speech.MatchString(text) {
		return false
	}
	last := para[len(para)-1]
	return utf8.RuneCountInString(last) < 25 && reStop.MatchString(last)
}

// joiner closes words split over a line break. It knows which words
// the book writes with a hyphen inside a line («Sol-huset»,
// «stall-lykt»), and keeps the hyphen for those.
type joiner struct {
	hyphened map[string]bool
	plain    map[string]bool
}

func newJoiner(pages map[string][]row) *joiner {
	j := &joiner{hyphened: map[string]bool{}, plain: map[string]bool{}}
	for _, rows := range pages {
		for _, r := range rows {
			t := strings.TrimSuffix(r.text, "-")
			for _, w := range wordRE.FindAllString(t, -1) {
				w = strings.ToLower(w)
				if strings.Contains(w, "-") {
					j.hyphened[w] = true
				} else {
					j.plain[w] = true
				}
			}
		}
	}
	return j
}

// join makes one paragraph: hyphenated breaks are closed, a spaced
// hyphen becomes a dash, and page marks are set after the word they
// fell inside.
func (j *joiner) join(lines []string) string {
	var s string
	for i, l := range lines {
		mark := ""
		if strings.HasPrefix(l, markOpen) {
			end := strings.Index(l, markClose)
			mark, l = l[1:end], l[end+1:]
		}
		if i == 0 {
			s = strings.TrimSpace(mark + " " + l)
			continue
		}
		first, _ := utf8.DecodeRuneInString(l)
		split := strings.HasSuffix(s, "-") &&
			!strings.HasSuffix(s, " -")
		if split && unicode.IsLower(first) {
			word, rest, _ := strings.Cut(l, " ")
			s = j.close(s, word)
			if mark != "" {
				s += " " + mark
			}
			if rest != "" {
				s += " " + rest
			}
			continue
		}
		if mark != "" {
			s += " " + mark
		}
		s += " " + l
	}
	// One dash for speech and breaks: Vision gives -, -- and —.
	s = strings.ReplaceAll(s, "—", "–")
	s = strings.ReplaceAll(s, "-- ", "– ")
	// Twice: in «- - -» each dash shares its space with the next.
	s = spacedDash.ReplaceAllString(s, " –$1")
	s = spacedDash.ReplaceAllString(s, " –$1")
	if strings.HasPrefix(s, "- ") { // a line of speech
		s = "–" + s[1:]
	}
	if strings.HasSuffix(s, " -") {
		s = s[:len(s)-1] + "–"
	}
	return s
}

// close joins s, ending in «head-», with word from the next line.
func (j *joiner) close(s, word string) string {
	cut := strings.LastIndexAny(s[:len(s)-1], " \u00a0")
	head := s[cut+1 : len(s)-1]
	hw := wordRE.FindAllString(head, -1)
	tw := wordRE.FindString(word)
	if len(hw) > 0 && tw != "" {
		h := strings.ToLower(hw[len(hw)-1])
		t := strings.ToLower(tw)
		if j.hyphened[h+"-"+t] && !j.plain[h+t] {
			return s + word
		}
		// Three of a letter never meet in a word; such a
		// compound is written with its hyphen: «stall-lykt».
		if tripled(h, t) {
			return s + word
		}
	}
	return s[:len(s)-1] + word
}

// tripled says whether joining a and b puts three of a letter in a
// row at the seam.
func tripled(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 || len(rb) == 0 {
		return false
	}
	seam := string(ra[max(0, len(ra)-2):]) + string(rb[:min(2, len(rb))])
	r := []rune(seam)
	for i := 2; i < len(r); i++ {
		if r[i] == r[i-1] && r[i] == r[i-2] {
			return true
		}
	}
	return false
}

// sameLine puts together a line Vision gave as two rows, right part
// first: rows at the same height, the second further left.
func sameLine(rows []row) []row {
	var out []row
	for _, r := range rows {
		if len(out) > 0 {
			p := &out[len(out)-1]
			if r.top-p.top < 0.3*p.h && r.x < p.x-0.1 &&
				!digitsOnly.MatchString(p.text) {
				p.text = r.text + " " + p.text
				p.x = r.x
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

// readRows loads ocr.tsv grouped by page, each page sorted top-down.
func readRows(path string) (map[string][]row, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	num := func(s string) float64 {
		v, _ := strconv.ParseFloat(s, 64)
		return v
	}
	pages := map[string][]row{}
	var order []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		c := strings.SplitN(sc.Text(), "\t", 6)
		if len(c) < 6 {
			continue
		}
		if _, seen := pages[c[0]]; !seen {
			order = append(order, c[0])
		}
		r := row{num(c[1]), num(c[2]), num(c[3]), num(c[4]), c[5]}
		pages[c[0]] = append(pages[c[0]], r)
	}
	for _, rows := range pages {
		sort.SliceStable(rows, func(i, j int) bool {
			return rows[i].top < rows[j].top
		})
	}
	for name, rows := range pages {
		pages[name] = sameLine(rows)
	}
	sort.Strings(order)
	return pages, order, sc.Err()
}
