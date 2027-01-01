package main

// Merki: orda ein lesar hev streka under, med eller utan note. Dei er
// hendingar i loggen (SPEC.md); her vert dei leita upp i boki slik ho er
// no, og eit merkt stykke vert eit kort. Resten gjer highlights.js.

import (
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"aasen/internal/bok"
	"aasen/internal/drill"
)

// mark er eit merke slik sida fær det. Loose: orda finst ikkje lenger i
// boki; daa er staden den dei stod paa.
type mark struct {
	Id    string `json:"id"`
	N     int    `json:"n"`
	Part  int    `json:"part"` // fraa 0
	Block string `json:"block"`
	From  int    `json:"from"`
	Last  string `json:"last"`
	To    int    `json:"to"`
	Text  string `json:"text"`
	Note  string `json:"note"`
	Card  bool   `json:"card"`
	Loose bool   `json:"loose,omitempty"`
	// Kind er tomt i eit merke fraa fyrr slagi kom. Done: lesaren hev
	// teke det or lista si.
	Kind string `json:"kind,omitempty"`
	Done bool   `json:"done,omitempty"`
}

// bookmark er eit bokmerke slik sida fær det. Block og From er namnet paa
// det, som i loggen; Here og Offset er der lina stend no.
type bookmark struct {
	Id     string  `json:"id"`
	Part   int     `json:"part"` // fraa 0
	Block  string  `json:"block"`
	From   int     `json:"from"`
	Here   string  `json:"here"`
	Offset int     `json:"offset"`
	Text   string  `json:"text"`
	Share  float64 `json:"share"` // kor langt inn i boki, 0–1
	Loose  bool    `json:"loose,omitempty"`
}

// bookmarkId er det same som i marks.js.
func bookmarkId(s drill.Spot) string {
	return "bookmark:" + s.Book + ":" + s.Block + ":" + strconv.Itoa(s.From)
}

// bookmarkOf er bokmerket som eit merke utan strek (N er 0), so det vert
// leita upp i boki og sortert som dei andre.
func bookmarkOf(e drill.Event) mark {
	return mark{Id: bookmarkId(drill.Spot{Book: e.Book, Block: e.Block,
		From: e.From}), Part: max(0, delNr(e.Part)), Block: e.Block,
		From: e.From, Last: e.Block, To: e.From + bok.Lengd(e.Text),
		Text: e.Text}
}

// Bookmark: merket er eit bokmerke.
func (m mark) Bookmark() bool { return m.N == 0 }

type marklist struct {
	Parts []string `json:"parts"` // adressone til delane
	Marks []mark   `json:"marks"`
	// Bokmerki, i den rekkja dei stend.
	Bookmarks []bookmark `json:"bookmarks"`
	// Ordkorti i boki, og merket kvart av deim kom av (marks.js).
	Cards map[string]string `json:"cards"`
}

func (b *Bibliotek) markRoutes(mux *http.ServeMux, g base) {
	mux.HandleFunc("GET /marks/{id}", func(w http.ResponseWriter,
		r *http.Request) {
		l := b.marks(r.PathValue("id"))
		if l == nil {
			http.NotFound(w, r)
			return
		}
		l.Parts = g.vegAll(l.Parts)
		svarJSON(w, l)
	})
}

// markOf er merket slik loggen fortel um det.
func markOf(m drill.Mark, card bool) mark {
	last := m.Last
	if last == "" {
		last = m.Block
	}
	kind := ""
	if k := kindOf(m.Kind); k != nil {
		kind = k.Kind
	}
	return mark{Id: m.Mark, N: min(max(m.N, 1), 4),
		Part: max(0, delNr(m.Part)), Block: m.Block, From: m.From,
		Last: last, To: m.To, Text: m.Text, Note: m.Note, Card: card,
		Kind: kind, Done: m.Off()}
}

// marks er merki og bokmerki i ei bok, kvar for seg; nil utan bok.
func (b *Bibliotek) marks(id string) *marklist {
	l, set := b.marksInOrder(id)
	if l == nil {
		return nil
	}
	boki, bk := b.model(id), b.anyBook(id)
	all := l.Marks
	l.Marks = []mark{}
	for _, m := range all {
		if !m.Bookmark() {
			l.Marks = append(l.Marks, m)
			continue
		}
		s := set[m.Id]
		k := bookmark{Id: m.Id, Part: m.Part, Block: s.Block,
			From: s.From, Here: m.Block, Offset: m.From,
			Text: m.Text, Loose: m.Loose}
		if boki != nil && bk != nil && m.Part < len(boki.Delar) &&
			m.Part < len(bk.Delar) {
			k.Share = (float64(bk.ordFyre(m.Part)) +
				float64(bk.Delar[m.Part].Ord)*
					boki.Delar[m.Part].Before(m.Block)) /
				float64(max(1, bk.Ord))
		}
		l.Bookmarks = append(l.Bookmarks, k)
	}
	return l
}

