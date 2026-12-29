package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"aasen/internal/bok"
	"aasen/internal/drill"
)

func para(id, text string) *bok.Blokk {
	return &bok.Blokk{Id: id, Slag: bok.Avsnitt,
		Bitar: []bok.Bit{{T: text}}}
}

func TestMarksFindTheWords(t *testing.T) {
	line := func(id, lang, text string) *bok.Blokk {
		b := para(id, text)
		b.Slag, b.Par, b.Maal = bok.Vers, "1", lang
		return b
	}
	b := &bok.Bok{Id: "x", Delar: []bok.Del{
		{Id: "a1", Blokker: []*bok.Blokk{
			para("a1.b1", "Katten søv. Hunden søv, og katten søv."),
			para("a1.b2", "«Ja», ſagde han 😀 stilt."),
			para("a1.b3", "So gjekk dei.")}},
		{Id: "a2", Blokker: []*bok.Blokk{
			line("a2.b1", "non", "ein tveir"),
			line("a2.b2", "non", "trir"),
			line("a2.b3", "nn", "ein two"),
			line("a2.b4", "nn", "tri")}},
	}}
	f := finder{b, map[int][]column{}}
	type at struct {
		block string
		from  int
		last  string
		to    int
	}
	for name, c := range map[string]struct {
		text      string
		was, want at
	}{
		"as it stood": {"søv,", at{"a1.b1", 19, "a1.b1", 23},
			at{"a1.b1", 19, "a1.b1", 23}},
		"the nearest": {"søv", at{"a1.b1", 30, "a1.b1", 33},
			at{"a1.b1", 34, "a1.b1", 37}},
		"other signs": {"Ja sagde", at{"a1.b2", 0, "a1.b2", 8},
			at{"a1.b2", 1, "a1.b2", 11}},
		"once in capitals": {"SO GJEKK", at{"a1.b3", 0, "a1.b3", 8},
			at{"a1.b3", 0, "a1.b3", 8}},
		"after a wide sign": {"stilt", at{"a1.b2", 0, "a1.b2", 5},
			at{"a1.b2", 19, "a1.b2", 24}},
		"over two": {"stilt.\nSo gjekk", at{"a1.b2", 19, "a1.b3", 8},
			at{"a1.b2", 19, "a1.b3", 8}},
		"block gone": {"tveir", at{"a1.b99", 0, "a1.b99", 5},
			at{"a2.b1", 4, "a2.b1", 9}},
		"past the other language": {"two\ntri",
			at{"a2.b3", 4, "a2.b4", 3}, at{"a2.b3", 4, "a2.b4", 3}},
		"in both languages": {"ein", at{"a2.b3", 0, "a2.b3", 3},
			at{"a2.b3", 0, "a2.b3", 3}},
		"the first language": {"tveir\ntrir",
			at{"a2.b1", 4, "a2.b2", 4}, at{"a2.b1", 4, "a2.b2", 4}},
	} {
		m := mark{Block: c.was.block, From: c.was.from,
			Last: c.was.last, To: c.was.to, Text: c.text}
		f.place(&m)
		got := at{m.Block, m.From, m.Last, m.To}
		if m.Loose || got != c.want {
			t.Errorf("%s: %+v, want %+v, loose %v", name, got,
				c.want, m.Loose)
		}
	}
	for _, text := range []string{"geiti", "—", ""} {
		m := mark{Block: "a1.b1", Last: "a1.b1", To: 5, Text: text}
		if f.place(&m); !m.Loose || m.Block != "a1.b1" {
			t.Errorf("%q: %+v", text, m)
		}
	}
	empty := finder{&bok.Bok{}, map[int][]column{}}
	m := mark{Block: "a1.b1", Text: "Katten"}
	if empty.place(&m); !m.Loose {
		t.Errorf("no book: %+v", m)
	}
}

