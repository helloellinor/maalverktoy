package main

import (
	"context"
	"strings"
)

// Pronunciation for an inflected word (sak 312).
//
// A reader taps «dukker». NAOB has an article «dukker» (a noun), so it
// answers and is never asked about the verb «dukke», and the verb the
// reader is looking at comes back without a pronunciation. After the
// two ordinary rounds, addBasePronunciation asks NAOB once more, for
// the base forms the Norwegian sources resolved the word to, and keeps
// the articles of the word classes that still lack a pronunciation.

// maxBaseForms bounds the extra requests for one word.
const maxBaseForms = 2

// addBasePronunciation appends NAOB's articles for the base forms of
// ord to NAOB's answer in svar, for word classes that have none yet.
func addBasePronunciation(ctx context.Context, valde []kjelde,
	svar []Svar, ord string) {
	var naob *kjelde
	for i := range valde {
		if valde[i].namn == "naob" {
			naob = &valde[i]
		}
	}
	at := -1
	for i := range svar {
		if svar[i].Kjelde == "naob" {
			at = i
		}
	}
	if naob == nil || at < 0 {
		return
	}
	lacking := classesLackingPronunciation(svar)
	if len(lacking) == 0 {
		return
	}
	for _, form := range norwegianBaseForms(svar, ord) {
		if ctx.Err() != nil {
			return
		}
		s, err := naob.sok(ctx, form)
		if err != nil {
			continue
		}
		for _, u := range s.Uppslag {
			if u.Uttale == "" || !lacking[u.Klassa] ||
				!likeOrd(u.Lemma, form) {
				continue
			}
			svar[at].Uppslag = append(svar[at].Uppslag, u)
			delete(lacking, u.Klassa)
		}
	}
}

// classesLackingPronunciation gives the word classes the Norwegian
// sources found for the word, less those that already have a
// pronunciation from some source.
func classesLackingPronunciation(svar []Svar) map[ordklassa]bool {
	lacking := map[ordklassa]bool{}
	has := map[ordklassa]bool{}
	for _, s := range svar {
		if maalgruppa(s.Kjelde) != "norsk" {
			continue
		}
		for _, u := range s.Uppslag {
			if u.Klassa == klasseUkjend {
				continue
			}
			lacking[u.Klassa] = true
			if u.Uttale != "" {
				has[u.Klassa] = true
			}
		}
	}
	for k := range has {
		delete(lacking, k)
	}
	return lacking
}

// norwegianBaseForms gives the base forms the Norwegian sources
// resolved ord to, without ord itself, at most maxBaseForms of them.
func norwegianBaseForms(svar []Svar, ord string) []string {
	var forms []string
	seen := map[string]bool{}
	for _, s := range svar {
		if maalgruppa(s.Kjelde) != "norsk" {
			continue
		}
		for _, f := range s.Grunnformer {
			key := strings.ToLower(strings.TrimSpace(f))
			if key == "" || seen[key] || likeOrd(f, ord) {
				continue
			}
			seen[key] = true
			forms = append(forms, f)
			if len(forms) == maxBaseForms {
				return forms
			}
		}
	}
	return forms
}
