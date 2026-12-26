package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Invented text, as Safari prints it: a title, two pages, and the date
// and address around them. A text with y from the foot of the page.
type printed struct {
	x, y, size int
	text       string
}

var kettlePages = [][]printed{{
	{30, 820, 8, "24/12/2026, 07:15 The Kettle"},
	{30, 15, 8, "https://teapot.example/kettle Page 1 of 2"},
	{45, 760, 30, "The Kettle"},
	{45, 700, 16, "The kettle was roiling when the houses in the old"},
	{45, 677, 16, "street woke, and nobody could say who had put the so-"},
	{45, 654, 16, "called neighbourly kettle on the stove."},
	{45, 610, 16, "It had been warm for as long as they could remem-"},
	{45, 587, 16, "ber, and they remember a great deal more than most"},
}, {
	{30, 820, 8, "24/12/2026, 07:15 The Kettle"},
	{30, 15, 8, "https://teapot.example/kettle Page 2 of 2"},
	{45, 760, 16, "neighbours do, at least before noon."},
	{45, 716, 16, "When the lid came off they found a letter, and it said"},
	{45, 693, 16, "that the tea was for everyone."},
}}

// writePDF makes the smallest PDF that holds the pages.
func writePDF(t *testing.T, pages [][]printed) string {
	t.Helper()
	var kids string
	objects := []string{"<</Type/Catalog/Pages 2 0 R>>", "",
		"<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>",
		"<</Title(The Kettle)/Author(Ada Example)>>"}
	for _, page := range pages {
		var s strings.Builder
		for _, p := range page {
			fmt.Fprintf(&s, "BT /F1 %d Tf %d %d Td (%s) Tj ET\n",
				p.size, p.x, p.y, p.text)
		}
		n := len(objects) + 1
		kids += fmt.Sprintf("%d 0 R ", n)
		objects = append(objects, fmt.Sprintf("<</Type/Page"+
			"/Parent 2 0 R/MediaBox[0 0 595 842]/Contents %d 0 R"+
			"/Resources<</Font<</F1 3 0 R>>>>>>", n+1),
			fmt.Sprintf("<</Length %d>>stream\n%sendstream",
				s.Len(), s.String()))
	}
	objects[1] = fmt.Sprintf("<</Type/Pages/Count %d/Kids[%s]>>",
		len(pages), kids)
	out, table := "%PDF-1.4\n", ""
	for i, o := range objects {
		table += fmt.Sprintf("%010d 00000 n \n", len(out))
		out += fmt.Sprintf("%d 0 obj%s endobj\n", i+1, o)
	}
	out += fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n%s"+
		"trailer<</Size %d/Root 1 0 R/Info 4 0 R>>\n"+
		"startxref\n%d\n%%%%EOF\n", len(objects)+1, table,
		len(objects)+1, len(out))
	path := filepath.Join(t.TempDir(), "kettle.pdf")
	if err := os.WriteFile(path, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSavePDF(t *testing.T) {
	for _, tool := range []string{"pdftohtml", "pdfinfo"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("needs poppler")
		}
	}
	file, to := writePDF(t, kettlePages), t.TempDir()
	e, isNew, err := save(to, file, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !isNew || e.Title() != "The Kettle" ||
		e.Byline() != "Ada Example" || e.Site != "teapot.example" ||
		e.URL() != "https://teapot.example/kettle" ||
		e.Lang() != "en" || e.Partial() {
		t.Errorf("%q %q %q %q %q %q", e.Title(), e.Byline(), e.Site,
			e.URL(), e.Lang(), e.Extent())
	}
	const want = `The kettle was roiling when the houses in the old ` +
		`street woke, and nobody could say who had put the ` +
		`so-called neighbourly kettle on the stove.
It had been warm for as long as they could remember, and they ` +
		`remember a great deal more than most neighbours do, at ` +
		`least before noon.
When the lid came off they found a letter, and it said that the ` +
		`tea was for everyone.`
	if got := strings.TrimSpace(e.Text()); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if _, isNew, err := save(to, file, "", "", ""); isNew ||
		err != nil {
		t.Errorf("again: %v %v", isNew, err)
	}
	e, _, err = save(to, file, "https://teapot.example/2", "Tea",
		"Eva Example")
	if err != nil || e.Title() != "Tea" ||
		e.Byline() != "Eva Example" {
		t.Errorf("with flags: %v %+v", err, e)
	}
}

func TestNoAddress(t *testing.T) {
	if _, err := exec.LookPath("pdftohtml"); err != nil {
		t.Skip("needs poppler")
	}
	file := writePDF(t, [][]printed{kettlePages[1][2:]})
	if _, _, err := save(t.TempDir(), file, "", "", ""); err == nil ||
		!strings.Contains(err.Error(), "-url") {
		t.Errorf("%v", err)
	}
}
