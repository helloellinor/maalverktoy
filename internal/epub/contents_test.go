package epub

import "testing"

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

func TestContentsParts(t *testing.T) {
	nav := func(in string) []contentsPart {
		var p pakke
		p.Manifest = []element{{Href: "nav.xhtml", Eigen: "nav"}}
		return contentsParts(p, ".", func(string) ([]byte, error) {
			return []byte(`<html><body><nav epub:type="toc"><ol>` + in +
				"</ol></nav></body></html>"), nil
		})
	}
	row := func(part, first, second string) string {
		return `<li><a href="` + part + `">Brua</a><ol><li><a href="` +
			first + `">1</a></li><li><a href="` + second +
			`">2</a></li></ol></li>`
	}
	got := nav(row("a.xhtml#p", "a.xhtml#k", "b.xhtml"))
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
		if got := nav(in); len(got) != 0 {
			t.Errorf("%s: fekk %+v", in, got)
		}
	}
}
