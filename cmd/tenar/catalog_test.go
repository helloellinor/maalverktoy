package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"aasen/internal/bok"
	"aasen/internal/epub"
)

// prøvekatalog er ein katalog med ferdige bøker, utan filer.
func prøvekatalog(t *testing.T, bøker ...*epub.Bok) *katalog {
	t.Helper()
	k := &katalog{etter: map[string]*eigaBok{}}
	for _, b := range bøker {
		o := &oversyn{Hovud: *b, Maal: maalAv(b),
			Kapittel: kapitteloversyni(b)}
		o.Hovud.Kapittel = nil
		e := &eigaBok{fil: epub.Fil{Id: b.Id},
			bok: &lesiBok{b, epubmodell(b, o.Maal)}}
		err := gjevIdar(e.bok.Modell, "")
		if err == nil {
			o.Pakka, err = pakkehovudet(e.bok.Modell, nil)
		}
		if err != nil {
			t.Fatal(err)
		}
		e.setSyn(o)
		k.legg(e)
	}
	return k
}

// skrivEpub skriv ei oppdikta bok med eit bilete og ei note bak i boki.
func skrivEpub(t *testing.T, sti, tittel, tekst string) {
	t.Helper()
	f, err := os.Create(sti)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	for _, fil := range [][2]string{
		{"META-INF/container.xml", `<container><rootfiles><rootfile ` +
			`full-path="b.opf"/></rootfiles></container>`},
		{"b.opf", `<package><metadata><title>` + tittel + `</title>` +
			`<creator>Kari Testar</creator>` +
			`<language>nn</language>` +
			`</metadata><manifest>` +
			`<item id="a" href="a.xhtml" ` +
			`media-type="application/xhtml+xml"/>` +
			`<item id="n" href="n.xhtml" ` +
			`media-type="application/xhtml+xml"/></manifest>` +
			`<spine><itemref idref="a"/><itemref idref="n"/>` +
			`</spine></package>`},
		{"a.xhtml", `<body><p>` + tekst + `<sup><a id="r" ` +
			`href="n.xhtml#n">1</a></sup></p>` +
			`<img src="katt.svg" alt="Ein katt"/></body>`},
		{"n.xhtml", `<body><p id="n"><a href="a.xhtml#r">1</a> ` +
			`Noti um katten.</p></body>`},
		{"katt.svg", `<svg xmlns="http://www.w3.org/2000/svg" ` +
			`viewBox="0 0 300 200"/>`},
	} {
		w, _ := z.Create(fil[0])
		w.Write([]byte(fil[1]))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
}

func opnaKatalog(mappe, kort string) *katalog {
	k := nyKatalog([]string{mappe}, kort,
		func(string) bool { return false })
	k.rekn()
	return k
}

// Andre gongen kjem hylla or katalogen, og ingi bok vert lesi.
func TestKatalog(t *testing.T) {
	mappe, kort := t.TempDir(), t.TempDir()
	katt := filepath.Join(mappe, "katt.epub")
	skrivEpub(t, katt, "Katten", "Katten søv i sola heile dagen, "+
		"til det vert kveld og kaldt paa trappi.")
	skrivEpub(t, filepath.Join(mappe, "hund.epub"), "Hunden",
		"Hunden drøymer.")
	k := opnaKatalog(mappe, kort)
	merke := k.syn("katt").Pakka.Merke
	if len(k.ferdige()) != 2 || merke == "" {
		t.Fatalf("%d bøker, merke %q", len(k.ferdige()), merke)
	}
	raatt, err := os.ReadFile(k.stig())
	if err != nil || strings.Contains(string(raatt), "trappi") {
		t.Errorf("katalogen held tekst or boki: %v", err)
	}

	k = opnaKatalog(mappe, kort)
	for _, e := range k.bøker {
		if e.bok != nil {
			t.Errorf("%s vart lesi utan at nokon bad um det",
				e.fil.Id)
		}
	}
	if o := k.syn("katt"); o == nil || o.Hovud.Tittel != "Katten" ||
		o.Pakka.Merke != merke || len(o.Kapittel) != 2 {
		t.Errorf("%+v", o)
	}
	l := k.les("katt")
	if l == nil || len(l.Kapittel) != 2 || k.les("katt") != l {
		t.Fatal("boki vart ikkje lesi, eller lesi tvo gonger")
	}
	if k.les("ukjend") != nil || k.syn("ukjend") != nil {
		t.Error("ei bok som ikkje finst")
	}

	// Ei endra fil vert rekna ut paa nytt, og den andre stend.
	skrivEpub(t, katt, "Katten", "Katten er vaken no, og svolten.")
	k = opnaKatalog(mappe, kort)
	if m := k.syn("katt").Pakka.Merke; m == merke {
		t.Error("boki er endra, men merket er det same")
	}
}

// Ei retting gjeld utan at boki vert rekna ut paa nytt, og ho kann
// takast burt att.
func TestRettaKatalog(t *testing.T) {
	mappe, kort := t.TempDir(), t.TempDir()
	skrivEpub(t, filepath.Join(mappe, "katt.epub"), "Kattn", "Mjau.")
	tavla := filepath.Join(mappe, epub.Rettetavla)
	opnaKatalog(mappe, kort)
	for _, p := range [][2]string{{"katt | Katten | | 1931", "Katten"},
		{"", "Kattn"}} {
		if err := os.WriteFile(tavla, []byte(p[0]), 0o600); err != nil {
			t.Fatal(err)
		}
		k := opnaKatalog(mappe, kort)
		h := k.syn("katt").Hovud
		if h.Tittel != p[1] || h.Forfattar != "Kari Testar" ||
			(h.Aar == "1931") != (p[0] != "") {
			t.Errorf("%q: %+v", p[0], h)
		}
		if m := k.les("katt").Modell; m.Tittel != p[1] {
			t.Errorf("modellen heiter %q", m.Tittel)
		}
	}
}

// Bøkene som er lengst ute, gjeng or minnet.
func TestKatalogMinne(t *testing.T) {
	mappe := t.TempDir()
	for _, n := range []string{"ei", "tvo", "tri"} {
		skrivEpub(t, filepath.Join(mappe, n+".epub"), n, "Eit ord.")
	}
	k := opnaKatalog(mappe, "")
	for _, e := range k.bøker {
		o := *e.raatt
		o.Kapittel = []kapitteloversyn{{Ord: minnemest * 2 / 5}}
		e.setSyn(&o)
	}
	for _, n := range []string{"ei", "tvo", "ei", "tri"} {
		k.les(n)
	}
	for n, vil := range map[string]bool{"ei": true, "tvo": false,
		"tri": true} {
		if hev := k.etter[n].bok != nil; hev != vil {
			t.Errorf("%s i minnet: %v", n, hev)
		}
	}
}

// Eigaren fær bilete og notar; ein ven fær korkje bok eller bilete.
func TestBileteOgNotar(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	mappe := t.TempDir()
	skrivEpub(t, filepath.Join(mappe, "katt.epub"), "Katten", "Mjau.")
	*x.b.egne = katalog{}
	k := opnaKatalog(mappe, "")
	x.b.egne.bøker, x.b.egne.etter = k.bøker, k.etter
	x.b.egne.nr.Add(1)

	side := x.do("GET", "/bok/katt/1", owner, "")
	x.want(side, 200)
	for _, s := range []string{`src="img/katt.svg" width="300"`,
		`href="2#a2.b1" data-note="a2.b1" data-n="1"`,
		`<template class="notar"><p class="tekst note" id="a2.b1"`,
		"Noti um katten."} {
		if !strings.Contains(side.Body.String(), s) {
			t.Errorf("sida vantar %s", s)
		}
	}
	for _, s := range []string{"/bok/katt/img/katt.svg",
		"/api/v1/books/katt/img/katt.svg"} {
		w := x.do("GET", s, owner, "")
		x.want(w, 200)
		if h := w.Header(); h.Get("Content-Type") != "image/svg+xml" ||
			!strings.Contains(h.Get("Content-Security-Policy"),
				"sandbox") {
			t.Errorf("%s: %v", s, h)
		}
		x.want(x.do("GET", s, friend, ""), 404)
	}
	x.want(x.do("GET", "/bok/katt/img/b.opf", owner, ""), 404)
	x.want(x.do("GET", "/bok/katt/1", friend, ""), 404)
	var m medliste
	w := x.do("GET", "/offline/katt", owner, "")
	if json.Unmarshal(w.Body.Bytes(), &m) != nil || !strings.Contains(
		strings.Join(m.Sidor, " "), "/bok/katt/img/katt.svg") {
		t.Errorf("biletet er ikkje med utan nett: %v", m.Sidor)
	}
	if bl := k.les("katt").Modell.Delar[1].Blokker[0]; bl.Slag !=
		bok.Note || bl.Nr != "1" {
		t.Errorf("noti: %+v", bl)
	}
}

// Merket i EPUB-en gjeld naar det er greidt. «no», tomt og «und» segjer
// ikkje nok, og daa avgjer teksti. Er ho norsk, vinn ho yver eit framandt
// merke.
func TestMaalAv(t *testing.T) {
	nynorsk := "Eg veit ikkje korleis ho kom, men dei sa noko um heile " +
		"gvelven, berre mykje seinare."
	bokmaal := "Jeg vet ikke hvordan hun kom, men de sa noe om hele " +
		"hvelvet, bare mye senere."
	engelsk := "The vault is of wood and the lid is with that one."
	fransk := "La gvelve de la maison est de bois et de fer."
	for _, d := range []struct{ merke, tekst, vil, slag string }{
		{"nn-NO", bokmaal, "nn", "nn"},
		{"no-NN", bokmaal, "nn", "nn"},
		{"nob", nynorsk, "nb", "nb"},
		{"da", bokmaal, "da", "ibsen"},
		{"dan", bokmaal, "da", "ibsen"},
		{"sv-SE", bokmaal, "sv", "sv"},
		{"no", nynorsk, "nn", "nn"},
		{"no", bokmaal, "nb", "nb"},
		{"", nynorsk, "nn", "nn"},
		{"", "", "nb", "nb"},
		{"UND", engelsk, "en", "en"},
		{"en-GB", engelsk, "en", "en"},
		{"eng", engelsk, "en", "en"},
		{"en-US-POSIX", nynorsk, "nn", "nn"},
		{"ar-SA", bokmaal, "nb", "nb"},
		{"fr", fransk, "fr", "fr"},
	} {
		b := &epub.Bok{Maal: d.merke, Kapittel: []epub.Kapittel{
			{Tekst: d.tekst}}}
		if m := maalAv(b); m != d.vil || bokmaalslag(m) != d.slag {
			t.Errorf("%q: %s, %s; vil ha %s, %s", d.merke, m,
				bokmaalslag(m), d.vil, d.slag)
		}
	}
	if maalnamnet("da") != "Dansk" || maalnamnet("fi") != "fi" {
		t.Error("namnet paa maalet")
	}
}

// Norsk i den gamle danske stavingi er «da», same kva merket segjer, og
// eit langt fyreord i ny staving endrar ikkje det. Kapitlet med fyreordet
// held fram paa bokmaal.
func TestGamalStaving(t *testing.T) {
	gamal := "Jeg gik ud af Hvælvet, og de saa ikke paa Loket af Træ. "
	ny := "Jeg gikk ut av hvelvet, og de så ikke på lokket av tre. "
	lag := func(merke string, tekstar ...string) *epub.Bok {
		b := &epub.Bok{Maal: merke}
		for _, s := range tekstar {
			b.Kapittel = append(b.Kapittel, epub.Kapittel{Tekst: s,
				Blokker: []*bok.Blokk{{Slag: bok.Avsnitt}}})
		}
		return b
	}
	lang := strings.Repeat(gamal, 3)
	for _, d := range []struct {
		b   *epub.Bok
		vil string
	}{
		{lag("no", gamal), "da"},
		{lag("nb-NO", gamal), "da"},
		{lag("", gamal), "da"},
		{lag("no", ny), "nb"},
		{lag("no", ny+ny, lang), "da"},
		{lag("no", ny+ny, gamal), "nb"},
		{lag("nn", gamal), "nn"},
		{lag("no", "Jeg er her, og de er ikke her."), "nb"},
	} {
		if m := maalAv(d.b); m != d.vil {
			t.Errorf("%s %d kapittel: %s, vil ha %s", d.b.Maal,
				len(d.b.Kapittel), m, d.vil)
		}
	}

	b := lag("no", ny, lang, "Slutt.")
	if !danskNorskBok(b, "da") || danskNorskBok(lag("da", gamal), "da") {
		t.Error("ei dansk bok er ikkje dansk-norsk")
	}
	merkNyStaving(b)
	for i, vil := range []string{"nb", "da", "da"} {
		if m := kapittelmaal(&b.Kapittel[i], "da"); m != vil {
			t.Errorf("kapittel %d: %s, vil ha %s", i+1, m, vil)
		}
	}
}

// Maalet kann rettast for hand. Daa er det andre ordbøker som gjeld, so
// pakka vert rekna ut paa nytt, òg naar rettingi vert teki burt.
func TestRettaMaal(t *testing.T) {
	mappe, kort := t.TempDir(), t.TempDir()
	skrivEpub(t, filepath.Join(mappe, "katt.epub"), "Katten", "Mjau.")
	tavla := filepath.Join(mappe, epub.Rettetavla)
	var former [][]byte
	for _, p := range [][2]string{{"", "nn"}, {"katt | | | | da", "da"},
		{"", "nn"}} {
		if err := os.WriteFile(tavla, []byte(p[0]), 0o600); err != nil {
			t.Fatal(err)
		}
		k := opnaKatalog(mappe, kort)
		o := k.syn("katt")
		if m := k.les("katt").Modell.Maal; o.Maal != p[1] || m != p[1] {
			t.Errorf("%q: %s, modellen %s", p[0], o.Maal, m)
		}
		former = append(former, o.Pakka.Former)
	}
	if bytes.Equal(former[0], former[1]) ||
		!bytes.Equal(former[0], former[2]) {
		t.Error("formene i pakka fylgjer ikkje maalet")
	}
}

// Telefonen hentar ei bok paa nytt berre naar rev er ny, so slaget paa
// ein del lyt vera med i henne.
func TestKindChangesRev(t *testing.T) {
	rev := func(kind string) string {
		b := &bok.Bok{Id: "huset", Tittel: "Huset", Slag: "book",
			Delar: []bok.Del{{Id: "a1", Tittel: "Huset", Slag: kind,
				Blokker: []*bok.Blokk{para("a1.b1", "Huset")}}}}
		lib := prøvebibliotek(t, t.TempDir())
		lib.modell[b.Id] = b
		p, err := lib.bokpost(b.Id)
		if err != nil || p == nil {
			t.Fatal(p, err)
		}
		return p.Rev
	}
	if rev("") != rev("") {
		t.Error("rev er ikkje den same for same boki")
	}
	if rev("") == rev(bok.TitlePart) ||
		rev(bok.TitlePart) == rev(bok.CopyrightPart) {
		t.Error("rev er den same endaa slaget er eit anna")
	}
}

// Kvar del i pakka segjer kva bolk han høyrer til, og takken bak i boki
// høyrer ikkje til nokon.
func TestSectionsInPackage(t *testing.T) {
	head := func(s string) *bok.Blokk {
		return &bok.Blokk{Slag: bok.Yverskrift, Nivaa: 1,
			Bitar: []bok.Bit{{T: s}}}
	}
	chapter := func(title, section string, page bool) epub.Kapittel {
		return epub.Kapittel{Tittel: title, Bolk: section, PartPage: page,
			Blokker: []*bok.Blokk{head(title)}}
	}
	pack := func(kk ...epub.Kapittel) (rev string, files map[string]string) {
		e := &epub.Bok{Id: "fjoset", Tittel: "Fjøset", Kapittel: kk}
		m := epubmodell(e, "nn")
		if err := gjevIdar(m, ""); err != nil {
			t.Fatal(err)
		}
		spellBook(e, "nn")(m)
		lib := prøvebibliotek(t, t.TempDir())
		lib.modell[m.Id] = m
		p, err := lib.bokpost(m.Id)
		if err != nil || p == nil {
			t.Fatal(p, err)
		}
		raw, err := lib.pakka(m, p.Rev)
		if err != nil {
			t.Fatal(err)
		}
		z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		files = map[string]string{}
		for _, f := range z.File {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, _ := io.ReadAll(r)
			files[f.Name] = string(data)
		}
		return p.Rev, files
	}
	rev, files := pack(chapter("Forord", "", false),
		chapter("I. Kua", "I. Kua", true),
		chapter("Kalven", "I. Kua", false),
		chapter("II. Oksen", "II. Oksen", true),
		chapter("Horni", "II. Oksen", false),
		chapter("Takk", "", false))
	type part struct {
		Id, Section string
		PartPage    bool
	}
	want := []part{{"a1", "", false}, {"a2", "I. Kua", true},
		{"a3", "I. Kua", false}, {"a4", "II. Oksen", true},
		{"a5", "II. Oksen", false}, {"a6", "", false}}
	var book struct{ Parts []part }
	if err := json.Unmarshal([]byte(files["book.json"]),
		&book); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(book.Parts, want) {
		t.Errorf("book.json: %v", book.Parts)
	}
	for _, w := range want {
		var got part
		raw := files["parts/"+w.Id+".json"]
		if json.Unmarshal([]byte(raw), &got) != nil || got != w {
			t.Errorf("%s: %s", w.Id, raw)
		}
		if w.Section == "" && strings.Contains(raw, "section") {
			t.Errorf("%s hev eit tomt felt: %s", w.Id, raw)
		}
	}
	flat, _ := pack(chapter("Forord", "", false),
		chapter("I. Kua", "", false), chapter("Kalven", "", false),
		chapter("II. Oksen", "", false), chapter("Horni", "", false),
		chapter("Takk", "", false))
	if flat == rev {
		t.Error("rev er den same endaa bolkane er nye")
	}
}

// Telefonen syner dei same hyllone som vevsida, i same rekkjefylgja, og
// merkar det naar ei bok fær ei onnor hylla.
func TestLibraryCollections(t *testing.T) {
	library := func(samling string) []bokpost {
		b := prøvebibliotek(t, t.TempDir())
		b.egne = prøvekatalog(t,
			&epub.Bok{Id: "a", Tittel: "Aa", Maal: "en",
				Kapittel: []epub.Kapittel{{Tekst: "x"}}},
			&epub.Bok{Id: "b", Tittel: "Be", Maal: "nb",
				Undertittel: "roman",
				Kapittel:    []epub.Kapittel{{Tekst: "x"}}})
		e := b.egne.etter["b"]
		e.fil.Retting.Samling = samling // som i books.txt
		e.setSyn(e.raatt)
		mux := http.NewServeMux()
		b.apiruter(mux)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET",
			"/api/v1/library", nil))
		var l []bokpost
		if err := json.Unmarshal(w.Body.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	rekkja := func(l []bokpost) (s string) {
		for _, p := range l {
			s += p.Id + ":" + p.Collection + ":" + p.Genre + " "
		}
		return s
	}
	utan, romanar := library(""), library("Romanar")
	spel := "prøve:Skodespel:Skodespel "
	if s := rekkja(utan); s != spel+"b:Norsk:Roman a:Engelsk: " {
		t.Error(s)
	}
	if s := rekkja(romanar); s != "b:Romanar:Roman "+spel+"a:Engelsk: " {
		t.Error(s)
	}
	if utan[1].Rev == romanar[0].Rev || utan[2].Rev != romanar[2].Rev {
		t.Error("rev fylgjer ikkje samlingi")
	}
}

// Yverskrifter vert skrivne i vanlege bokstavar etter at blokkene hev
// fenge id, so ei bok som var lesi fyrr det, held id-ane sine.
func TestCapitalsKeepIds(t *testing.T) {
	m, kort := t.TempDir(), t.TempDir()
	sti := filepath.Join(m, "huset.epub")
	skrivEpub(t, sti, "HUSET", `<h2>FYRSTE KAPITTEL</h2>`+
		`<p>Det snødde heile natti.</p>`)
	raw, err := epub.Les(sti)
	if err != nil {
		t.Fatal(err)
	}
	raw.Id = "huset"
	before := epubmodell(raw, "nn")
	if err := gjevIdar(before, kort); err != nil {
		t.Fatal(err)
	}
	b := opnaKatalog(m, kort).les("huset")
	if b == nil {
		t.Fatal("inga bok")
	}
	if b.Tittel != "Huset" || b.Modell.Tittel != "Huset" {
		t.Errorf("tittelen: %q", b.Tittel)
	}
	for i, d := range b.Modell.Delar {
		for j, bl := range d.Blokker {
			if was := before.Delar[i].Blokker[j]; was.Id != bl.Id ||
				!strings.EqualFold(was.Tekst(), bl.Tekst()) {
				t.Errorf("%s %q, fyrr %s %q", bl.Id,
					bl.Tekst(), was.Id, was.Tekst())
			}
		}
	}
	if h := b.Modell.Delar[0]; h.Blokker[0].Tekst() !=
		"Fyrste kapittel" || h.Tittel != "Fyrste kapittel" {
		t.Errorf("%q %q", h.Tittel, h.Blokker[0].Tekst())
	}
}

// Vert ei bok delt upp, er leseplassen der blokki stend no.
func TestPlaceFollowsBlock(t *testing.T) {
	kap := func(bb ...string) (k epub.Kapittel) {
		for _, s := range bb {
			k.Blokker = append(k.Blokker, &bok.Blokk{
				Slag: bok.Avsnitt, Bitar: []bok.Bit{{T: s}}})
		}
		return k
	}
	mappe := t.TempDir()
	b := &Bibliotek{plass: lesLeseplassar(mappe), egne: prøvekatalog(t,
		&epub.Bok{Id: "x", Tittel: "Huset", Kapittel: []epub.Kapittel{
			kap("Snø."), kap("Regn.", "Vind og", "Sol.")}})}
	id := b.model("x").Delar[1].Blokker[1].Id
	tid := time.Now().Round(0)
	b.plass.Bok["x"] = lesestad{Merke: id, Blokk: id, Brok: 0.9, Tid: tid,
		Parts: 1}
	bk := &hyllebok{Id: "x", Delar: make([]bokdel, 2)}
	s := b.place(bk)
	if s.Del != 1 || s.Merke != id || s.Parts != 2 ||
		s.Brok <= 0 || s.Brok >= 0.6 || !s.Tid.Equal(tid) {
		t.Errorf("%+v", s)
	}
	if l := lesLeseplassar(mappe).Bok["x"]; l.Del != 1 {
		t.Errorf("vart ikkje gøymt: %+v", l)
	}
	// Blokki er burte, og boki hev færre delar enn fyrr.
	b.plass.Bok["x"] = lesestad{Del: 7, Blokk: "a9.b9", Tid: tid}
	if s := b.place(bk); s.Del != 1 {
		t.Errorf("%+v", s)
	}
}
