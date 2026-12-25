package main

import (
	"context"
	"slices"
	"sync"
)

// Dei lokale ordbøkerne svarar paa nokre faa millisekund, dei hine paa
// eit sekund eller tvo. Difor kjem sida med det som ligg paa disken
// fyrst, og ein gong til naar ordbokapi hev svara. Resten kjem i «ferdig».
// Upphavet er ikkje med her: roti vert henta fraa Wiktionary.

// snøggkjelda er den nettkjelda som er verd ei sida for seg sjølv: ho
// svarar fort, og hev dei nynorske tydingarne.
const snøggkjelda = "ordbokapi"

type fyrst struct {
	ctx   context.Context
	valde []kjelde
	ord   string
	syn   func([]Svar)

	sync.Mutex
	lokale map[string]bool
	inne   []Svar
	att    int // lokale kjeldor som ikkje hev svara
}

func nyFyrst(ctx context.Context, valde []kjelde, ord string,
	syn func([]Svar)) *fyrst {
	f := &fyrst{ctx: ctx, valde: valde, ord: ord, syn: syn,
		lokale: map[string]bool{}}
	for _, k := range valde {
		if !k.nett && k.kviler == "" {
			f.lokale[k.namn] = true
			f.att++
		}
	}
	return f
}

// svara tek imot svaret fraa ei kjelda, og syner sida naar det er noko
// nytt aa syna. Kjelda ventar til sida er send, so ingen annan rører
// svari so lenge.
func (f *fyrst) svara(s Svar) {
	f.Lock()
	defer f.Unlock()
	f.inne = append(f.inne, s)
	if f.lokale[s.Kjelde] {
		f.att--
	} else if s.Kjelde != snøggkjelda || len(s.Bolkar) == 0 {
		return
	}
	// Er alle inne, kjem heile sida straks.
	if f.att > 0 || len(f.inne) == len(f.valde) {
		return
	}
	var valde []kjelde
	inne := append(slices.Clone(f.inne), f.fraaDisken()...)
	svar := iRekkja(f.valde, inne...)
	for _, s := range svar {
		for _, k := range f.valde {
			if k.namn == s.Kjelde {
				valde = append(valde, k)
			}
		}
	}
	andreUmgangen(f.ctx, valde, svar, f.ord, func(kjelde, _ string) bool {
		return f.lokale[kjelde]
	})
	f.syn(svar)
}

// fraaDisken gjev det nettkjeldone kann svara utan nett, naar dei ikkje
// hev svara enno.
func (f *fyrst) fraaDisken() []Svar {
	var ut []Svar
	for _, k := range f.valde {
		if !k.nett || k.sokDisk == nil ||
			slices.ContainsFunc(f.inne, func(s Svar) bool {
				return s.Kjelde == k.namn
			}) {
			continue
		}
		s, err := k.sokDisk(f.ctx, f.ord)
		if err == nil && len(s.Bolkar) > 0 {
			s.Kjelde, s.Tittel = k.namn, k.tittel
			ut = append(ut, s)
		}
	}
	return ut
}

// hevKort segjer um det er noka tyding aa lesa paa sida. Bøygningi
// aaleine er ikkje verd aa syna fyre resten.
func hevKort(matriser []Matrise) bool {
	for _, m := range matriser {
		if m.Tydingsnett() != nil {
			return true
		}
	}
	return false
}
