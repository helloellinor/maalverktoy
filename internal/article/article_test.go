package article

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"aasen/internal/bok"
)

// Every text here is made up. No article goes into git.

func parse(t *testing.T, s string) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

var here, _ = url.Parse("https://avisa.example/sak/1")

var short = strings.NewReplacer("\n", "|", "\t", ";")

// shape writes blocks short: kind, mark, and the lines with | between.
func shape(blocks []*bok.Blokk) string {
	var out []string
	for _, b := range blocks {
		kind := b.Slag
		if b.Inn {
			kind = "quote"
		}
		t := short.Replace(b.Tekst())
		words := strings.Fields(kind + " " + b.Nr + " " + t)
		out = append(out, strings.Join(words, " "))
	}
	return strings.Join(out, "\n")
}

func TestBlocks(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"br", `<p>ein<br>to</p><p>tri<br><br>fire</p>`,
			"para ein|to\npara tri\npara fire"},
		{"loose text", `<div>laus <em>tekst</em></div>etter`,
			"para laus tekst\npara etter"},
		{"heading", `<h2>Ei<br>sak</h2><h4>Under</h4>`,
			"heading Ei sak\nheading Under"},
		{"quote", `<blockquote><p>a</p><p>b</p></blockquote><p>c</p>`,
			"quote a\nquote b\npara c"},
		{"list", `<ul><li>a<ul><li>b</li></ul></li><li>c</li></ul>`,
			"para • a\npara • b\npara • c"},
		{"numbers", `<ol start="3"><li><p>a</p><p>b</p></li><li>` +
			`</li><li>c</li></ol>d`,
			"para 3. a\npara b\npara 5. c\npara d"},
		{"breaks", `<p>a</p><p>* * *</p><p>b</p>`,
			"para a\nbreak\npara b"},
		{"table", `<table><tr><td>a</td><td>1</td></tr>` +
			`<tr><td>b</td><td>2</td></tr></table>`,
			"table a;1;|b;2;|"},
		{"one column", `<table><tr><td>a</td></tr></table>`,
			"para a"},
		{"picture in a para", `<p><img src="/x.jpg">etter</p>`,
			"figure\npara etter"},
		{"logo", `<img src="/avisa-logo-1.png"><p>a</p>`, "para a"},
		{"caption", `<figure><img src="x.jpg"><figcaption>Ein ` +
			`<b>båt</b></figcaption></figure>`, "figure Ein båt"},
		{"hidden", `<p>or&shy;d  og&nbsp;rom</p><script>x</script>`,
			"para ord og rom"},
	} {
		got := shape(toBlocks(parse(t, c.in), here))
		if got != c.want {
			t.Errorf("%s:\n%s\nwant\n%s", c.name, got, c.want)
		}
	}
}

