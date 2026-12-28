package epub

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aasen/internal/bok"
)

// oppdikta set i hop ei EPUB av sidor. Teksten i alle prøvone er
// oppdikta. Ei sida som heiter «-namn», stend utanfor lesestigen.
func oppdikta(t *testing.T, meta string, filer ...[2]string) *Bok {
	t.Helper()
	b, err := Les(oppdiktaFil(t, meta, filer...))
	if err != nil {
		t.Fatal(err)
	}
	m := &bok.Bok{Id: b.Id}
	for i, k := range b.Kapittel {
		m.Delar = append(m.Delar, bok.Del{
			Id: "a" + string(rune('1'+i)), Blokker: k.Blokker})
	}
	if err := bok.GjevIdar(m, ""); err != nil {
		t.Fatal(err)
	}
	return b
}

func oppdiktaFil(t *testing.T, meta string, filer ...[2]string) string {
	t.Helper()
	var manifest, stig strings.Builder
	for i, f := range filer {
		if !strings.HasSuffix(f[0], ".xhtml") {
			continue
		}
		id := string(rune('a' + i))
		namn := strings.TrimPrefix(f[0], "-")
		filer[i][0] = namn
		manifest.WriteString(`<item id="` + id + `" href="` + namn +
			`" media-type="application/xhtml+xml"/>`)
		stig.WriteString(`<itemref idref="` + id + `"`)
		if namn != f[0] {
			stig.WriteString(` linear="no"`)
		}
		stig.WriteString("/>")
	}
	filer = append(filer, [2]string{"META-INF/container.xml",
		`<container><rootfiles><rootfile full-path="b.opf"/>` +
			`</rootfiles></container>`},
		[2]string{"b.opf", `<package><metadata>` + meta +
			`</metadata><manifest><item id="ncx" href="toc.ncx" ` +
			`media-type="application/x-dtbncx+xml"/>` +
			manifest.String() + `</manifest><spine toc="ncx">` +
			stig.String() + `</spine></package>`})
	var ut bytes.Buffer
	z := zip.NewWriter(&ut)
	for _, f := range filer {
		w, err := z.Create(f[0])
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(f[1]))
	}
	z.Close()
	sti := filepath.Join(t.TempDir(), "prøve.epub")
	if err := os.WriteFile(sti, ut.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return sti
}

func strek(b, h int) string {
	var ut bytes.Buffer
	png.Encode(&ut, image.NewGray(image.Rect(0, 0, b, h)))
	return ut.String()
}

// slagi er blokkene i kapitlet, kvar med teksten sin.
func slagi(k Kapittel) string {
	var ut []string
	for _, b := range k.Blokker {
		s := b.Slag
		if b.Fyrst {
			s += "!"
		}
		if b.Boks {
			s = "[" + s + "]"
		}
		if b.Nr != "" {
			s += " " + b.Nr
		}
		if t := rein(b.Tekst()); t != "" {
			s += ": " + t
		}
		ut = append(ut, s)
	}
	return strings.Join(ut, "\n")
}

func jamt(t *testing.T, kva, fekk, vil string) {
	t.Helper()
	if fekk != vil {
		t.Errorf("%s:\n%s\nvil ha:\n%s", kva, fekk, vil)
	}
}

// Eit element som er lukka i seg sjølv, skal ikkje ta resten av sida.
func TestSjølvlukka(t *testing.T) {
	for _, hovud := range []string{`<title/>`, `<script src="x.js"/>`,
		`<title lang="nn" /><style type="text/css"/>`} {
		k := sats1(`<?xml version="1.0"?><html><head>` + hovud +
			`</head><body><p><a id="s1"/>Kua <i/>rauta.</p>` +
			`<div class="luft"/><textarea/><p>Ho var svolten.</p>` +
			`</body></html>`)
		jamt(t, hovud, slagi(k),
			"para: Kua rauta.\npara: Ho var svolten.")
		if s := string(k.Sats("")); strings.Contains(s, "<em>") {
			t.Errorf("den tome <i/> lak ut: %s", s)
		}
	}
}

