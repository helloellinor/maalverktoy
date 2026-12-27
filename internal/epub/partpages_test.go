package epub

import (
	"strings"
	"testing"
)

// partList er bolken til kvart kapittel; ei bolkside hev ei stjerna.
func partList(b *Bok) string {
	var ut []string
	for _, k := range b.Kapittel {
		s := k.Bolk
		if k.PartPage {
			s = "*" + s
		}
		ut = append(ut, s)
	}
	return strings.Join(ut, "|")
}

func page(name, body string) [2]string {
	return [2]string{name + ".xhtml", body}
}

func row(name, title string, under ...string) string {
	return `<navPoint><navLabel><text>` + title + `</text></navLabel>` +
		`<content src="` + name + `.xhtml"/>` + strings.Join(under, "") +
		`</navPoint>`
}

func TestPartPages(t *testing.T) {
	head := func(s string) string {
		return `<h1 class="num pagebreak">` + s + `</h1>`
	}
	ncx := [2]string{"toc.ncx", "<ncx><navMap>" + row("a", "Fjøset",
		row("b", "[ I ]", row("c", "1"), row("d", "2")),
		row("e", "[ II ]"), row("g", "Takk")) + "</navMap></ncx>"}
	files := [][2]string{page("a", "<p>Fjøset. Ei soge.</p>"),
		page("b", head("[ I ]")+"<h1>Kua</h1>"),
		page("c", head("1")+"<p>Kua rauta.</p>"),
		page("d", head("2")+"<p>Ho rauta att.</p>"),
		page("e", head("[ II ]")+"<h1>Oksen</h1>"),
		page("f", "<p>Oksen tagde.</p>"), // ikkje i innhaldslista
		page("g", head("Takk")+"<p>Takk til kua.</p>")}
	b := oppdikta(t, "", append(files, ncx)...)
	want := "|*I. Kua|I. Kua|I. Kua|*II. Oksen|II. Oksen|"
	if got := partList(b); got != want {
		t.Errorf("fekk %s, venta %s", got, want)
	}
	if got := text(b.Kapittel[2].Blokker[0]); got != "1" {
		t.Errorf("nummeret paa kapitlet er burte: %q", got)
	}

	for _, v := range []struct{ name, first, second, want string }{
		{"ein bolk aaleine", head("[ I ]"), "<p>Kua rauta.</p>",
			"|||||"},
		{"tekst paa sida", head("I") + "<p>Kua rauta.</p>",
			head("II") + "<p>Oksen tagde.</p>", "|||||"},
		{"tal", head("12"), head("13"), "|||||"},
		{"ord", head("Del 1"), head("DEL 2") + "<h2>OKSEN</h2>",
			"|*Del 1|Del 1|*Del 2: Oksen|Del 2: Oksen|"},
	} {
		b := oppdikta(t, "", page("a", "<p>Ei soge.</p>"),
			page("b", v.first), page("c", "<p>Ho rauta.</p>"),
			page("e", v.second), page("f", "<p>Han tagde.</p>"),
			page("g", "<h1>Takk</h1><p>Takk til kua.</p>"),
			[2]string{"toc.ncx", "<ncx><navMap>" + row("b", "1. bolk") +
				row("e", "Del 2: Oksen") + row("g", "Takk") +
				"</navMap></ncx>"})
		if got := partList(b); got != v.want {
			t.Errorf("%s: fekk %s, venta %s", v.name, got, v.want)
		}
	}
}

func TestPrintedPageMark(t *testing.T) {
	b := oppdikta(t, "", page("a", `<h1 class="pagebreak">1</h1>`+
		`<p>Kua <span class="pagebreak">17</span>rauta.</p>`))
	if got := b.Kapittel[0].Tekst; got != "1\nKua rauta." {
		t.Errorf("fekk %q", got)
	}
}
