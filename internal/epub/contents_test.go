package epub

import (
	"strings"
	"testing"

	"aasen/internal/bok"
)

func TestSetParts(t *testing.T) {
	b := oppdikta(t, "",
		[2]string{"a.xhtml", "<h1>Den gamle brua</h1><h2>1</h2>" +
			"<p>Det regnet.</p>"},
		[2]string{"b.xhtml", "<h2>2</h2><p>So kom sola.</p>"},
		[2]string{"c.xhtml", "<h1>Etterord</h1><p>Takk.</p>"})
	b.setParts([]contentsPart{{"Den gamle brua",
		[]string{"a.xhtml", "b.xhtml"}, []string{"1", "2"}},
		{"Eit anna namn", []string{"c.xhtml"}, []string{"1"}}},
		[]string{"a.xhtml", "b.xhtml", "c.xhtml"})
	got := ""
	for _, k := range b.Kapittel {
		got += k.Bolk + "|"
	}
	if want := "Den gamle brua|Den gamle brua||"; got != want {
		t.Errorf("fekk %s, venta %s", got, want)
	}
	if k := b.Kapittel[0]; k.Tittel != "1" || k.Blokker[0].Nivaa != 1 ||
		k.Blokker[1].Nivaa != 2 {
		t.Errorf("fyrste kapitlet: %q", k.Tittel)
	}
}

// navParts er bolkane i ei innhaldslista med desse radene.
func navParts(in string) []contentsPart {
	var p pakke
	p.Manifest = []element{{Href: "nav.xhtml", Eigen: "nav"}}
	return contentsParts(p, ".", func(string) ([]byte, error) {
		return []byte(`<html><body><nav epub:type="toc"><ol>` + in +
			"</ol></nav></body></html>"), nil
	})
}

func TestContentsParts(t *testing.T) {
	row := func(part, first, second string) string {
		return `<li><a href="` + part + `">Brua</a><ol><li><a href="` +
			first + `">1</a></li><li><a href="` + second +
			`">2</a></li></ol></li>`
	}
	got := navParts(row("a.xhtml#p", "a.xhtml#k", "b.xhtml"))
	if len(got) != 1 || got[0].title != "Brua" ||
		len(got[0].files) != 2 || got[0].names[1] != "2" {
		t.Errorf("fekk %+v", got)
	}
	// underkapittel i same fili, ein bolk med si eigi fil, og berre eitt
	// kapittel
	for _, in := range []string{row("a.xhtml", "a.xhtml#1", "a.xhtml#2"),
		row("p.xhtml", "a.xhtml", "b.xhtml"),
		`<li><a href="a.xhtml">Femte akt</a><ol><li><a href="a.xhtml#1">` +
			`1</a></li></ol></li>`} {
		if got := navParts(in); len(got) != 0 {
			t.Errorf("%s: fekk %+v", in, got)
		}
	}
}

// listed er eit kapittel i innhaldslista, i si eigi fil.
type listed struct{ part, name string }

// shownHeads set i hop ei bok der kvar bolk i innhaldslista hev eitt
// kapittel eller fleire, og gjev yverskriftene slik dei vert synte. Ein
// bolk hev ei stjerna.
func shownHeads(t *testing.T, chapters ...listed) string {
	t.Helper()
	var files [][2]string
	var names []string
	nav, last := "", ""
	for i, c := range chapters {
		f := string(rune('a'+i)) + ".xhtml"
		names = append(names, f)
		row := `<li><a href="` + f + `">` + c.name + "</a>"
		text := "<h2>" + c.name + "</h2><p>Kua rauta.</p>"
		switch {
		case c.part == "":
			nav += closeList(last) + row + "</li>"
		case c.part != last:
			nav += closeList(last) + `<li><a href="` + f + `">` +
				c.part + "</a><ol>" + row + "</li>"
			text = "<h1>" + c.part + "</h1>" + text
		default:
			nav += row + "</li>"
		}
		last = c.part
		files = append(files, [2]string{f, text})
	}
	b := oppdikta(t, "", files...)
	b.setParts(navParts(nav+closeList(last)), names)
	m := &bok.Bok{}
	var sections, got []string
	for _, k := range b.Kapittel {
		m.Delar = append(m.Delar, bok.Del{Blokker: k.Blokker})
		sections = append(sections, k.Bolk)
	}
	m.LabelHeadings(sections)
	for _, d := range m.Delar {
		for _, bl := range d.Blokker {
			if bl.Slag != bok.Yverskrift {
				continue
			}
			s := bl.Label
			if s == "" {
				s = text(bl)
			}
			if bl.Opening != nil && bl.Opening.Part {
				s = "*" + s
			}
			got = append(got, s)
		}
	}
	return strings.Join(got, "|")
}

func closeList(part string) string {
	if part == "" {
		return ""
	}
	return "</ol></li>"
}

// Eit kapittel med bolkar under seg er ikkje ein bolk av boki, um
// innhaldslista set det upp likt. Same regelen som telefonen hev.
func TestOnlyTrueParts(t *testing.T) {
	for _, v := range []struct {
		want string
		in   []listed
	}{
		// kapittel med underkapittel
		{"1. Jord|1.1 Leire|1.2 Sand|2. Vatn|2.1 Regn|2.2 Elv",
			[]listed{{"1. Jord", "1.1 Leire"}, {"1. Jord", "1.2 Sand"},
				{"2. Vatn", "2.1 Regn"}, {"2. Vatn", "2.2 Elv"}}},
		{"1. Jord|Leire|Sand|2. Vatn|Regn|Elv",
			[]listed{{"1. Jord", "Leire"}, {"1. Jord", "Sand"},
				{"2. Vatn", "Regn"}, {"2. Vatn", "Elv"}}},
		// berre éin med nummer
		{"I|1|Kapittel 2|Etterord",
			[]listed{{"I", "1"}, {"I", "2"}, {"", "Etterord"}}},
		// tvo eller fleire, med kapittel under
		{"*Del 1|Kapittel 1|Kapittel 2|*Del 2|Kapittel 3|Kapittel 4",
			[]listed{{"I", "1"}, {"I", "2"}, {"II", "3"}, {"II", "4"}}},
		{"*Del 1: Jord|Kapittel 1: Leire|Kapittel 2: Sand|" +
			"*Del 2: Vatn|Kapittel 1: Regn|Kapittel 2: Elv",
			[]listed{{"1. Jord", "1. Leire"}, {"1. Jord", "2. Sand"},
				{"2. Vatn", "1. Regn"}, {"2. Vatn", "2. Elv"}}},
		// boki segjer det sjølv, eller bolken hev eit namn
		{"*Del 1|Leire|Sand",
			[]listed{{"Fyrste del", "Leire"}, {"Fyrste del", "Sand"}}},
		{"*Part One|Leire|Sand",
			[]listed{{"Part One", "Leire"}, {"Part One", "Sand"}}},
		{"*Den gamle brua|Kapittel 1|Kapittel 2",
			[]listed{{"Den gamle brua", "1"}, {"Den gamle brua", "2"}}},
		// ingi bolkar i det heile
		{"Kapittel 1|Kapittel 2|3. Vår",
			[]listed{{"", "1"}, {"", "2"}, {"", "3. Vår"}}},
	} {
		if got := shownHeads(t, v.in...); got != v.want {
			t.Errorf("fekk  %s\nventa %s", got, v.want)
		}
	}
}
