package pair

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"aasen/internal/bok"
)

// The text is invented. Each line is a paragraph, «#» a heading.
const nb = `# Skiltet
Jeg har ventet på bussen siden klokken 9. Skiltet virker sikkert.
Nå er klokken 11.
Jeg har med meg en brødrister.
Den er til tante Gudrun.
Hun har ikke bedt om den.
En mann med hund setter seg. Han spør om brødristeren er til salgs.
Jeg sier nei, og hunden ser lettet ut.
# Bussen
Så kommer bussen. Den er grønn, og på skiltet står det 47.
Mannen heter Oskar. Han sier at folk burde vinke mer til busser.
Sjåføren heter Tormod, og Tormod har kjørt buss i 23 år.
Oskar gir hunden en kjeks.
Jeg vinker med brødristeren.`

const en = `# The Sign
I have waited for the bus since 9 o'clock. The sign seems certain.
Now it is 11. I have a toaster with me. It is for aunt Gudrun. She has not asked for it.
A man with a dog sits down. He asks if the toaster is for sale.
I say no, and the dog looks relieved.
# The Bus
Then the bus comes. It is green, and the sign says 47.
The man is called Oskar. He says people should wave at buses more.
The driver is called Tormod, and Tormod has driven a bus for 23 years.
Oskar gives the dog a biscuit.
I wave the toaster.`

func book(text string) *bok.Bok {
	b := &bok.Bok{Delar: []bok.Del{{Id: "a1", Slag: "title",
		Blokker: []*bok.Blokk{{Id: "a1.b1", Slag: bok.Avsnitt,
			Bitar: []bok.Bit{{T: "Forfattar 1999"}}}}}}}
	for _, t := range strings.Split(text, "\n") {
		slag := bok.Avsnitt
		if h, ok := strings.CutPrefix(t, "# "); ok {
			t, slag = h, bok.Yverskrift
			b.Delar = append(b.Delar, bok.Del{
				Id: fmt.Sprintf("a%d", len(b.Delar)+1)})
		}
		d := &b.Delar[len(b.Delar)-1]
		d.Blokker = append(d.Blokker, &bok.Blokk{Slag: slag,
			Id:    fmt.Sprintf("%s.b%d", d.Id, len(d.Blokker)+1),
			Bitar: []bok.Bit{{T: t}}})
	}
	return b
}

func show(rows []Row) string {
	var all []string
	for _, r := range rows {
		all = append(all, strings.Join(r.A, "+")+"="+
			strings.Join(r.B, "+"))
	}
	return strings.Join(all, " ")
}

func TestBooks(t *testing.T) {
	rows := Books(book(nb), book(en))
	want := "a2.b1=a2.b1 a2.b2=a2.b2 a2.b3+a2.b4+a2.b5+a2.b6=a2.b3 " +
		"a2.b7=a2.b4 a2.b8=a2.b5 a3.b1=a3.b1 a3.b2=a3.b2 " +
		"a3.b3=a3.b3 a3.b4=a3.b4 a3.b5=a3.b5 a3.b6=a3.b6"
	if got := show(rows); got != want {
		t.Fatalf("\n%s\n%s", got, want)
	}
	// Each of the four short paragraphs is level with its own sentence.
	text := strings.Split(en, "\n")[2]
	steps := rows[2].Steps
	if len(steps) != 3 {
		t.Fatalf("%v", steps)
	}
	for i, s := range steps {
		at := strings.Index(text, []string{"I have", "It is for",
			"She"}[i])
		if s != (Step{i + 1, 0, 0, at}) {
			t.Errorf("%v, want the sentence at %d", s, at)
		}
	}
	back := Books(book(en), book(nb))
	if !reflect.DeepEqual(Swap(back), rows) {
		t.Errorf("from the other side: %s", show(Swap(back)))
	}
}

// A paragraph that one edition lacks stands alone or joins a neighbour,
// and those after it keep their partners.
func TestMissing(t *testing.T) {
	line := strings.Split(en, "\n")
	short := strings.Join(append(line[:8:8], line[9:]...), "\n")
	got := show(Books(book(nb), book(short)))
	if !strings.HasSuffix(got, " a3.b5=a3.b4 a3.b6=a3.b5") {
		t.Error(got)
	}
}

// A paragraph without a word in it is in a row like any other: a reader
// that sets the rows must not lose it or move it.
func TestNoWords(t *testing.T) {
	x, y := strings.Split(nb, "\n"), strings.Split(en, "\n")
	x = append(x[:8:8], append([]string{"…"}, x[8:]...)...)
	y = append(y[:5:5], append([]string{"…"}, y[5:]...)...)
	got := show(Books(book(strings.Join(x, "\n")),
		book(strings.Join(y, "\n"))))
	if !strings.Contains(got, " a2.b9=a2.b6 a3.b1=a3.b1 ") {
		t.Error(got)
	}
}

// Offsets are in UTF-16 units, so a letter outside the BMP counts twice.
func TestOffsets(t *testing.T) {
	u := read(book("# X\n𝄞 går. Så kom han."))[0][1:]
	vocab(u)
	s := sentences(u)
	if len(s) != 2 || s[1].at != 8 {
		t.Errorf("%+v", s)
	}
}

// An edition with much that the other lacks is not the same book: then
// there are no pairs. The same goes for an empty one.
func TestOtherBook(t *testing.T) {
	more := en
	for i := range 6 {
		more += fmt.Sprintf("\n# Garden %d", i) +
			strings.Repeat("\nThe cows went home over the hill.", 40)
	}
	if rows := Books(book(nb), book(more)); rows != nil {
		t.Error(show(rows))
	}
	if rows := Books(book(nb), &bok.Bok{}); rows != nil {
		t.Error(show(rows))
	}
}

func TestUnmixed(t *testing.T) {
	for _, c := range []struct {
		in, want []Step
		a, b     int
	}{
		{[]Step{{1, 0, 0, 5}, {2, 0, 0, 9}},
			[]Step{{1, 0, 0, 5}, {2, 0, 0, 9}}, 3, 1},
		// b0 and half of b1 would share the first step
		{[]Step{{1, 0, 1, 5}}, []Step{}, 2, 2},
		// the rest of b0 and b1 would share the last
		{[]Step{{1, 0, 0, 5}}, []Step{}, 2, 2},
		{[]Step{{1, 0, 0, 5}, {2, 0, 1, 0}},
			[]Step{{1, 0, 0, 5}, {2, 0, 1, 0}}, 3, 2},
	} {
		if got := unmixed(c.in, c.a, c.b); !reflect.DeepEqual(got,
			c.want) {
			t.Errorf("%v, want %v", got, c.want)
		}
	}
}
