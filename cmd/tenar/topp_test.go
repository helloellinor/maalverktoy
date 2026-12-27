package main

import (
	"slices"
	"testing"
)

func proveryggen(ord []int, bolk []string) *hyllebok {
	bk := &hyllebok{Id: "prove", Tittel: "Prøvebok: ei soge"}
	for i, n := range ord {
		d := bokdel{Tittel: "Del", Namn: "Den lange delen", Ord: n}
		if bolk != nil {
			d.Bolk = bolk[i]
		}
		bk.Delar = append(bk.Delar, d)
	}
	bk.Ord = bk.ordFyre(len(bk.Delar))
	return bk
}

// Hakki stend berre der noko stort byrjar: bolkane, eller aktene naar
// det er faa av deim. Mange kapittel gjev ei heil line.
func TestHakk(t *testing.T) {
	mange := make([]int, 40)
	bolkar := make([]string, 40)
	for i := range mange {
		mange[i] = 100
		bolkar[i] = []string{"", "I", "I", "II"}[i/10]
	}
	for _, d := range []struct {
		namn string
		ord  []int
		bolk []string
		vil  []float64
	}{
		{"fem akter", []int{20, 20, 20, 20, 20}, nil,
			[]float64{20, 40, 60, 80}},
		{"tittelblad og kolofon er smaa", []int{1, 50, 48, 1}, nil,
			[]float64{51}},
		{"mange kapittel", mange, nil, nil},
		// Fyreordet kjem fyre bolk I; det er ingen stor del.
		{"mange kapittel i bolkar", mange, bolkar, []float64{75}},
		{"éin del", []int{100}, nil, nil},
		{"utan ord", []int{0, 0}, nil, nil},
	} {
		fekk := toppdata{Bok: proveryggen(d.ord, d.bolk)}.Hakk()
		if !slices.Equal(fekk, d.vil) {
			t.Errorf("%s: %v, vil hava %v", d.namn, fekk, d.vil)
		}
	}
}

func TestRyggnamn(t *testing.T) {
	bk := proveryggen([]int{10, 30}, nil)
	kapittel := toppdata{Bok: bk, Del: 1}
	if n := kapittel.Namn(); n != "Prøvebok" {
		t.Errorf("namnet paa ryggen: %q", n)
	}
	if n := kapittel.Delnamn(); n != "Den lange delen" {
		t.Errorf("delen: %q", n)
	}
	if !kapittel.Spine() || kapittel.Prosent() != 25 {
		t.Errorf("kapittel: rygg %v, %d %%", kapittel.Spine(),
			kapittel.Prosent())
	}

	// Eit stykke i éin del heiter det same som delen.
	bk.Delar[0].Namn = bk.Rund()
	if n := (toppdata{Bok: bk}).Delnamn(); n != "" {
		t.Errorf("namnet stend tvo gonger: %q", n)
	}

	// Umslaget kann liggja utanfor delane.
	umslag := toppdata{Bok: bk, Del: -1, Cover: true}
	if n := umslag.Delnamn(); n != "Omslag" || !umslag.Spine() ||
		umslag.Syner() {
		t.Errorf("umslaget: %q, rygg %v, prosent %v", n, umslag.Spine(),
			umslag.Syner())
	}

	blad := toppdata{Bok: bk, Del: -1}
	if blad.Merkt() || blad.Spine() {
		t.Error("tittelbladet: ingen rygg, og ikkje band fyrr ein hev lese")
	}
	blad.Stad = &lesestad{Del: 1, Brok: 0.5}
	rader := blad.Bitar()
	if blad.Prosent() != 63 || !blad.Merkt() || !rader[0].Lesen ||
		!rader[1].Her || rader[1].No {
		t.Errorf("bokmerket: %d %%, %+v", blad.Prosent(), rader)
	}

	// Ein artikkel syner kvar han kjem ifraa.
	art := toppdata{Bok: bk, Kjelde: "Den nye avisa"}
	if n := art.Namn(); n != "Den nye avisa" {
		t.Errorf("artikkelen: %q", n)
	}
}
