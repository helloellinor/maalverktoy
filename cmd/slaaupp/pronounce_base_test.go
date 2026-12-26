package main

import (
	"context"
	"testing"
)

// «dukker»: NAOB answered with a noun, the verb has no pronunciation,
// and the word bank knows the base form. NAOB is asked for «dukke»
// and only the verb is kept.
func TestAddBasePronunciation(t *testing.T) {
	asked := ""
	naob := kjelde{namn: "naob",
		sok: func(_ context.Context, ord string) (Svar, error) {
			asked = ord
			return Svar{Kjelde: "naob", Uppslag: []Uppslag{
				{Lemma: "dukke", Klassa: klasseGjerningord,
					Uttale: "[du`k:ə]"},
				{Lemma: "dukke", Klassa: klasseNamnord,
					Uttale: "[do`k:ə]"},
			}}, nil
		}}
	svar := []Svar{
		{Kjelde: "ordbank", Grunnformer: []string{"dukke"}},
		{Kjelde: "ordbokapi", Uppslag: []Uppslag{
			{Lemma: "dukker", Klassa: klasseGjerningord},
			{Lemma: "dukker", Klassa: klasseNamnord},
		}},
		{Kjelde: "naob", Uppslag: []Uppslag{
			{Lemma: "dukker", Klassa: klasseNamnord,
				Uttale: "[du`k:ər]"},
		}},
	}
	addBasePronunciation(context.Background(), []kjelde{naob}, svar,
		"dukker")
	if asked != "dukke" {
		t.Fatalf("asked NAOB for %q, want dukke", asked)
	}
	got := svar[2].Uppslag
	if len(got) != 2 || got[1].Klassa != klasseGjerningord ||
		got[1].Uttale != "[du`k:ə]" {
		t.Fatalf("NAOB uppslag: %+v", got)
	}
}

// A word whose classes all have a pronunciation costs no request.
func TestAddBasePronunciationNotNeeded(t *testing.T) {
	naob := kjelde{namn: "naob",
		sok: func(context.Context, string) (Svar, error) {
			t.Fatal("NAOB was asked")
			return Svar{}, nil
		}}
	svar := []Svar{
		{Kjelde: "ordbank", Grunnformer: []string{"nese"}},
		{Kjelde: "naob", Uppslag: []Uppslag{
			{Lemma: "nese", Klassa: klasseNamnord,
				Uttale: "[ne:`sə]"},
		}},
	}
	addBasePronunciation(context.Background(), []kjelde{naob}, svar,
		"nesa")
}
