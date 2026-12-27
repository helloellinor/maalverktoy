package epub

import (
	"strings"
	"testing"

	"golang.org/x/net/html/atom"
)

func TestSaysRights(t *testing.T) {
	const plain = `<body><p>Ein tekst um noko.</p></body>`
	for _, x := range []struct {
		file, title, body string
		want              bool
	}{
		{"a.xhtml", "Rettigheter", plain, true},
		{"a.xhtml", "Åndsverklovens bestemmelser", plain, true},
		{"a.xhtml", "Copyright Page", plain, true},
		{"a.xhtml", "Copyright © 1999 by Fonna …", plain, true},
		{"a.xhtml", "Uncopyright", plain, true},
		{"a.xhtml", "Kolofon.", plain, true},
		{"a.xhtml", "Copyright and the Barn", plain, false},
		{"a.xhtml", "Rettigheter i fjøset", plain, false},
		{"OEBPS/12_copyright1.xhtml", "", plain, true},
		{"OEBPS/kolofon.html", "", plain, true},
		{"OEBPS/bokbasen_rights.xhtml", "", plain, true},
		{"OEBPS/human-rights.xhtml", "", plain, false},
		{"OEBPS/fingerimprints.xhtml", "", plain, false},
		{"a.xhtml", "", `<body epub:type="frontmatter imprint">` +
			`<p>Fonna</p></body>`, true},
		{"a.xhtml", "", `<body><section epub:type="copyright-page">` +
			`<p>Fonna</p></section></body>`, true},
		// Berre ein liten lut av sida.
		{"a.xhtml", "", `<body><p>` + strings.Repeat("Snø. ", 40) +
			`</p><p epub:type="colophon">Fonna</p></body>`, false},
	} {
		rot, err := lesXhtml([]byte("<html>" + x.body + "</html>"))
		if err != nil {
			t.Fatal(err)
		}
		d := &dokument{namn: x.file, body: finn(rot, atom.Body)}
		if got := saysRights(d, x.title); got != x.want {
			t.Errorf("%s %q %s: %v", x.file, x.title, x.body, got)
		}
	}
}
