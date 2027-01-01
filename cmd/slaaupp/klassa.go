package main

import "strings"

// klassetavla er namni kjeldone hev paa ordklassone: ordbøkene.no og NAOB
// paa norsk, Svenska Akademien paa svensk, Wiktionary og DanNet paa
// engelsk, Norsk Ordbank og Zoëga stytte. Alle les den same tavla, so ei
// klassa ikkje kverv i éi kjelda og stend i ei onnor.
var klassetavla = map[string]ordklassa{
	"substantiv":  klasseNamnord,
	"noun":        klasseNamnord,
	"proper noun": klasseNamnord,
	"subst":       klasseNamnord,
	"namnord":     klasseNamnord,
	"eigennamn":   klasseNamnord,

	"verb":        klasseGjerningord,
	"gjerningord": klasseGjerningord,

	"adjektiv":  klasseKjenneord,
	"adjective": klasseKjenneord,
	"adj":       klasseKjenneord,
	"kjenneord": klasseKjenneord,

	"adverb": klasseBiord,
	"adv":    klasseBiord,
	"adv.":   klasseBiord,
	"biord":  klasseBiord,
	"bioord": klasseBiord, // soleis i Aasen-fila

	"pronomen": klassePronomen,
	"pronoun":  klassePronomen,
	"pron.":    klassePronomen,

	"preposisjon": klassePreposisjon,
	"preposition": klassePreposisjon,
	"prep.":       klassePreposisjon,

	"bindeord":       klasseBindeord,
	"konjunksjon":    klasseBindeord,
	"subjunksjon":    klasseBindeord,
	"konjunktion":    klasseBindeord,
	"subjunktion":    klasseBindeord,
	"infinitivmärke": klasseBindeord,
	// Merket «å». Ordbokapi skriv det med s.
	"infinitivsmerke": klasseBindeord,
	"infinitivmerke":  klasseBindeord,
	"conjunction":     klasseBindeord,
	"conj.":           klasseBindeord,

	// Talordi er determinativ i dei norske ordbøkene.
	"determinativ": klasseDeterminativ,
	"determiner":   klasseDeterminativ,
	"article":      klasseDeterminativ,
	"artikel":      klasseDeterminativ,
	"räkneord":     klasseDeterminativ,
	"talord":       klasseDeterminativ,
	"numeral":      klasseDeterminativ,
	"numb.":        klasseDeterminativ,

	"interjeksjon": klasseInterjeksjon,
	"interjektion": klasseInterjeksjon,
	"interjection": klasseInterjeksjon,
	"interj.":      klasseInterjeksjon,

	"uttrykk": klasseUttrykk,
}

// lesKlassa gjev klassa eit slikt namn stend for.
func lesKlassa(s string) ordklassa {
	return klassetavla[strings.ToLower(strings.TrimSpace(s))]
}
