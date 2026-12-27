package inflection

import (
	_ "embed" // feminine.txt
	"strings"
	"unicode/utf8"
)

// The plurals the words had in Old Norse, for those that may have both -ar
// and -er today. A word that is not here gets -ar when it is masculine and
// -er when it is feminine. Compounds go by their last part, so a word that
// only looks like one («klegg» and «egg») must not come in here.
//
// Most are from Zoëga's dictionary (1910). It does not print the plural of
// every word; the second part of each list is written by hand.
var plurals = words("er", `
	bekk belg benk bog brest dreng drikk flekk gjest gris hegg kvern kvist
	legg lem let lott lut mon månad rett rygg sau sed sekk serk stad streng
	tveng tått vegg ven veng vev øyk

	dane egd håløyg kven nad sygn trønder
`, "ar", `
	erm galder gyger hei helg kleiv lever merr myr møy never reim rim øks
	øy øyr

	elv gimmer herd mjødm røy røys
`)

// eVerbs had no -a- in the past in Old Norse, like «feste, festi», and may
// be inflected both ways today. The others are like «kasta, kastaði».
var eVerbs = words("e", `
	andstemne beite bie breste bregde brette brydde brøyte byste dønne
	egne elte feste flytte frette gane gape gifte gine gjelde gjerde
	glefse gyrde hefte hemne herde herme heve kippe kvelve kysse leie
	leike lute lyfte lyste lyte meie melte miste negle pryde rette riste
	segle skake skave skifte skjefte skygne slette snerte spare sprette
	stemne sterte stytte stønne svelte trylle tryste trøyste tynne tørste
	veite veive velte verje ydde

	mylde trette tryggje
`)

func words(pairs ...string) map[string]string {
	out := map[string]string{}
	for i := 0; i < len(pairs); i += 2 {
		for _, w := range strings.Fields(pairs[i+1]) {
			out[w] = pairs[i]
		}
	}
	return out
}

// lastPart finds a word, or the longest last part of it that is there and
// has at least two letters before it.
func lastPart(list map[string]string, word string, least int) string {
	if v := list[word]; v != "" {
		return v
	}
	for i := range word {
		if utf8.RuneCountInString(word[:i]) >= 2 &&
			utf8.RuneCountInString(word[i:]) >= least {
			if v := list[word[i:]]; v != "" {
				return v
			}
		}
	}
	return ""
}

// feminine.txt has the Bokmål words that are only feminine in Nynorsk, as
// short as it can be: a compound goes by its last part, and stands there
// itself only when that is wrong, with a minus when it is not feminine.
// go run ./internal/inflection/make writes it.
//
//go:embed feminine.txt
var feminineText string

var feminine = func() map[string]string {
	out := map[string]string{}
	for _, w := range strings.Fields(feminineText) {
		if rest, no := strings.CutPrefix(w, "-"); no {
			out[rest] = "no"
		} else {
			out[w] = "yes"
		}
	}
	return out
}()

// Feminine says if a Bokmål word that may be both usually has -a: «jenta»
// and «boka», but «klassen». It is so for the words that are only feminine
// in Nynorsk, except those like «regning», «stasjon» and «frihet».
func Feminine(word string) bool {
	return FeminineIn(feminine, word)
}

// FeminineIn looks in a list as it is being made.
func FeminineIn(list map[string]string, word string) bool {
	for _, e := range []string{"ing", "sjon", "het"} {
		if strings.HasSuffix(word, e) {
			return false
		}
	}
	return lastPart(list, word, 3) == "yes"
}
