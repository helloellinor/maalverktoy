package article

import (
	"strings"
	"testing"
)

// What pdftohtml makes of a page with a heading, italics, a link and an
// indented paragraph. Invented text; no poppler is needed here.
const pdfXML = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE pdf2xml SYSTEM "pdf2xml.dtd">
<pdf2xml producer="poppler" version="24.0.0">
<page number="1" top="0" left="0" height="1000" width="800">
<fontspec id="0" size="20" family="F" color="#000000"/>
<text top="20" left="30" width="300" height="10" font="1">Tea</text>
<text top="100" left="60" width="200" height="40" font="2">Tea</text>
<text top="180" left="60" width="250" height="20" font="0">Pour it </text>
<text top="180" left="310" width="90" height="20" font="3"><i>slowly</i></text>
<text top="181" left="407" width="200" height="20" font="0">&amp; wait –</text>
<text top="210" left="60" width="500" height="20" font="0">then
 see <a href="https://teapot.example/b">the other pot</a>.</text>
<text top="240" left="90" width="500" height="20" font="0">Indented.</text>
<text top="300" left="60" width="180" height="28" font="4">The lid</text>
<text top="350" left="60" width="500" height="20" font="0">It fits.</text>
</page></pdf2xml>`

func TestReadPDF(t *testing.T) {
	p, err := ReadPDF(strings.NewReader(pdfXML), "Tea")
	if err != nil {
		t.Fatal(err)
	}
	const want = `<p>Pour it <i>slowly</i> &amp; wait –
then
 see <a href="https://teapot.example/b">the other pot</a>.</p>
<p>Indented.</p>
<h2>The lid</h2>
<p>It fits.</p>
`
	if p.body != want || p.URL != "" {
		t.Errorf("%q\n%s", p.URL, p.body)
	}
	page := p.Page(`Tea "&" <b>`, `A "B"`)
	if !strings.Contains(page, `content="A &#34;B&#34;"`) ||
		!strings.Contains(page, "&lt;b&gt;</h1>") {
		t.Error(page)
	}
	if _, err := ReadPDF(strings.NewReader("no"), ""); err == nil {
		t.Error("took what is no XML")
	}
}