// Every place in a table with a caption, as it was written down before
// there was a separator after the caption, and as it is now.
func TestMarksInACaptionedTable(t *testing.T) {
	cell := func(s string) bok.Celle {
		return bok.Celle{Bitar: []bok.Bit{{T: s}}}
	}
	table := &bok.Blokk{Id: "a1.b2", Slag: bok.Tabell,
		Bitar: []bok.Bit{{T: "Fisk 😀 i vatnet"}},
		Rader: [][]bok.Celle{{cell("Slag"), cell("lala, la")},
			{cell("Slag"), cell("")}, {cell("«Aure»"), cell("311")}}}
	f := finder{&bok.Bok{Delar: []bok.Del{{Id: "a1",
		Blokker: []*bok.Blokk{para("a1.b1", "Fyre vatnet."), table,
			para("a1.b3", "Etter Slag.")}}}}, map[int][]column{}}
	now := utf16.Encode([]rune(table.Tekst()))
	n := table.CaptionEnd()
	was := slices.Delete(slices.Clone(now), n, n+1)
	letters := func(t []uint16) string {
		var c column
		c.add(string(utf16.Decode(t)), 0)
		return string(c.text)
	}
	// words is from the first letter in now[from:to] to the last.
	words := func(from, to int) [2]int {
		for from < to && letters(now[from:from+1]) == "" {
			from++
		}
		for from < to && letters(now[to-1:to]) == "" {
			to--
		}
		return [2]int{from, to}
	}
	check := func(text []uint16, from, to, a, z int) {
		t.Helper()
		m := mark{Block: "a1.b2", Last: "a1.b2", From: from, To: to,
			Text: string(utf16.Decode(text[from:to]))}
		if letters(text[from:to]) == "" ||
			strings.ContainsRune(m.Text, utf8.RuneError) {
			return // no words, or half a sign
		}
		f.place(&m)
		got, want := words(m.From, m.To), words(a, z)
		same := got == want
		// «1» in «311»: the log can't tell which of the two it was.
		same = same || m.Text == "1" && got[1] == want[1]-1
		if m.Loose || m.Block != "a1.b2" || !same {
			t.Errorf("%q %d-%d: %+v, want %d-%d", m.Text, from, to,
				m, a, z)
		}
	}
	for from := range was {
		for to := from + 1; to <= len(was); to++ {
			a, z := from, to
			if a >= n {
				a++
			}
			if z > n {
				z++
			}
			check(was, from, to, a, z)
		}
	}
	for from := range now {
		for to := from + 1; to <= len(now); to++ {
			check(now, from, to, from, to)
		}
	}
	// from the block before, and into the one after
	for _, c := range []struct {
		m        mark
		from, to int
	}{
		{mark{Block: "a1.b1", From: 5, Last: "a1.b2", To: n + 4,
			Text: "vatnet.\nFisk 😀 i vatnetSlag"}, 5, n + 5},
		{mark{Block: "a1.b2", From: len(was) - 6, Last: "a1.b3",
			To: 5, Text: "311\t\nEtter"}, len(now) - 5, 5},
	} {
		if f.place(&c.m); c.m.Loose || c.m.From != c.from ||
			c.m.To != c.to {
			t.Errorf("%+v, want %d-%d", c.m, c.from, c.to)
		}
	}
}

func TestCutOut(t *testing.T) {
	for _, c := range []struct {
		text, form    string
		from          int
		before, after string
	}{
		{"søv og søv", "søv", 7, "søv og ", ""},
		{"😀 ja, ja", "ja", 7, "😀 ja, ", ""},
		{"søv og", "og", 90, "søv ", ""},
		{"søv", "og", 0, "", ""},
	} {
		b, a := cutOut(c.text, c.form, c.from)
		if b != c.before || a != c.after {
			t.Errorf("%+v: %q %q", c, b, a)
		}
	}
}

func TestMarksOnThePage(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	const set = `"type":"mark.set","book":"grammatik","part":"a1",` +
		`"block":"a1.b1","from":0,"to":4,"text":"borte no","n":2,`
	x.want(x.do("POST", "/api/v1/log", owner, events(
		line("w-1a", 1, set+`"mark":"m-1"`),
		line("w-1a", 2, `"type":"note.set","mark":"m-1",`+
			`"text":"ei note"`),
		line("w-1a", 3, `"type":"card.add",`+
			`"card":"passage:grammatik:m-1","kind":"passage",`+
			`"book":"grammatik","mark":"m-1",`+
			`"form":"borte no","text":"Dei er borte no.","n":7,`+
			`"answer":"yes"`),
		line("w-1a", 4, strings.Replace(set, "borte no", "Hest", 1)+
			`"mark":"m-2"`),
		line("w-1a", 5, newCard))), 200)

	var l marklist
	w := x.do("GET", "/marks/grammatik", owner, "")
	if err := json.Unmarshal(w.Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	if len(l.Marks) != 2 || len(l.Parts) == 0 {
		t.Fatalf("%+v", l)
	}
	// both are loose: there is no text in this grammar
	if m := l.Marks[0]; m.Id != "m-1" || !m.Card || !m.Loose || m.N != 2 ||
		m.Note != "ei note" || m.Last != "a1.b1" {
		t.Errorf("%+v", m)
	}
	if m := l.Marks[1]; m.Id != "m-2" || !m.Card {
		t.Errorf("the word has a card already: %+v", m)
	}
	// the word card is older than the mark, and the page is told so
	made, ok := l.Cards["word:grammatik:hest"]
	if len(l.Cards) != 1 || !ok || made != "" {
		t.Errorf("cards %v", l.Cards)
	}

	w = x.do("GET", "/marks/grammatik", friend, "")
	if strings.Contains(w.Body.String(), "m-1") {
		t.Error("the friend sees the owner's marks")
	}
	x.want(x.do("GET", "/marks/eiga", friend, ""), 404)
	x.want(x.do("GET", "/marks/grammatik", "", ""), 401)

	x.want(x.do("POST", "/api/v1/log", owner, events(line("w-1a", 6,
		`"type":"card.add","card":"passage:grammatik:m-9",`+
			`"kind":"passage","book":"grammatik","mark":"m-1",`+
			`"form":"a","text":"a b","answer":"yes"`))), 400)
}

// The page's own bookkeeping: K and Z never take a card the reader did
// not see.
func TestMarkBook(t *testing.T) { runNode(t, "testdata/marks_test.mjs") }

func runNode(t *testing.T, file string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node to run the page's code in")
	}
	out, err := exec.Command(node, file).CombinedOutput()
	if err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}