func TestTabellar(t *testing.T) {
	k := sats1(`<body><p>Fyre.</p><table><caption>Mjølk</caption>` +
		`<thead><tr><th>Ku</th><th colspan="2">Liter</th></tr>` +
		`</thead>` +
		`<tr><td rowspan="2"><p>Dagros</p><p>(grå)</p></td>` +
		`<td>9</td><td>8</td></tr><tr><td>7</td><td>6</td></tr>` +
		`<tr><td></td><td> </td></tr></table><p>Etter.</p></body>`)
	jamt(t, "tabell", slagi(k), "para: Fyre.\n"+
		"table: Mjølk Ku Liter Dagros (grå) 9 8 7 6\npara: Etter.")
	sats := string(k.Sats(""))
	for _, s := range []string{`<caption class="tekst">Mjølk</caption>`,
		`<th class="tekst" colspan="2">Liter</th>`,
		`<td class="tekst" rowspan="2">Dagros<br>(grå)</td>`} {
		if !strings.Contains(sats, s) {
			t.Errorf("vantar %s:\n%s", s, sats)
		}
	}
	// Ein tabell med éi spalta, eller med yverskrifter i, er berre ei
	// ramma kring vanleg tekst.
	jamt(t, "ramma", slagi(sats1(`<body><table><tr><td><h2>Tips</h2>`+
		`<p>Mjølk ho no.</p></td><td><p>So kvil.</p></td></tr>`+
		`</table></body>`)),
		"heading: Tips\npara: Mjølk ho no.\npara: So kvil.")
}

// Ord i kvar sitt element vert aldri til eitt ord.
func TestBlocksPartWords(t *testing.T) {
	for in, want := range map[string]string{
		"<table><caption><p>Fisk</p><p>i vatnet</p></caption>" +
			"<thead><tr><th>Slag</th><th>Tal</th></tr></thead>" +
			"<tfoot><tr><td>Sum</td><td>3</td></tr></tfoot>" +
			"<tbody><tr><td><ul><li>Aure</li><li>Røye</li></ul>" +
			"</td><td></td></tr></tbody></table>": "table: " +
			"Fisk i vatnet Slag Tal Sum 3 Aure Røye",
		"<dl><dt>Aure</dt><dd>Fisk</dd><dt>Ku</dt><dd>Dyr</dd></dl>": "" +
			"para: Aure\npara: Fisk\npara: Ku\npara: Dyr",
		"<address>Vik</address><address>Nes</address>": "" +
			"para: Vik\npara: Nes",
		"<details><summary>Svar</summary>Aure</details>": "" +
			"para: Svar\npara: Aure",
		"<fieldset><legend>Fisk</legend>Aure</fieldset>": "" +
			"para: Fisk\npara: Aure",
	} {
		jamt(t, in, slagi(sats1("<body>"+in+"</body>")), want)
	}
}

func TestRammor(t *testing.T) {
	jamt(t, "aside", slagi(sats1(`<body><p>Teksten.</p><aside>`+
		`<h3>Visste du</h3><p>Ei ku hev fire magar.</p></aside>`+
		`<p>Meir tekst.</p></body>`)), "para: Teksten.\n"+
		"[heading!]: Visste du\n[para]: Ei ku hev fire magar.\n"+
		"para: Meir tekst.")
	// Avsnitt inni eit punkt eller ei lenkja er framleis avsnitt.
	jamt(t, "inni", slagi(sats1(`<body><ul><li><p>Ein.</p><p>Tvo.</p>`+
		`</li></ul><a href="x"><div>Tri.</div><div>Fire.</div></a>`+
		`<span><p>Fem.</p></span></body>`)),
		"para: Ein.\npara: Tvo.\npara: Tri.\npara: Fire.\npara: Fem.")
}

