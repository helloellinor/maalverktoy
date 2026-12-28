package bok

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lag(tekster ...string) *Bok {
	b := &Bok{Id: "prøve", Delar: []Del{{Id: "a1"}, {Id: "a2"}}}
	for i, t := range tekster {
		d := &b.Delar[i*2/len(tekster)]
		d.Blokker = append(d.Blokker, &Blokk{Slag: Avsnitt,
			Bitar: []Bit{{T: t}}})
	}
	return b
}

func idar(b *Bok) string {
	var ut []string
	for _, d := range b.Delar {
		for _, bl := range d.Blokker {
			ut = append(ut, bl.Id)
		}
	}
	return strings.Join(ut, " ")
}

func TestIdarStend(t *testing.T) {
	m := t.TempDir()
	for _, f := range []struct{ namn, tekst, vil string }{
		{"fyrst", "ku hest sau geit", "a1.b1 a1.b2 a2.b1 a2.b2"},
		{"same", "ku hest sau geit", "a1.b1 a1.b2 a2.b1 a2.b2"},
		{"retta", "ku hestar sau geit", "a1.b1 a1.b2 a2.b1 a2.b2"},
		// «gris» kjem inn; geit flyttar til fyrste delen og held id-en.
		{"ny", "gris ku hestar sau geit", "a1.b3 a1.b1 a1.b2 a2.b1 a2.b2"},
		{"burt", "gris ku sau geit", "a1.b3 a1.b1 a2.b1 a2.b2"},
		// Nummeret etter hesten vert ikkje gjeve ein gong til.
		{"atter ny", "gris ku hest sau geit", "a1.b3 a1.b1 a1.b4 a2.b1 a2.b2"},
	} {
		b := lag(strings.Fields(f.tekst)...)
		if err := GjevIdar(b, m); err != nil {
			t.Fatal(err)
		}
		if g := idar(b); g != f.vil {
			t.Errorf("%s: %s, vil ha %s", f.namn, g, f.vil)
		}
	}
	raatt, _ := os.ReadFile(filepath.Join(m, "prøve.json"))
	if strings.Contains(string(raatt), "gris") {
		t.Error("tavla held teksten")
	}
}

func TestSkaddTavleStend(t *testing.T) {
	m := t.TempDir()
	sti := filepath.Join(m, "prøve.json")
	os.WriteFile(sti, []byte("{skadd"), 0o644)
	if GjevIdar(lag("ku", "hest"), m) == nil {
		t.Error("ingen feil")
	}
	if raatt, _ := os.ReadFile(sti); string(raatt) != "{skadd" {
		t.Error("tavla vart skrivi yver")
	}
}

// Store gap gjeng gjenom eineste; dei lyt gjeva det same.
func TestStorBok(t *testing.T) {
	var a, b []string
	for i := range 3000 {
		s := fmt.Sprintf("m%d", i)
		if i%7 == 0 {
			s = "att og att"
		}
		a = append(a, s)
		if i%50 != 1 {
			b = append(b, s)
		}
		if i%60 == 2 {
			b = append(b, "ny"+s)
		}
	}
	til, sist, feil := jamfør(a, b), -1, 0
	for i, g := range til {
		if g < 0 {
			continue
		}
		if g <= sist {
			t.Fatalf("par %d kryssar", i)
		}
		sist = g
		if a[g] != b[i] {
			feil++
		}
	}
	if feil > 0 {
		t.Errorf("%d feil par", feil)
	}
}

func TestReins(t *testing.T) {
	ut := Reins([]Bit{{T: " ein \n  to"}, {T: " tri", Kursiv: true},
		{T: " "}, {T: " fire"}, {Side: 7}, {T: "  "}})
	want := "ein \nto| tri| fire|"
	var g []string
	for _, b := range ut {
		g = append(g, b.T)
	}
	if s := strings.Join(g, "|"); s != want {
		t.Errorf("%q, vil ha %q", s, want)
	}
	if Lengd("a𝔞ſ") != 4 {
		t.Error("UTF-16")
	}
}

// Merke i teksten hev ingi lengd: teksten, og so id-en, er dei same.
func TestNotemerkeUtanTekst(t *testing.T) {
	note := &Blokk{Slag: Note, Nr: "1", Bitar: []Bit{{T: "Ei note."}}}
	utan := &Blokk{Slag: Avsnitt, Bitar: Reins([]Bit{{T: "Kua "},
		{T: "rauta. "}})}
	med := &Blokk{Slag: Avsnitt, Bitar: Reins([]Bit{{T: "Kua "},
		{T: "rauta."}, {Note: &NoteRef{Mark: "1", Til: note}},
		{T: " "}})}
	if utan.Tekst() != "Kua rauta." || med.merke() != utan.merke() ||
		len(med.Bitar) != 2 {
		t.Errorf("%q og %q", utan.Tekst(), med.Tekst())
	}
	b := &Bok{Delar: []Del{{Id: "a1", Blokker: []*Blokk{med}},
		{Id: "a2", Blokker: []*Blokk{note}}}}
	if err := GjevIdar(b, ""); err != nil {
		t.Fatal(err)
	}
	if n := med.Bitar[1].Note; n.Part != "a2" || n.Block != note.Id {
		t.Errorf("merket peikar paa %+v, noti er %s", n, note.Id)
	}
}

// Ei blokk som fyrr var avsnitt og no er kjend som kode, held id-en, og
// merki i henne med.
func fishTable(caption string) *Blokk {
	cell := func(s string) Celle { return Celle{Bitar: []Bit{{T: s}}} }
	return &Blokk{Slag: Tabell, Bitar: []Bit{{T: caption}},
		Rader: [][]Celle{{cell("Slag"), cell("Tal")},
			{cell("Aure"), cell("")}}}
}

func TestTableText(t *testing.T) {
	for caption, want := range map[string]string{
		"Fisk i vatnet": "Fisk i vatnet\nSlag\tTal\t\nAure\t\t\n",
		"":              "Slag\tTal\t\nAure\t\t\n",
	} {
		if g := fishTable(caption).Tekst(); g != want {
			t.Errorf("%q, want %q", g, want)
		}
	}
	if n := fishTable("Fisk 😀").CaptionEnd(); n != 7 {
		t.Error(n)
	}
	if fishTable("").CaptionEnd() != -1 ||
		lag("ku").Delar[0].Blokker[0].CaptionEnd() != -1 {
		t.Error("a separator without a caption or without rows")
	}
}

// The marks from before the caption had a separator: with others the
// table would get a new id.
func TestTableKeepsId(t *testing.T) {
	if m := fishTable("Fisk i vatnet").merke(); m != "93bb53e1ffc7" {
		t.Error(m)
	}
}

func TestCodeKeepsId(t *testing.T) {
	m := t.TempDir()
	if err := GjevIdar(lag("ku", "for { hest }", "sau", "geit"),
		m); err != nil {
		t.Fatal(err)
	}
	b := lag("gris", "ku", "for {\n\thest\n}", "sau", "geit")
	b.Delar[0].Blokker[2].Slag = Code
	if err := GjevIdar(b, m); err != nil {
		t.Fatal(err)
	}
	if g := idar(b); g != "a1.b3 a1.b1 a1.b2 a2.b1 a2.b2" {
		t.Error(g)
	}
}
