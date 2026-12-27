package main

import (
	"slices"
	"strings"
	"testing"

	"aasen/internal/epub"
)

// Umsetjingar stend som éi bok, anten dei nemner grunnboki eller berre er
// stava mest likt. Alt anna stend for seg.
func TestTranslationsAreOneWork(t *testing.T) {
	b := prøvehylle(t)
	bok := func(id, forf, tittel, maal, orig string) *epub.Bok {
		return &epub.Bok{Id: id, Tittel: tittel, Forfattar: forf,
			Maal: maal, Original: orig, Kapittel: []epub.Kapittel{
				{Tittel: "Ein", Tekst: "x"}}}
	}
	const vik, moe = "Vik, Anne", "Per Moe"
	b.egne = prøvekatalog(t,
		// nemner grunnboki, med anna teiknsetjing og undertittel
		bok("road", vik, "The Long Road", "en", "Den lange. Vegen!"),
		bok("vegen", "Anne Vik", "Den lange vegen", "nb", ""),
		bok("power", moe, "Krafti i vatnet", "nb",
			"The Power of Water. A Guide"),
		bok("water", moe, "The Power of Water", "en", ""),
		// nemner henne ikkje
		bok("glad", vik, "Glad Søndag", "nb", ""),
		bok("glade", vik, "Gladë. Søndag", "en", ""),
		// tvo umsetjingar, og grunnboki vantar
		bok("sea-en", moe, "The Sea", "en", "Havet"),
		bok("sea-nn", moe, "Sjøen", "nn", "Havet"),
		// den amerikanske utgaava heiter noko anna
		bok("stone", "J. K. Rowling", "Harry Potter and the Sorcerer's Stone",
			"en", ""),
		bok("stein", "J.K. Rowling", "Harry Potter og de vises stein", "nb",
			"Harry Potter and the Philosopher’s Stone"),
		// same maalet, eit anna band, ein annan forfattar, for stutt
		bok("h1", moe, "Handbok i saum 1", "nb", ""),
		bok("h2", moe, "Handbok i saum 2", "en", ""),
		bok("h3", moe, "Handbok i saun 1", "nb", ""),
		bok("annan", "Ola Bø", "Glad Søndag", "en", "Den lange vegen"),
		bok("v1", moe, "Skrifter i samling: Band 1", "nb",
			"Collected Works: Volume 1"),
		bok("v2", moe, "Skrifter i samling: Band 2", "nb",
			"Collected Works: Volume 2"),
		bok("elg", moe, "Elgen", "nb", ""),
		bok("ulg", moe, "Ulgen", "en", ""))
	var got []string
	for _, v := range b.hylla().verk {
		if len(v.Utgaavor) == 0 {
			continue
		}
		var ids []string
		for _, u := range v.Utgaavor {
			ids = append(ids, u.Id)
			if u.work != v.work {
				t.Errorf("%s: work %s", u.Id, u.work)
			}
		}
		got = append(got, v.Tittel+": "+strings.Join(ids, " "))
	}
	slices.Sort(got)
	want := []string{"Den lange vegen: vegen road", "Glad Søndag: glad glade",
		"Harry Potter and the Sorcerer's Stone: stone stein",
		"Sjøen: sea-nn sea-en", "The Power of Water: water power"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}
