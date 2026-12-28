package main

import (
	"slices"
	"testing"
)

// Wiktionary svarar fyrst berre med tydingi, og sidan med upphavet òg. Daa
// skal ikkje tydingi vera burte.
func TestMeaningStaysWhenTheOriginComes(t *testing.T) {
	meaning := Bolk{Yverskrift: "Danish  noun",
		Linor: []string{"1. vault", "2. arch"}}
	origin := nyttUppslag("dansk", "Wiktionary", "gvelv", klasseNamnord, 0)
	origin.leggUpphav("arva frå norrønt «gvelfr»")
	want := []string{"Danish  noun", "1. vault", "2. arch"}

	late, _ := tydingKjeld(Svar{Bolkar: []Bolk{meaning}})
	whole, _ := tydingKjeld(Svar{Uppslag: []Uppslag{*origin},
		Bolkar: []Bolk{meaning, {Yverskrift: "opphav",
			Linor: []string{"Danish: arva frå norrønt «gvelfr»"}}}})
	if !slices.Equal(late.Linor, want) || !slices.Equal(whole.Linor, want) ||
		len(whole.Uppslag) != 1 {
		t.Errorf("late %+v\nwhole %+v", late, whole)
	}
	// Hev uppslaget tydingi sjølv, trengst ikkje linone.
	origin.leggTyding("kvelv")
	if k, _ := tydingKjeld(Svar{Uppslag: []Uppslag{*origin},
		Bolkar: []Bolk{meaning}}); len(k.Linor) > 0 {
		t.Errorf("tydingi tvo gonger: %+v", k)
	}
}

// Dømi fylgjer tydingi si, og ei tyding utan tekst flyter ikkje dei hine.
func TestExamplesFollowTheMeaning(t *testing.T) {
	u := nyttUppslag("nynorsk", "Nynorskordboka", "gvelv", klasseNamnord, 0)
	u.leggTyding("ein")
	u.leggTydingMed("", "laust døme")
	u.leggTydingMed("to", "b1", "b2")
	k, _ := tydingKjeld(Svar{Uppslag: []Uppslag{*u}})
	x := k.Uppslag[0]
	if x.Ordbok != "Nynorskordboka" ||
		!slices.Equal(x.Tydingar, []string{"ein", "to"}) ||
		len(x.Doeme) != 2 || x.Doeme[0] == nil || len(x.Doeme[0]) != 0 ||
		!slices.Equal(x.Doeme[1], []string{"b1", "b2"}) {
		t.Errorf("%+v", x)
	}
}
