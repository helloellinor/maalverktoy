package norront

import (
	"sort"
	"strings"
)

// Where a compound is joined, the second part is read as a word of its
// own: f stays f, g stays hard, and the part has a lesser stress. The
// spelling does not show the join, so the compounds are listed here,
// checked by hand. Each entry is the beginning that all forms of the word
// share, with a hyphen at every join.
//
// Compounds joined before h or þ need no entry: those letters only stand
// first in a part, so splitLetters finds the join.
var compoundStems = strings.Fields(`
af-glap af-ráð al-skjót al-snot al-svið al-vald aldr-dag aldr-lag aldr-nar
aldr-treg and-skot auga-brag aur-vang á-mátt ár-dag ár-sán ás-garð ás-við
baug-eið bautar-stein beð-mál bit-sótt bjór-sal bog-lim bǫl-verk borð-vegg
bróður-ban eikin-skjald ein-nætt eitr-dal eitr-drop endr-gef ey-vit eyra-rún
fagr-rauð fen-sal fen-sǫl fé-lag fimbul-famb fimbul-ljóð fimbul-tý fjǫl-kunn
fjǫl-kyn fjǫr-lag fjǫr-lǫg flaum-slit flá-ráð folk-víg for-mæl fram-gen
gagn-veg galg-við gaman-rún gand-alf geir-skǫg gim-lé ginn-reg gjallar-horn
gǫr-vall gǫr-vell gǫr-vǫll grjót-bjǫrg gull-veig gullin-bur gullin-kamb
gunn-lað gunn-lǫð harm-flaug haug-spor haust-grím há-timbr hálf-brunn
heið-van heið-vǫn heil-ynd heim-dall heim-dǫll heim-stað heim-stǫð
heimis-garð heipt-mǫg hel-veg her-fað her-fǫð herja-fað herja-fǫð himin-jað
himin-jǫð hlaut-við hlé-vang horn-bor hot-vetn hór-dóm hrað-mæl hring-leg
hropta-tý hug-brigð hvera-lund hví-vetn hvít-arm hý-róg ið-gjald ið-gjǫld
iða-vell iða-vǫll iðja-grǿn í-við jafn-spak jafn-spǫk járn-við jǫrmun-gan
jǫru-vall jǫru-vell jǫru-vǫll jǫtun-móð lang-nið lang-vin líkn-fast
líkn-fǫst líkn-staf líkn-stǫf líknar-gald líknar-gǫld lodd-fáfn lost-fag
lost-fǫg læ-gjarn læ-gjǫrn mann-lík mann-vit marg-fróð meðal-snot megin-dóm
mein-svar mið-garð mistil-tein mímis-brunn mjǫð-vitn mjǫt-við morð-varg
morð-vǫrg móð-sogn nagl-far ná-strand ná-strǫnd nið-fǫl niða-fjall
niða-fjǫll niða-vell niða-vǫll nyt-sam ný-fell ný-ráð of-blót of-drykk of-só
of-var ofr-ǫlv ǫr-lag ǫr-lǫg orð-stír ó-auð ó-beð ó-brigð ó-brydd ó-dæl
ó-gǫr ó-góð ó-gót ó-kóln ó-kunn ó-kvíðn ó-kynn ó-laga ó-lif ó-minni ó-ný
ó-sán ó-sen ó-sjald ó-skap ó-skǫp ó-snjal ó-snot ó-svið ó-svin ó-vin ó-vís
óð-rer óð-rør ráð-snot ráð-spak ráð-spǫk ráð-svið regin-kunn rót-laus
røk-stól sal-drótt sess-mǫg sig-fað sig-fǫð sig-tív sig-topt sjalf-ráð
skalm-ald skalm-ǫld ská-fið skegg-ald skegg-ǫld skepti-smið skó-smið
sorga-full sorga-laus sól-hvít sól-skin sót-rauð stað-laus stein-dur
stein-dyr stjórn-laus taug-rept tré-mann tré-menn tré-mǫnn tún-rið tvé-vetr
undr-sam upp-lok urðar-brunn val-dýr val-fað val-fǫð val-kyr val-tív
varg-ald varg-ǫld vá-lynd veg-nest vegg-berg vel-spá viðr-gef vil-mæl
vin-skap vind-ald vind-alf vind-ǫld virgil-ná víg-djarf víg-djǫrf víg-drótt
víg-spá víl-mag víl-mǫg víl-stíg ygg-drasil þá-fjall þá-fjǫll þjóð-lað
þjóð-rer þjóð-rør þurr-fjall þurr-fjǫll ør-lag ør-lǫg ør-lǫg-laus
`)

// stems maps the beginning without hyphens to the hyphenated one, and
// stemOrder has the longest first.
var stems, stemOrder = func() (map[string]string, []string) {
	m, order := map[string]string{}, []string{}
	for _, s := range compoundStems {
		plain := strings.ReplaceAll(s, "-", "")
		m[plain] = s
		order = append(order, plain)
	}
	sort.SliceStable(order, func(i, j int) bool {
		return len(order[i]) > len(order[j])
	})
	return m, order
}()

// split divides a word into the parts of a compound.
func split(word string) []string {
	for _, plain := range stemOrder {
		if strings.HasPrefix(word, plain) {
			word = stems[plain] + word[len(plain):]
			break
		}
	}
	return splitLetters(word)
}

// splitLetters divides at hyphens and before an h or þ inside the word.
func splitLetters(word string) []string {
	var b strings.Builder
	for i, c := range word {
		if i > 0 && (c == 'h' || c == 'þ') {
			b.WriteRune('-')
		}
		b.WriteRune(c)
	}
	return strings.FieldsFunc(b.String(), func(c rune) bool {
		return c == '-'
	})
}
