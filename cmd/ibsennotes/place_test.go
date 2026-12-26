package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aasen/internal/tei"
)

const his = `<text><front><anchor type="lemma" xml:id="koX_1"/>PERSONAR
</front><body><head>AKT</head><hisStage>Ei
<anchor type="lemma" xml:id="koX_2"/>stova.</hisStage>
<speaker>KARI</speaker><p><anchor type="lemma" xml:id="koX_3"/>Kua
er <note>ikkje med</note>langt <anchor type="page" xml:id="p"/>borte.
</p><p>Eit avsnitt som vantar hjaa oss.</p>
<p><anchor type="lemma" xml:id="koX_4"/>Hesten òg, segjer dei gamle
paa <anchor type="lemma" xml:id="koX_5"/>garden.</p></body></text>`

const ours = `<TEI><teiHeader/><text><body><div><head>AKT</head>
<stage>Ei stova.</stage><sp who="#A"><speaker>KARI</speaker>
<p>Kua er langt borte.</p><p>Hesten òg, segjer dei gamle paa garden.</p>
</sp></div></body></text></TEI>`

func page(lemma, text string) string {
	return `<div class="kommentarFelt"><div class="kommentarFeltHead">` +
		"Kommentar X</div>\n<div><span>" + lemma + "]</span></div>\n" +
		text + "\n</div>"
}

func TestEndOf(t *testing.T) {
	s, err := readSource(strings.NewReader(his))
	if err != nil {
		t.Fatal(err)
	}
	if s.front != 1 || len(s.anchors) != 4 {
		t.Fatalf("%d fyre, %d i teksti", s.front, len(s.anchors))
	}
	for _, v := range []struct {
		lemma, want string
		found       bool
	}{
		{"Kua", "AKTEistovaKARIKua", true},
		{"kua er", "AKTEistovaKARIKuaer", true},
		{"Kua … borte", "AKTEistovaKARIKuaerlangtborte", true},
		{"Kyrne", "AKTEistovaKARIKua", false},
		{"er", "AKTEistovaKARIKua", false},
		{"…", "AKTEistovaKARIKua", false},
	} {
		end, found := s.endOf(s.anchors[1].at, v.lemma)
		if g := string(s.letters[:end]); g != v.want ||
			found != v.found {
			t.Errorf("%q: %q %v", v.lemma, g, found)
		}
	}
}

func TestComment(t *testing.T) {
	for _, v := range []struct{ html, want string }{
		{"eit <em>stort</em> dyr", "eit _stort_ dyr"},
		{`<span style="font-style: italic;">bu</span>: hus`,
			"_bu_: hus"},
		{"hus, jf. kommentar til ", "hus"},
		{"hus (jf. kommentar til ). Gamalt", "hus. Gamalt"},
		{"hus, jf. kommentar til . Gamalt", "hus. Gamalt"},
		{"jf. <i>fjøs</i>, kommentar til", "jf. _fjøs_"},
		{"norrønt &amp;eth;yn", "norrønt ðyn"},
		{"jf. kommentar til <i>fjøs</i>", "jf. kommentar til _fjøs_"},
	} {
		lemma, runs, err := comment(strings.NewReader(
			page("Kua", v.html)))
		got := ""
		for _, r := range runs {
			if r.Italic {
				r.Text = "_" + r.Text + "_"
			}
			got += r.Text
		}
		if err != nil || lemma != "Kua" || got != v.want {
			t.Errorf("%q: %q %q %v", v.html, lemma, got, err)
		}
	}
	for _, s := range []string{"<p>404</p>",
		page("Kua", "jf. kommentar til"),
		page("Kua", "jf. kommentar til .")} {
		if _, _, err := comment(strings.NewReader(s)); err == nil {
			t.Errorf("%q gav ingen feil", s)
		}
	}
}

func TestAlign(t *testing.T) {
	const a, b = "abcdefghijklmnopqrstuvwxyz", "ABCDEFGHIJKLMNOPQRST"
	to := align([]rune(a+"012"+b), []rune(a+b))
	if to[26] != 26 || to[27] != -1 || to[29] != 26 || to[30] != 27 ||
		to[49] != 46 {
		t.Errorf("%v", to)
	}
	to = align([]rune(a), []rune(b))
	if to[1] != -1 || to[26] != -1 {
		t.Errorf("ulike: %v", to)
	}
}

func TestPlace(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"his/X.xml": his, "prove.xml": ours,
		"his/X/koX_2.html": page("stova", "eit rom"),
		"his/X/koX_3.html": page("Kua", "eit dyr"),
		"his/X/koX_4.html": page("Hesten", "jf. kommentar til "),
	} {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := place(dir, "prove", "X")
	if want := (count{all: 5, front: 1, missing: 1, broken: 1,
		placed: 2}); err != nil || c != want {
		t.Fatalf("%+v %v", c, err)
	}
	s, err := tei.LesFil(filepath.Join(dir, "prove.xml"))
	if err != nil {
		t.Fatal(err)
	}
	n := s.Akter[0].Notes
	if len(n) != 2 || n[1].Runs[0].Text != "Kua:" || !n[1].Runs[0].Bold ||
		n[1].Runs[len(n[1].Runs)-1].Text != "eit dyr" {
		t.Errorf("notone: %+v", n)
	}
}