// marksInOrder er merki og bokmerki i ei bok um einannan, i den rekkja
// dei stend, og kvar kvart bokmerke vart sett; nil utan bok.
func (b *Bibliotek) marksInOrder(id string) (*marklist,
	map[string]drill.Spot) {
	boki, bk := b.model(id), b.anyBook(id)
	if boki == nil || bk == nil {
		return nil, nil
	}
	l := &marklist{[]string{}, []mark{}, []bookmark{}, map[string]string{}}
	set := map[string]drill.Spot{}
	for _, d := range bk.Delar {
		l.Parts = append(l.Parts, d.Lenkja)
	}
	b.kort.Look(func(s *drill.State) {
		for card, e := range s.Info {
			if e.Book == id && e.Kind == drill.Word {
				l.Cards[card] = e.Mark
			}
		}
		for _, m := range s.Marks {
			if m.Book == id {
				_, card := s.Info[markCardId(m)]
				l.Marks = append(l.Marks, markOf(m, card))
			}
		}
		for spot, e := range s.Bookmarks {
			if spot.Book == id {
				m := bookmarkOf(e)
				l.Marks, set[m.Id] = append(l.Marks, m), spot
			}
		}
	})
	f := finder{boki, map[int][]column{}}
	order := map[string]int{}
	for i := range l.Marks {
		m := &l.Marks[i]
		if part, block := f.blockAt(m.Block); m.Bookmark() &&
			m.Text == "" && part >= 0 {
			// Attmed eit bilete stend ingi ord.
			m.Part, order[m.Id] = part, block
			continue
		}
		order[m.Id] = f.place(m)
	}
	slices.SortFunc(l.Marks, func(x, y mark) int {
		for _, d := range []int{x.Part - y.Part,
			order[x.Id] - order[y.Id], x.From - y.From} {
			if d != 0 {
				return d
			}
		}
		return strings.Compare(x.Id, y.Id)
	})
	return l, set
}

// ---- Leita upp ------------------------------------------------------

// column er teksten i ein del, berre bokstavar og tal, so korkje
// teiknsetjing, mellomrom eller blokkskil stend i vegen naar me leitar.
// Bokstavane er smaa: ei yverskrift kann ha vore i versalar.
// Er delen tvimaalt, er det éi kolonne for kvart maal.
type column struct {
	lang string
	text []rune
	at   []spot // éin for kvar bokstav i text
}

// spot er kvar ein bokstav stend: blokki i delen, og plassen i henne i
// UTF-16-einingar.
type spot struct{ block, from, to int }

type finder struct {
	boki    *bok.Bok
	columns map[int][]column
}

// add legg bokstavane i blokk nr i attaat kolonna.
func (c *column) add(s string, i int) {
	at := 0
	for _, r := range s {
		n := max(1, utf16.RuneLen(r))
		if counts(r) {
			c.text = append(c.text, low(r))
			c.at = append(c.at, spot{i, at, at + n})
		}
		at += n
	}
}