func TestBilete(t *testing.T) {
	ark := []([2]string){
		{"umslag.xhtml", `<body><img src="b/ku.png"/></body>`},
		{"ein.xhtml", `<body><p>Teiknet <img src="b/i.png" alt="ᛁ"/>` +
			` er is.</p><figure>` +
			`<img src="b/ku.png" alt="ku.png"/>` +
			`<figcaption><p>Fig. 1</p><p>Dagros</p></figcaption>` +
			`</figure><p>Fyre <img src="b/ku.png"/> etter.</p>` +
			`<p><img src="b/luft.png"/><img src="burte.png"/></p>` +
			`<svg><image xlink:href="c/ku.png"/></svg></body>`},
		{"plansje.xhtml", `<body><div><img src="b/ku.png"/></div>` +
			`</body>`},
		{"b/ku.png", strek(640, 400)}, {"c/ku.png", strek(300, 200)},
		{"b/i.png", strek(12, 20)}, {"b/luft.png", strek(1, 1)}}
	b := oppdikta(t, "<title>Kyr</title>", ark...)
	if len(b.Kapittel) != 1 {
		t.Fatalf("%d kapittel, venta 1", len(b.Kapittel))
	}
	jamt(t, "bilete", slagi(b.Kapittel[0]), "para: Teiknet er is.\n"+
		"figure: Fig. 1 Dagros\npara: Fyre etter.\nfigure\nfigure\n"+
		"figure")
	sats := string(b.Kapittel[0].Sats(""))
	for _, s := range []string{
		`<img class="i-lina" src="img/i.png" width="12" height="20" ` +
			`alt="ᛁ" loading="lazy">`,
		// tvo bilete heiter det same, so stigen er med i namnet
		`<img src="img/b~ku.png" width="640" height="400" alt=""`,
		`<img src="img/c~ku.png" width="300" height="200" alt=""`} {
		if !strings.Contains(sats, s) {
			t.Errorf("vantar %s:\n%s", s, sats)
		}
	}
	if n := strings.Count(sats, "<img"); n != 5 {
		t.Errorf("%d bilete, venta 5 (luft.png er berre luft)", n)
	}

	sti := oppdiktaFil(t, "<title>Kyr</title>", ark...)
	raatt, slag, err := OpnaBilete(sti, "c~ku.png")
	if err != nil || slag != "image/png" ||
		string(raatt) != strek(300, 200) {
		t.Errorf("OpnaBilete: %s %v", slag, err)
	}
	for _, n := range []string{"b.opf", "ku.png", "../b.opf"} {
		if _, _, err := OpnaBilete(sti, n); err == nil {
			t.Errorf("%s skal ingen faa", n)
		}
	}
}

// Same biletet stend tvo gonger, og stilarket gøymer det eine.
func TestGøymdeBilete(t *testing.T) {
	b := oppdikta(t, "<title>Kyr</title>",
		[2]string{"ein.xhtml", `<body><p>Formel <img src="a.png"/>` +
			`<img class="stor vara" src="b.png"/></p>` +
			`<p>Mynd <img class="mobil" src="a.png"/></p>` +
			`<p class="vara">Teksten vert verande.</p></body>`},
		[2]string{"s.css", "/* .stor { display: none } */\n" +
			"@media amzn-mobi { p { top: 0 } .mobil " +
			"{ display: none } }\n" +
			".anna, img.vara { color: red; display:none; }\n" +
			".anna { display: block }"},
		[2]string{"a.png", strek(20, 20)},
		[2]string{"b.png", strek(20, 20)})
	sats := string(b.Kapittel[0].Sats(""))
	if n := strings.Count(sats, "a.png"); n != 2 {
		t.Errorf("a.png stend %d gonger, venta 2:\n%s", n, sats)
	}
	if strings.Contains(sats, "b.png") {
		t.Errorf("b.png er gøymt i boki:\n%s", sats)
	}
	if !strings.Contains(sats, "Teksten vert verande.") {
		t.Errorf("tekst skal aldri burt:\n%s", sats)
	}
}

// tilvisingar er kvart merke i boki, og noti det viser til.
func tilvisingar(b *Bok) string {
	var ut []string
	for _, k := range b.Kapittel {
		for _, bl := range k.Blokker {
			bl.Notemerke(func(n *bok.NoteRef) {
				ut = append(ut, n.Mark+" "+n.Block+" "+
					rein(n.Til.Tekst()))
			})
		}
	}
	return strings.Join(ut, "\n")
}