func TestRuns(t *testing.T) {
	b := toBlocks(parse(t, `<p>Sjå <a href="/b">den <em>raude</em>`+
		`</a> <a href="javascript:x()">døra</a>.</p>`), here)
	want := []bok.Bit{{T: "Sjå "},
		{T: "den ", Href: "https://avisa.example/b"},
		{T: "raude", Kursiv: true, Href: "https://avisa.example/b"},
		{T: " døra."}}
	got := fmt.Sprint(b[0].Bitar)
	if got != fmt.Sprint(want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func TestBestSource(t *testing.T) {
	for srcset, want := range map[string]string{
		"a,1.jpg 400w, b,1.jpg 1700w, c.jpg 3000w": "/sak/b,1.jpg",
		"c.jpg 3000w, b.jpg 1700w":                 "/sak/b.jpg",
		"a.jpg 400w, b.jpg 900w":                   "/sak/b.jpg",
		"":                                         "/sak/s.jpg",
	} {
		doc := parse(t, `<img src="s.jpg" srcset="`+srcset+`">`)
		got := bestSource(findAll(doc, atom.Img)[0], here)
		if got != "https://avisa.example"+want {
			t.Errorf("%q: %s", srcset, got)
		}
	}
}

// prose gives n made-up words in sentences, in Nynorsk.
func prose(n int) string {
	line := "Ho gjekk ikkje heim, men eg veit ikkje kva ho gjorde. "
	per := len(strings.Fields(line)) * 5
	para := "<p>" + strings.Repeat(line, 5) + "</p>"
	return strings.Repeat(para, n/per+1)
}

func page(head, body string) string {
	return `<html lang="no"><head><title>Ei sak - Avisa</title>` +
		`<meta property="og:site_name" content="Avisa">` + head +
		`</head><body><header><p>Avisa for alle</p></header><main>` +
		`<article><h1>Ei sak</h1>` + body + `</article></main>` +
		`<footer>Avisa AS</footer></body></html>`
}

func ld(fields string) string {
	return `<script type="application/ld+json">{"@type":` +
		`"NewsArticle","headline":"Ei sak",` + fields + `}</script>`
}

func readTest(t *testing.T, head, body string, in bool) *draft {
	t.Helper()
	d, err := read(parse(t, page(head, body)), here, in)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestExtent(t *testing.T) {
	const locked = `"isAccessibleForFree":false`
	const part = `,"hasPart":{"isAccessibleForFree":"False",` +
		`"cssSelector":".pay"}`
	const login = `<p>Logg inn for å lese resten av denne saka.</p>`
	const offer = `<p>Bli abonnent, du òg, og støtt avisa.</p>`
	const script = `<script>var a={"wordCount": "2000"}</script>`
	paid := `<div class="pay">` + prose(500) + `</div>`
	for _, c := range []struct {
		name, head, body string
		loggedIn         bool
		want             string
	}{
		{"free", "", prose(500), false, Whole},
		{"stated and whole", ld(`"wordCount":500`), prose(500),
			false, Whole},
		{"stated and cut", ld(`"wordCount":2000`), prose(300),
			false, Opening},
		{"stated in a script", script, prose(300), false, Opening},
		{"stated nonsense", ld(`"wordCount":9`), prose(500), false,
			Whole},
		{"locked, no length", ld(locked), prose(300), false, Opening},
		{"locked, logged in", ld(locked), prose(300), true, Unsure},
		{"locked, whole by length", ld(locked + `,"wordCount":500`),
			prose(500), true, Whole},
		{"locked, nearly whole", ld(locked + `,"wordCount":640`),
			prose(540), false, Unsure},
		{"locked part is there", ld(locked + part), paid, true,
			Whole},
		{"notice", "", prose(200) + login, false, Opening},
		{"offer under a long one", "", prose(900) + offer, false,
			Whole},
	} {
		d := readTest(t, c.head, c.body, c.loggedIn)
		if got := first(d.book.Extent, Whole); got != c.want {
			t.Errorf("%s: %s, want %s (%d of %d words)", c.name,
				got, c.want, d.meta.Words, d.meta.Stated)
		}
	}
}

func TestByline(t *testing.T) {
	const two = `<meta property="article:author" ` +
		`content="Kari Vik / Journalist">` +
		`<meta property="article:author" content="Ola Li">`
	for _, c := range []struct{ name, head, body, want string }{
		{"metadata", `<meta name="author" content="Kari Vik">`,
			"", "Kari Vik"},
		{"two, with titles", two, "", "Kari Vik og Ola Li"},
		{"the paper is no author",
			`<meta name="author" content="Avisa">`, "", ""},
		{"capitals in the text", "", `<p>KARI NORD-VIK</p>`,
			"Kari Nord-Vik"},
		{"by", "", `<p>Av Kari Vik</p>`, "Kari Vik"},
		{"over the date", "", `<p>Kari Vik og Ola Li<br>` +
			`Publisert 20.12.2026</p>`, "Kari Vik og Ola Li"},
		{"nobody", "", `<p>Av og til regnar det.</p>`, ""},
	} {
		d := readTest(t, c.head, c.body+prose(400), false)
		if got := d.book.Forf; got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSiteIsLeftOut(t *testing.T) {
	d := readTest(t, "", `<p>Fyrste avsnitt.</p>`+prose(400)+
		`<h4>Relaterte saker</h4><p><a href="/2">Ei anna sak</a></p>`+
		`<p>Publisert 1. des. kl. 12</p>`, false)
	got := textOf(d.blocks)
	for _, s := range []string{"Avisa for alle", "Relaterte",
		"Ei anna", "Publisert", "Avisa AS"} {
		if strings.Contains(got, s) {
			t.Errorf("%q came along", s)
		}
	}
	b, day := d.book, d.meta.Published
	if b.Tittel != "Ei sak" || day != "" || b.Maal != "nn" {
		t.Errorf("%q, published %q, %s", b.Tittel, day, b.Maal)
	}
}

func TestLanguage(t *testing.T) {
	nn := "Eg veit ikkje kva dei gjorde"
	nb := "Jeg vet ikke hva de gjorde"
	en := "The end of the road is with that house"
	for _, c := range [][3]string{
		{"no", nn, "nn"}, {"nb-NO", nn, "nn"}, {"nn_NO", nb, "nb"},
		{"en", en, "en"}, {"", en, "en"}, {"nb", en, "en"},
		{"sv-SE", "Jag vet", "sv"}, {"no", "", "nb"},
	} {
		if got := language(c[0], c[1]); got != c[2] {
			t.Errorf("%s %q: %s, want %s", c[0], c[1], got, c[2])
		}
	}
}