func counts(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

func low(r rune) rune {
	if r == 'ſ' {
		return 's'
	}
	return unicode.ToLower(r)
}

func (f finder) in(part int) []column {
	if cc, ok := f.columns[part]; ok {
		return cc
	}
	blocks := f.boki.Delar[part].Blokker
	var langs []string
	for _, bl := range blocks {
		if bl.Par != "" && !slices.Contains(langs, bl.Maal) {
			langs = append(langs, bl.Maal)
		}
	}
	if langs == nil {
		langs = []string{""}
	}
	var cc []column
	for _, lang := range langs {
		c := column{lang: lang}
		for i, bl := range blocks {
			if bl.Id != "" && (bl.Par == "" || bl.Maal == lang) {
				c.add(bl.Tekst(), i)
			}
		}
		cc = append(cc, c)
	}
	f.columns[part] = cc
	return cc
}

// index er den fyrste bokstaven som ikkje stend fyre staden.
func (c *column) index(block, from int) int {
	return sort.Search(len(c.at), func(i int) bool {
		s := c.at[i]
		return s.block > block || s.block == block && s.from >= from
	})
}

// nearest er den staden q stend som er næmast want, eller -1.
func (c *column) nearest(q []rune, want int) int {
	is := func(i int) bool {
		return i >= 0 && i+len(q) <= len(c.text) &&
			slices.Equal(c.text[i:i+len(q)], q)
	}
	for d := range len(c.text) + 1 {
		if is(want - d) {
			return want - d
		}
		if is(want + d) {
			return want + d
		}
	}
	return -1
}

// some er kor mange av n bokstavar ei retting kann ha skift: éin, og éin
// til for kvar tiande.
func some(n int) int { return 1 + n/10 }

// near er kor langt rettingar framfyre kann ha flutt n bokstavar.
func near(n int) int { return some(n) + min(n, 20) }

func distance(a, b int) int { return max(a-b, b-a) }

// cut er 1 naar eit ord held fram yver bokstav i, og 0 millom tvo ord.
func (c *column) cut(i int) int {
	if i > 0 && i < len(c.at) && c.at[i].block == c.at[i-1].block &&
		c.at[i].from == c.at[i-1].to {
		return 1
	}
	return 0
}

// like er dei heile ordi nær want som er likast q, fraa og til; usant
// naar meir er annleis enn ei retting skifter (some). Er q so stutt at
// éin bokstav er meir enn ein tridjepart, lyt ordet byrja der det stod.
// Telefonen hev same regelen (Marks.kt i svar).
func (c *column) like(q []rune, want int) (int, int, bool) {
	n := len(q)
	most := some(n)
	start := max(0, want-near(n))
	// Heller millom tvo ord, og so næmast.
	off := func(x int) [2]int {
		return [2]int{c.cut(x), distance(x, want)}
	}
	less := func(a, b [2]int) bool { return slices.Compare(a[:], b[:]) < 0 }
	// d[i]: kor ulike dei fyrste i bokstavane i q er det som endar her,
	// paa det beste. s[i]: kvar det byrjar.
	d, s := make([]int, n+1), make([]int, n+1)
	for i := range d {
		d[i], s[i] = i, start
	}
	from, to, found := 0, 0, false
	var least [4]int
	for j := start; j < min(len(c.text), want+n+near(n)); j++ {
		dWas, sWas := d[0], s[0]
		d[0], s[0] = 0, j+1
		for i := 1; i <= n; i++ {
			e, x := dWas, sWas
			if q[i-1] != c.text[j] {
				e++
			}
			// Boki hev ein bokstav meir her, eller ein mindre.
			for _, k := range [2]int{i, i - 1} {
				if d[k]+1 < e ||
					d[k]+1 == e && less(off(s[k]), off(x)) {
					e, x = d[k]+1, s[k]
				}
			}
			dWas, sWas = d[i], s[i]
			d[i], s[i] = e, x
		}
		x := s[n]
		if d[n] > most || d[n] >= n || x > j ||
			3*d[n] > n && x != want {
			continue
		}
		key := [4]int{d[n], c.cut(x) + c.cut(j+1), distance(x, want),
			distance(j+1-x, n)}
		if !found || slices.Compare(key[:], least[:]) < 0 {
			from, to, found, least = x, j+1, true, key
		}
	}
	for found && c.cut(from) > 0 {
		from--
	}
	for found && c.cut(to) > 0 {
		to++
	}
	return from, to, found
}

func (f finder) blockAt(id string) (part, block int) {
	for i, d := range f.boki.Delar {
		for j, bl := range d.Blokker {
			if bl.Id == id && id != "" {
				return i, j
			}
		}
	}
	return -1, -1
}

// place set merket der orda stend no, og gjev nummeret paa blokki, til
// aa sortera etter. Blokki gjeld fyrst; er ho burte, leitar me i heile
// boki.
func (f finder) place(m *mark) int {
	var q column
	q.add(m.Text, 0)
	part, block := f.blockAt(m.Block)
	parts := []int{part}
	if part < 0 {
		parts = parts[:0]
		for i := range f.boki.Delar {
			parts = append(parts, i)
		}
	}
	for _, i := range parts {
		for _, c := range f.in(i) {
			if len(q.text) > 0 && f.placeIn(m, &c, q.text, i, block) {
				_, block = f.blockAt(m.Block)
				return block
			}
		}
	}
	m.Loose = true
	if part >= 0 {
		m.Part = part
	}
	return block
}

// placeIn finn orda i kolonna. Er dei ikkje der dei stod, vert det som er
// likast deim der, teke fyre same ordi ein annan stad: daa er det ordi
// sjølve som er retta. Loggen vert aldri skift.
func (f finder) placeIn(m *mark, c *column, q []rune,
	part, block int) bool {
	blocks := f.boki.Delar[part].Blokker
	if block >= 0 && blocks[block].Par != "" &&
		blocks[block].Maal != c.lang {
		return false // same ordet kann finnast i det andre maalet
	}
	f.passCaption(m, c, q)
	want := c.index(block, m.From)
	i := c.nearest(q, want)
	if block >= 0 && (i < 0 || distance(i, want) > near(len(q))) {
		if x, z, ok := c.like(q, want); ok &&
			(i < 0 || distance(x, want) <= some(len(q))) {
			m.Part = part
			c.set(m, blocks, x, z)
			return true
		}
	}
	if i < 0 {
		return false
	}
	m.Part = part
	// Stend alt som det stod, gjeld plassane i loggen. Er noko sett inn
	// framfyre, kann bokstavane høva medan endane ikkje gjer det.
	text := utf16.Encode([]rune(m.Text))
	same := func(b, at int, sign uint16) bool {
		if b < 0 {
			return false
		}
		t := utf16.Encode([]rune(blocks[b].Tekst()))
		return at >= 0 && at < len(t) &&
			low(rune(t[at])) == low(rune(sign))
	}
	if p, last := f.blockAt(m.Last); i == want && p == part &&
		c.index(last, m.To) == i+len(q) &&
		same(block, m.From, text[0]) &&
		same(last, m.To-1, text[len(text)-1]) {
		return true
	}
	c.set(m, blocks, i, i+len(q))
	return true
}

// passCaption flyttar plassane i eit merke fraa fyrr det kom eit skilje
// etter yverskrifti i ein tabell (bok.CaptionEnd). Loggen segjer ikkje kva
// slag plassar han hev, so ordi avgjer: stend dei der alt, er merket nytt.
func (f finder) passCaption(m *mark, c *column, q []rune) {
	p, a := f.blockAt(m.Block)
	r, z := f.blockAt(m.Last)
	if p < 0 || p != r {
		return
	}
	blocks := f.boki.Delar[p].Blokker
	from, to := m.From, m.To
	if n := blocks[a].CaptionEnd(); n >= 0 && from >= n {
		from++
	}
	if n := blocks[z].CaptionEnd(); n >= 0 && to > n {
		to++
	}
	there := func(from, to int) bool {
		i, j := c.index(a, from), c.index(z, to)
		return i <= j && slices.Equal(c.text[i:j], q)
	}
	if !there(m.From, m.To) && there(from, to) {
		m.From, m.To = from, to
	}
}

// set legg merket paa bokstavane fraa i til z, og paa dei teikni det hev i
// endane, um boki hev deim der.
func (c *column) set(m *mark, blocks []*bok.Blokk, i, z int) {
	a, e := c.at[i], c.at[z-1]
	from, to := a.from, e.to
	sign := func(r rune) bool { return !counts(r) }
	before := utf16.Encode([]rune(m.Text[:len(m.Text)-
		len(strings.TrimLeftFunc(m.Text, sign))]))
	after := utf16.Encode([]rune(
		m.Text[len(strings.TrimRightFunc(m.Text, sign)):]))
	t := utf16.Encode([]rune(blocks[a.block].Tekst()))
	if n := from - len(before); n >= 0 &&
		slices.Equal(t[n:from], before) {
		from = n
	}
	t = utf16.Encode([]rune(blocks[e.block].Tekst()))
	if n := to + len(after); n <= len(t) && slices.Equal(t[to:n], after) {
		to = n
	}
	m.Block, m.From = blocks[a.block].Id, from
	m.Last, m.To = blocks[e.block].Id, to
}

// ---- Korti ----------------------------------------------------------

func passageCardId(book, mark string) string {
	return drill.Passage + ":" + book + ":" + mark
}

// markCardId er kortet eit merke gjev: eit ord vert eit vanleg ordkort,
// eit lenger stykke vert gøymt for seg.
func markCardId(m drill.Mark) string {
	if m.Text != "" && reOrd.FindString(m.Text) == m.Text {
		return ordkortId(m.Book, m.Text)
	}
	return passageCardId(m.Book, m.Mark)
}

// cardIn er kortet id, med noti slik ho er no.
func (b *Bibliotek) cardIn(s *drill.State, id string) Kort {
	e := s.Info[id]
	c := b.kortAv(e)
	c.Note = s.Marks[e.Mark].Note
	return c
}

func (b *Bibliotek) passageQuestion(c Kort, sp Spursmaal) Spursmaal {
	sp.Spurnad = "Kva ord manglar?"
	sp.Passage = true
	if m := b.model(c.Bok); m != nil {
		sp.Maal = m.Maal
	}
	sp.Fyre, sp.Etter = cutOut(c.Tekst, c.Ord, c.Nr)
	return sp
}

// cutOut gjev det som stend fyre og etter form i teksten. from er i
// UTF-16-einingar.
func cutOut(text, form string, from int) (string, string) {
	t, w := utf16.Encode([]rune(text)), utf16.Encode([]rune(form))
	if from >= 0 && from+len(w) <= len(t) &&
		slices.Equal(t[from:from+len(w)], w) {
		return string(utf16.Decode(t[:from])),
			string(utf16.Decode(t[from+len(w):]))
	}
	before, after, ok := strings.Cut(text, form)
	if !ok {
		return "", ""
	}
	return before, after
}
