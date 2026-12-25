package main

// Kva uppslag som verkeleg svarar paa ordet ein trykte paa. Ei ordbok
// kann finna ordet midt i eit sitat i ein heilt annan artikkel, og daa
// skal artikkelen ikkje standa som um han var ordet. Uppslagsordet, ein
// skrivemaate av det eller ei bøygd form som stend der, lyt vera ordet.

import (
	"context"
	"regexp"
	"slices"
	"strings"
)

// likeOrd er jamnt, men «aa» og «å» er same bokstaven.
func likeOrd(a, b string) bool {
	jamn := func(s string) string {
		return strings.ReplaceAll(strings.ToLower(
			strings.TrimSpace(s)), "aa", "å")
	}
	return jamn(a) == jamn(b)
}

func finstLikt(alle []string, ord string) bool {
	for _, f := range alle {
		if likeOrd(f, ord) {
			return true
		}
	}
	return false
}

var (
	naobOppslag = regexp.MustCompile(
		`(?is)<span[^>]*class="oppslagsord"[^>]*>(.*?)</span>`)
	naobVariant = regexp.MustCompile(
		`(?is)<span[^>]*class="variant"[^>]*>(.*?)</span>`)
	naobForm = regexp.MustCompile(`(?is)<(?:span|div)[^>]*class="` +
		`[^"]*\bboeyningsform(?:-i-skjema)?[ "][^>]*>` +
		`(.*?)</(?:span|div)>`)
)

// naobNamn gjev uppslagsordet paa sida, og alt ho sjølv fører som
// skrivemaatar og bøygde former av det. Ordet er tomt paa ei trefflista.
func naobNamn(h string) (ord string, former []string) {
	m := naobOppslag.FindStringSubmatch(h)
	if m == nil {
		return "", nil
	}
	ord = strings.TrimSpace(reinsHTML(m[1]))
	// Skrivemaatane stend fyre tydingane. Lenger nede er «variant» ein
	// annan ordlyd av eit uttrykk.
	hovud := h
	if i := strings.Index(h, "BETYDNING OG BRUK"); i > 0 {
		hovud = h[:i]
	}
	treff := naobVariant.FindAllStringSubmatch(hovud, -1)
	treff = append(treff, naobForm.FindAllStringSubmatch(hovud, -1)...)
	skil := func(r rune) bool { return strings.ContainsRune(",;/|", r) }
	for _, m := range treff {
		// «gav eller ga» er tvo former i same ruta.
		t := strings.ReplaceAll(reinsHTML(m[1]), " eller ", ",")
		alle := strings.FieldsFunc(t, skil)
		for _, f := range alle {
			former = append(former, strings.TrimSpace(f))
		}
	}
	return ord, former
}

// naobSvarar segjer um sida er artikkelen um ordet. Finst ordet berre i
// teksti til ein einaste artikkel, sender naob.no ein beint dit.
func naobSvarar(h, ord string) bool {
	lemma, former := naobNamn(h)
	return likeOrd(lemma, ord) || finstLikt(former, ord)
}

// maalgruppa er maalet til ei kjelda eller eit uppslag, grovt rekna.
func maalgruppa(namn string) string {
	switch namn {
	case "dansk":
		return "dansk"
	case "svenska", "svensk", "dalin":
		return "svensk"
	case "aasen", "ordbank", "ordbokapi", "naob", "maallekken",
		"wiktionary", "Aasen", "NAOB", "nynorsk", "bokmål":
		return "norsk"
	}
	return namn
}

// andreSvar er andreUmgangen for lesaren. Der hev ordet eitt maal, og ei
// grunnform gjeld berre i maalet ho kom fraa: «meg» er ei form av «eg»,
// men det danske «eg» er eit tre. Den dansk-norske skrifti hjaa Ibsen er
// unnataket: dei danske grunnformene gjeld paa norsk òg.
func andreSvar(ctx context.Context, valde []kjelde, svar []Svar,
	ord string) {
	gjev := map[string]map[string]bool{} // maalgruppa -> grunnformer
	for _, s := range svar {
		grupper := []string{maalgruppa(s.Kjelde)}
		if grupper[0] == "dansk" {
			grupper = append(grupper, "norsk")
		}
		for _, g := range grupper {
			if gjev[g] == nil {
				gjev[g] = map[string]bool{}
			}
			for _, f := range s.Grunnformer {
				gjev[g][strings.ToLower(f)] = true
			}
		}
	}
	gjeld := func(maal, form string) bool {
		return gjev[maalgruppa(maal)][strings.ToLower(form)]
	}
	// Klassone ordet sjølv hev paa norsk og dansk. Grunnforma kann ha
	// fleire: «fór» er verbet «fare», og aldri namnordet.
	eigne := map[ordklassa]bool{}
	var tome []int
	sjoelv := map[int]bool{} // kjeldone som fann grunnformi sjølve
	for i := range svar {
		s := &svar[i]
		if g := maalgruppa(s.Kjelde); g == "norsk" || g == "dansk" {
			for _, u := range s.Uppslag {
				if maalgruppa(u.Maal) == g &&
					u.Klassa != klasseUkjend {
					eigne[u.Klassa] = true
				}
			}
		}
		s.Bolkar = slices.DeleteFunc(s.Bolkar,
			func(b Bolk) bool { return b.Nemner })
		if len(s.Bolkar) == 0 {
			tome = append(tome, i)
			sjoelv[i] = len(valde[i].eigneGrunnformer(ord)) > 0
		}
	}
	// Dei norske kjeldone spyr me berre um norske grunnformer. Dei hine
	// fører formene sine, so der ser me um ordet er med.
	fører := func(kjelde string) bool {
		return kjelde == "wiktionary" || maalgruppa(kjelde) != "norsk"
	}
	andreUmgangen(ctx, valde, svar, ord, func(k, form string) bool {
		return fører(k) || gjeld(k, form)
	})
	for _, i := range tome {
		if sjoelv[i] {
			continue
		}
		s := &svar[i]
		if !fører(s.Kjelde) {
			fann := len(s.Uppslag)
			s.Uppslag = slices.DeleteFunc(s.Uppslag,
				func(u Uppslag) bool {
					return len(eigne) > 0 &&
						!eigne[u.Klassa]
				})
			if fann > 0 && len(s.Uppslag) == 0 {
				s.Bolkar = nil
			}
			continue
		}
		s.Uppslag = slices.DeleteFunc(s.Uppslag, func(u Uppslag) bool {
			return !gjeld(u.Maal, u.Lemma) && !u.svarar(ord)
		})
		if len(s.Uppslag) == 0 && s.Kjelde != "wiktionary" {
			s.Bolkar = nil
		}
	}
}

// svarar segjer um uppslaget er ordet: grunnforma eller ei av formene.
func (u Uppslag) svarar(ord string) bool {
	if likeOrd(u.Lemma, ord) {
		return true
	}
	for _, former := range u.Former {
		if finstLikt(former, ord) {
			return true
		}
	}
	return false
}