func TestPassageQuestion(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	x.want(x.do("POST", "/api/v1/log", owner, events(
		line("w-1a", 1, `"type":"mark.set","mark":"m-1","book":"eiga",`+
			`"block":"a1.b1","to":10,"text":"Katten søv"`),
		line("w-1a", 2, `"type":"note.set","mark":"m-1",`+
			`"text":"han <trøytte>"`),
		line("w-1a", 3, `"type":"card.add","card":"passage:eiga:m-1",`+
			`"kind":"passage","book":"eiga","mark":"m-1",`+
			`"form":"Katten søv","text":"Ho ser. Katten søv no.",`+
			`"n":8,"answer":"yes"`))), 200)
	s := x.do("GET", "/kort/neste", owner, "").Body.String()
	for _, want := range []string{`data-id="passage:eiga:m-1"`,
		`>Ho ser. <span class="hol" data-ord="Katten søv"></span> no.<`,
		"han &lt;trøytte&gt;", `data-val="yes"`, `data-val="no"`,
		"data-untimed"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %s in %s", want, s)
		}
	}
	c := Kort{Slag: drill.Passage, Bok: "finst-ikkje", Ord: "a",
		Tekst: "a b"}
	sp := x.b.spursmaal(c, rand.New(rand.NewSource(1)))
	if !sp.Passage || sp.Etter != " b" {
		t.Errorf("%+v", sp)
	}
}

// corrected er ordi merket stend paa naar a i boki er vorte til b; tomt
// naar det ikkje stend nokon stad. Dømi er dei same som paa telefonen.
func corrected(t *testing.T, was, words, a, b string) string {
	t.Helper()
	now := strings.Replace(was, a, b, 1)
	if now == was {
		t.Fatalf("%q is not in the text", a)
	}
	unit := func(s string) int { return len(utf16.Encode([]rune(s))) }
	before, _, _ := strings.Cut(was, words)
	f := finder{&bok.Bok{Delar: []bok.Del{{Id: "a1",
		Blokker: []*bok.Blokk{para("a1.b1", now)}}}},
		map[int][]column{}}
	m := mark{Block: "a1.b1", From: unit(before), Last: "a1.b1",
		To: unit(before + words), Text: words}
	if f.place(&m); m.Loose {
		return ""
	}
	if m.Text != words {
		t.Errorf("the words in the log became %q", m.Text)
	}
	return string(utf16.Decode(
		utf16.Encode([]rune(now))[m.From:m.To]))
}