func TestNotar(t *testing.T) {
	b := oppdikta(t, "<title>Notar</title>",
		[2]string{"ein.xhtml", `<body>` +
			// i same kapitlet, i ei ramma
			`<p>Kua<sup>[<a id="r1" href="#n1">1</a>]</sup> ` +
			`rauta.</p>` +
			// i eit anna kapittel, tett innaat ordet, utan klassa
			`<p>Hunden<a id="r2" href="bak.xhtml#n2">2</a> ` +
			`gøydde.</p>` +
			// paa ei sida utanfor lesestigen
			`<p>Hesten<a epub:type="noteref" ` +
			`href="ut.xhtml#n3">*</a> kneggja.</p>` +
			`<div class="footnotes">` +
			`<div class="footnote" id="n1">` +
			`<p><a href="#r1">1</a>. Dagros.</p>` +
			`<p>Ho var grå.</p>` +
			`</div></div></body>`},
		[2]string{"bak.xhtml", `<body><h2>Notar</h2>` +
			`<p><a id="n2" href="ein.xhtml#r2">2</a> 1864 var ` +
			`aaret.</p>` +
			`<p>Slutt.</p></body>`},
		[2]string{"-ut.xhtml", `<body><aside id="n3">* Ein fjording.` +
			`</aside></body>`},
		// Sidetal i eit register og nummeret paa eit kapittel er
		// vanleg tekst.
		[2]string{"register.xhtml", `<body><p>Ku, <a ` +
			`href="ein.xhtml#r1">12</a>–<a ` +
			`href="ein.xhtml#r2">13</a></p>` +
			`<p><a href="ein.xhtml">4</a></p></body>`})
	jamt(t, "kapittel 1", slagi(b.Kapittel[0]), "para: Kua rauta.\n"+
		"para: Hunden gøydde.\npara: Hesten kneggja.\n"+
		"note 1: Dagros. Ho var grå.\nnote *: Ein fjording.")
	jamt(t, "kapittel 2", slagi(b.Kapittel[1]),
		"heading: Notar\nnote 2: 1864 var aaret.\npara: Slutt.")
	jamt(t, "registeret", slagi(b.Kapittel[2]),
		"para: Ku, 12–13\npara: 4")
	jamt(t, "tilvisingar", tilvisingar(b),
		"1 a1.b4 Dagros. Ho var grå.\n2 a2.b2 1864 var aaret.\n"+
			"* a1.b5 Ein fjording.")
	if s := string(b.Kapittel[0].Sats("")); !strings.Contains(s,
		`Hunden<a class="notemerke" role="doc-noteref" `+
			`href="2#a2.b2" data-note="a2.b2" data-n="2" `+
			`aria-label="Note 2"></a> gøydde.`) {
		t.Errorf("merket i satsen:\n%s", s)
	}
}

// Notone kann standa fyre teksten, og ei note kann visa til ei onnor.
func TestNotarFyreTeksten(t *testing.T) {
	b := oppdikta(t, "<title>Notar</title>",
		[2]string{"notar.xhtml", `<body>` +
			`<p>[<a id="n1" href="t.xhtml#r1">1</a>] Ein katt<a ` +
			`id="r2" href="#n2">2</a>.</p>` +
			`<p>[<a id="n2" href="#r2">2</a>] Ein stor ein.</p>` +
			`</body>`},
		[2]string{"t.xhtml", `<body><p>Mjau<a id="r1" ` +
			`href="notar.xhtml#n1">1</a>, sa han.</p></body>`})
	jamt(t, "notane", slagi(b.Kapittel[0]),
		"note 1: Ein katt.\nnote 2: Ein stor ein.")
	jamt(t, "teksten", slagi(b.Kapittel[1]), "para: Mjau, sa han.")
	jamt(t, "tilvisingar", tilvisingar(b),
		"2 a1.b2 Ein stor ein.\n1 a1.b1 Ein katt.")
}

