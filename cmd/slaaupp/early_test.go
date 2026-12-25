package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

// liksomkjelda svarar med éi tyding naar slepp er lati att.
func liksomkjelda(namn, maal, lemma, tyding string, nett bool,
	slepp <-chan struct{}) kjelde {
	return kjelde{namn: namn, tittel: namn, nett: nett, frist: time.Minute,
		sok: func(ctx context.Context, ord string) (Svar, error) {
			select {
			case <-slepp:
			case <-ctx.Done():
				return Svar{}, ctx.Err()
			}
			if ord != lemma {
				return Svar{}, nil
			}
			u := nyttUppslag(maal, namn, lemma, klasseNamnord, 1)
			u.leggTyding(tyding)
			return Svar{Bolkar: []Bolk{{Yverskrift: lemma}},
				Grunnformer: []string{lemma},
				Uppslag:     []Uppslag{*u}}, nil
		}}
}

func opi() chan struct{} {
	c := make(chan struct{})
	close(c)
	return c
}

// Det som ligg paa disken, kjem fyrst; so ordbokapi, og so heile sida.
func TestLokaleOrdbøkerFyrst(t *testing.T) {
	eigiVakt(t, time.Minute, time.Minute)
	t.Setenv("SLAAUPP_ISLEX", "/finst/ikkje")
	gamle := kjeldor
	t.Cleanup(func() { kjeldor = gamle })
	snøgg, sein := make(chan struct{}), make(chan struct{})
	kjeldor = []kjelde{
		liksomkjelda("aasen", "Aasen", "gvelv", "ting av tre", false,
			opi()),
		liksomkjelda("ordbokapi", "nynorsk", "gvelv", "lok av stein",
			true, snøgg),
		liksomkjelda("naob", "NAOB", "gvelv", "tak av jarn", true, sein),
	}
	straum := strøym(t, "/strom?ord=gvelv")
	hev := func(sida string, vil ...bool) {
		t.Helper()
		for i, s := range []string{"ting av tre", "lok av stein",
			"tak av jarn", `data-pending`} {
			if strings.Contains(sida, s) != vil[i] {
				t.Errorf("%q skal vera %v i: %s", s, vil[i], sida)
			}
		}
	}
	hev(fram(t, straum, "early"), true, false, false, true)
	close(snøgg)
	hev(fram(t, straum, "early"), true, true, false, true)
	close(sein)
	hev(fram(t, straum, "ferdig"), true, true, true, false)
}

// Grunnformi or ei lokal ordbok gjev den andre ho treng, utan nettet. Er
// det ingen ting aa lesa paa disken, kjem inga tidleg sida.
func TestTidlegSidaMedGrunnform(t *testing.T) {
	eigiVakt(t, time.Minute, time.Minute)
	t.Setenv("SLAAUPP_ISLEX", "/finst/ikkje")
	gamle := kjeldor
	t.Cleanup(func() { kjeldor = gamle })
	sein := make(chan struct{})
	kjeldor = []kjelde{
		liksomkjelda("aasen", "Aasen", "gvelv", "ting av tre", false,
			opi()),
		{namn: "ordbank", tittel: "ordbank", sok: func(
			_ context.Context, ord string) (Svar, error) {
			if ord != "gvelvi" {
				return Svar{}, nil
			}
			return Svar{Bolkar: []Bolk{{Yverskrift: "gvelv"}},
				Grunnformer: []string{"gvelv"}}, nil
		}},
		liksomkjelda("naob", "NAOB", "bogestein", "tak av jarn", true,
			sein),
	}
	sida := fram(t, strøym(t, "/strom?ord=gvelvi"), "early")
	if !strings.Contains(sida, "ting av tre") {
		t.Errorf("vantar Aasen: %s", sida)
	}

	straum := strøym(t, "/strom?ord=bogestein")
	close(sein)
	for h := range straum {
		if h[0] == "early" {
			t.Errorf("tidleg sida utan tyding: %s", h[1])
		}
	}
}

// Det ei nettkjelda hev paa disken, kjem med paa den tidlege sida.
func TestTidlegSidaFraaDisken(t *testing.T) {
	eigiVakt(t, time.Minute, time.Minute)
	t.Setenv("SLAAUPP_ISLEX", "/finst/ikkje")
	gamle := kjeldor
	t.Cleanup(func() { kjeldor = gamle })
	sein := make(chan struct{})
	treg := liksomkjelda("wiktionary", "Wiktionary", "gvelv",
		"fraa nettet", true, sein)
	treg.sokDisk = liksomkjelda("wiktionary", "Wiktionary", "gvelv",
		"fraa disken", false, opi()).sok
	kjeldor = []kjelde{liksomkjelda("aasen", "Aasen", "gvelv",
		"ting av tre", false, opi()), treg}
	straum := strøym(t, "/strom?ord=gvelv")
	sida := fram(t, straum, "early")
	close(sein)
	if !strings.Contains(sida, "fraa disken") {
		t.Errorf("vantar disken: %s", sida)
	}
	fram(t, straum, "ferdig")
}