func TestMarkStaysWhenTheBookIsCorrected(t *testing.T) {
	const text = "Han gjekk ned til vatnet, og der stod bror hans " +
		"og venta på båten."
	const twice = "Bror min gjekk heim den kvelden, og bror min song."
	const mark = "der stod bror hans"
	for _, c := range []struct{ was, words, a, b, want string }{
		// something before it
		{text, mark, "gjekk", "gjeekk", mark},
		{text, mark, "gjekk", "gjek", mark},
		{text, mark, "ned", "ned,", mark},
		{text, mark, "vatnet, ", "vatnet ", mark},
		{text, mark, "gjekk", "gjekk 😀", mark},
		{text, "til vatnet,", "gjekk", "gjeekk", "til vatnet,"},
		{text, "til vatnet,", "gjekk", "gjek", "til vatnet,"},
		// the words themselves
		{text, mark, "bror", "brør", "der stod brør hans"},
		{text, mark, "stod", "stood", "der stood bror hans"},
		{text, mark, "bror", "bor", "der stod bor hans"},
		{text, mark, "hans", "han", "der stod bror han"},
		{text, mark, "der", "dær", "dær stod bror hans"},
		{text, mark, "stod", "stod,", "der stod, bror hans"},
		{text, mark, "der stod", "derstod", "derstod bror hans"},
		{text, "til vatnet,", "vatnet", "vatnit", "til vatnit,"},
		{text, "båten.", "båten", "båtin", "båtin."},
		// two letters in five are too many
		{text, "båten.", "båten", "baaten", ""},
		// one word
		{text, "vatnet", "vatnet", "vatnit", "vatnit"},
		{text, "venta", "venta", "vente", "vente"},
		{text, "bror", "bror", "ror", "ror"},
		{text, "på", "på", "pa", "pa"},
		{text, "på", "på", "paa", "paa"},
		// the same words farther down
		{twice, "Bror min", "Bror", "Brór", "Brór min"},
		{twice, "Bror min", "Bror min gjekk", "Eg fylgde", "bror min"},
		// other words
		{text, mark, mark, "ingen kom den dagen", ""},
		{text, mark, mark + " ", "", ""},
	} {
		got := corrected(t, c.was, c.words, c.a, c.b)
		if got != c.want {
			t.Errorf("%q, %q to %q: %q, want %q", c.words, c.a, c.b,
				got, c.want)
		}
	}
}

// Bokmerki kjem i den rekkja dei stend, og fylgjer lina naar boki er retta.
func TestBookmarks(t *testing.T) {
	x := newRig(t)
	x.b.modell = modellar{"eiga": &bok.Bok{Id: "eiga", Maal: "nn",
		Delar: []bok.Del{{Id: "a1", Tittel: "Ein", Blokker: []*bok.Blokk{
			para("a1.b1", "Eit nytt ord fyrst. Katten søv no."),
			para("a1.b2", "Hunden ventar paa trappa."),
			{Slag: bok.Figure, Id: "a1.b3"}}}}}}
	owner := x.in(ownerID, "Eigar", true)
	set := func(seq int, block string, from int, text string) string {
		return line("w-1a", seq, fmt.Sprintf(`"type":"bookmark.set",`+
			`"book":"eiga","part":"a1","block":%q,"from":%d,"text":%q`,
			block, from, text))
	}
	x.want(x.do("POST", "/api/v1/log", owner, events(
		set(1, "a1.b3", 0, ""),
		set(2, "a1.b2", 0, "Hunden ventar"),
		set(3, "a1.b1", 0, "Katten søv no."),
		set(4, "a1.b2", 7, "Rein ute av boki"),
		set(5, "a1.b2", 14, "paa trappa."),
		line("w-1a", 6, `"type":"bookmark.delete","book":"eiga",`+
			`"block":"a1.b2","from":14`))), 200)

	var l marklist
	w := x.do("GET", "/marks/eiga", owner, "")
	if err := json.Unmarshal(w.Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	if len(l.Marks) != 0 || len(l.Bookmarks) != 4 {
		t.Fatalf("%+v", l)
	}
	b := l.Bookmarks
	if b[0].Block != "a1.b1" || b[0].From != 0 || b[0].Offset != 20 ||
		b[0].Id != "bookmark:eiga:a1.b1:0" || b[0].Loose {
		t.Errorf("moved with its line: %+v", b[0])
	}
	if b[1].Text != "Hunden ventar" || b[1].Loose || b[1].Share <= 0 ||
		b[1].Share >= 1 {
		t.Errorf("%+v", b[1])
	}
	if !b[2].Loose {
		t.Errorf("the words are gone: %+v", b[2])
	}
	if b[3].Here != "a1.b3" || b[3].Loose {
		t.Errorf("a picture: %+v", b[3])
	}

	s := x.do("GET", "/marks", owner, "").Body.String()
	for _, want := range []string{`aria-label="Bokmerke"`,
		`data-id="bookmark:eiga:a1.b1:0"`, "Hunden ventar</span>"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in %s", want, s)
		}
	}
	if s := x.do("GET", "/", owner, "").Body.String(); !strings.Contains(s,
		`href="/bibliotek/marks"`) {
		t.Error("no way to the bookmarks")
	}
}