// Tittel og forfattar byter plass berre naar innhaldslista provar det.
func TestUmbytt(t *testing.T) {
	side := [2]string{"a.xhtml", "<body><p>Mjau.</p></body>"}
	for _, p := range []struct{ tittel, forf, heiter, vil string }{
		{"Kari Testar", "Katten min", "KATTEN MIN!", "Katten min"},
		{"Katten min", "Kari Testar", "Katten min", "Katten min"},
		{"Kari Testar", "Katten min", "Ukjend", "Kari Testar"},
		{"Kari Testar", "Katten min", "", "Kari Testar"},
		{"Kari", "Kari", "Kari", "Kari"},
	} {
		b := oppdikta(t, "<title>"+p.tittel+"</title><creator>"+p.forf+
			"</creator>", side, [2]string{"toc.ncx",
			`<ncx><docTitle><text>` + p.heiter +
				`</text></docTitle></ncx>`})
		if b.Tittel != p.vil {
			t.Errorf("%+v: %q av %q", p, b.Tittel, b.Forfattar)
		}
	}
}

func TestRettetavla(t *testing.T) {
	mappe := t.TempDir()
	for n, s := range map[string]string{"katt.md": mdBok,
		"hund.md": mdBok, Aartavla: "katt 1931\nhund 1940\n",
		Rettetavla: "# mine\n" +
			"katt | Katten | Kari Testar | | da | Dyr\n" +
			"hund |  | | 1939 # aaret var gale\n" +
			"rev | Reven\nugild\nhund | | | | Dansk\n"} {
		err := os.WriteFile(filepath.Join(mappe, n), []byte(s), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}
	filer, err := Filer(mappe)
	if err == nil || !strings.Contains(err.Error(), "line 5") ||
		!strings.Contains(err.Error(), "line 6") ||
		!strings.Contains(err.Error(), `"rev"`) {
		t.Errorf("feilen lyt nemna lina og boki: %v", err)
	}
	if len(filer) != 2 ||
		filer[0].Retting != (Retting{Aar: "1939"}) ||
		filer[1].Retting != (Retting{"Katten", "Kari Testar", "1931",
			"da", "Dyr", ""}) {
		t.Fatalf("%+v", filer)
	}
	b, err := filer[0].Les()
	if err != nil {
		t.Fatal(err)
	}
	fyrr := b.Tittel
	b.Rett(filer[0].Retting)
	if b.Aar != "1939" || b.Tittel != fyrr {
		t.Errorf("%q %q", b.Tittel, b.Aar)
	}
}

// The spelling is old or new, and nothing else.
func TestSpellingInTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), Rettetavla)
	err := os.WriteFile(path, []byte("katt | | | | | | old\n"+
		"hund | | | | | Dyr | new\nrev | | | | | | gamal\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	got, err := lesRettingar(path)
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Errorf("the error should name the line: %v", err)
	}
	if len(got) != 2 || got["katt"].Spelling != "old" ||
		got["hund"] != (Retting{Samling: "Dyr", Spelling: "new"}) {
		t.Errorf("%+v", got)
	}
}

// Ei sida som byrjar med U+FEFF: merket og tittelen kjem ikkje ut som
// tekst. Ho er framleis eit kapittel naar ho berre hev eit bilete, so
// nummeri paa kapitli etter henne stend.
func TestByteOrderMark(t *testing.T) {
	page := func(title, body string) string {
		return "\uFEFF<?xml version=\"1.0\"?><html><head><title>" +
			title + "</title></head><body>" + body +
			"</body></html>"
	}
	b := oppdikta(t, `<title>Huset</title>`,
		[2]string{"c.xhtml", page("Omslag", `<img src="c.png"/>`)},
		[2]string{"d.xhtml", page("Huset",
			`<h1>Ein</h1><p>Det snødde.</p>`)},
		[2]string{"c.png", strek(600, 900)})
	if len(b.Kapittel) != 2 {
		t.Fatalf("%d kapittel", len(b.Kapittel))
	}
	first, second := b.Kapittel[0], b.Kapittel[1]
	jamt(t, "umslaget", slagi(first), "figure")
	jamt(t, "namnet", first.Tittel, "Omslag")
	jamt(t, "kapitlet", slagi(second), "heading: Ein\npara: Det snødde.")
	if !first.Cover {
		t.Error("umslaget er ikkje kjent")
	}
}
