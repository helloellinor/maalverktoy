package main

import (
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Her bur samanlikningstabellen: same bøygningsslot på tvers av maali, so
// ein ser med ein gong at nynorsk «boki» svarar til svensk «boken» og
// dansk «bogen», og at fleirtalet skil lag.
//
// Kvar kjelda merkjer formerne sine paa sin eigen maate — ordbanken med
// ordmerke («eint bu»), svenskarne med tabellrubrikkar («Singular» +
// «bestämd form»), danskarne med ei bitmaske. Alle tri vert omsette til
// slottane nedanfor, og fyrst daa kann dei stillast attmed kvarandre.

type ordklassa int

const (
	klasseUkjend ordklassa = iota
	klasseNamnord
	klasseGjerningord
	klasseKjenneord
	// Biordi grada seg som kjenneordi — «ofte, oftare, oftast» — men dei
	// er ikkje kjenneord, og stod dei som det, sa tabellen at «ofte»
	// boeygjer seg etter kjoen og tal. Det gjer han ikkje.
	klasseBiord
	// Av smaaordi er det pronomen og determinativ som bøygjer seg;
	// dei hine hev tydingar som alle andre. Namni er arbeidsnamn; dei norske kjem sidan.
	klassePronomen
	klassePreposisjon
	klasseBindeord
	klasseDeterminativ
	klasseInterjeksjon
	// Faste uttrykk hev sin eigen artikkel i ordbøkene.no, og bøygjer
	// seg ikkje.
	klasseUttrykk
)

func (k ordklassa) namn() string {
	switch k {
	case klasseNamnord:
		return "namnord"
	case klasseGjerningord:
		return "gjerningord"
	case klasseKjenneord:
		return "kjenneord"
	case klasseBiord:
		return "biord"
	case klassePronomen:
		return "pronomen"
	case klassePreposisjon:
		return "preposisjon"
	case klasseBindeord:
		return "bindeord"
	case klasseDeterminativ:
		return "determinativ"
	case klasseInterjeksjon:
		return "interjeksjon"
	case klasseUttrykk:
		return "uttrykk"
	default:
		return ""
	}
}

type slot int

const (
	slotUkjend slot = iota

	// namnord — dei fire fyrste er nominativ, som er den einaste formi
	// dei moderne maali hava. Kasusslottane under er for norrønt og
	// islandsk, og radi deira kjem berre fram naar noko fyller deim.
	eintUb
	eintBu
	fleirUb
	fleirBu

	akkEintUb
	akkEintBu
	akkFleirUb
	akkFleirBu

	datEintUb
	datEintBu
	datFleirUb
	datFleirBu

	genEintUb
	genEintBu
	genFleirUb
	genFleirBu

	// gjerningord — dei fem fyrste er dei formerne dei moderne norske
	// maali hava, og dei er samanlikningsradene: alle maali fylla deim.
	infinitiv
	presens
	preteritum
	perfPart
	imperativ

	// Norrønt og islandsk bøygja verbet i person og tal, og hava ein
	// konjunktiv (viðtengingarháttur) attaat. Slottane under er for deim.
	//
	// Dei stend *under* samanlikningsradene og ikkje i staden for deim:
	// norsk hev éi notidsform, islandsk hev seks, og skulle dei seks
	// taka yver radi, kunde ein ikkje lenger lesa «gjeng» mot «gengur»
	// vassrett. Difor fyller islandsk baade «presens» (med 3. eintal,
	// den formi som svarar til den norske) og heile paradigmet under.
	//
	// Som med kasusradene til namnordi: dei koma berre fram naar noko
	// fyller deim, so ein norsk tabell ser ut som fyrr.
	supinum
	presPart

	pres1Eint
	pres2Eint
	pres3Eint
	pres1Fleir
	pres2Fleir
	pres3Fleir

	pret1Eint
	pret2Eint
	pret3Eint
	pret1Fleir
	pret2Fleir
	pret3Fleir

	konjPres1Eint
	konjPres2Eint
	konjPres3Eint
	konjPres1Fleir
	konjPres2Fleir
	konjPres3Fleir

	konjPret1Eint
	konjPret2Eint
	konjPret3Eint
	konjPret1Fleir
	konjPret2Fleir
	konjPret3Fleir

	// kjenneord
	positiv
	komparativ
	superlativ

	// Samsvarsbøygjingi, som kjenneord og determinativ deler: «god,
	// godt, gode» og «min, mi, mitt, mine». Hjaa kjenneordi er hankjønet
	// sjølve grunnformi, og stend i «positiv».
	samHankjoen
	samHokjoen
	samInkjekjoen
	samFleirtal
	samBunde

	// pronomen
	nominativ
	akkusativ
)

// slotNamn er radoverskrifterne i tabellen.
var slotNamn = map[slot]string{
	eintUb:     "eintal ubunde",
	eintBu:     "eintal bunde",
	fleirUb:    "fleirtal ubunde",
	fleirBu:    "fleirtal bunde",
	akkEintUb:  "akkusativ eint. ub.",
	akkEintBu:  "akkusativ eint. bu.",
	akkFleirUb: "akkusativ fl. ub.",
	akkFleirBu: "akkusativ fl. bu.",
	datEintUb:  "dativ eint. ub.",
	datEintBu:  "dativ eint. bu.",
	datFleirUb: "dativ fl. ub.",
	datFleirBu: "dativ fl. bu.",
	genEintUb:  "genitiv eint. ub.",
	genEintBu:  "genitiv eint. bu.",
	genFleirUb: "genitiv fl. ub.",
	genFleirBu: "genitiv fl. bu.",
	infinitiv:  "infinitiv",
	presens:    "presens",
	preteritum: "preteritum",
	perfPart:   "perfektum partisipp",
	imperativ:  "imperativ",
	supinum:    "supinum",
	presPart:   "presens partisipp",

	// Personformerne stend med pronomeni attaat. Det er soleis eit
	// paradigme vert lært, og det er lettare aa lesa enn «1. eint.».
	pres1Eint:  "notid  eg",
	pres2Eint:  "notid  du",
	pres3Eint:  "notid  han",
	pres1Fleir: "notid  me",
	pres2Fleir: "notid  de",
	pres3Fleir: "notid  dei",

	pret1Eint:  "fortid  eg",
	pret2Eint:  "fortid  du",
	pret3Eint:  "fortid  han",
	pret1Fleir: "fortid  me",
	pret2Fleir: "fortid  de",
	pret3Fleir: "fortid  dei",

	konjPres1Eint:  "konj. notid  eg",
	konjPres2Eint:  "konj. notid  du",
	konjPres3Eint:  "konj. notid  han",
	konjPres1Fleir: "konj. notid  me",
	konjPres2Fleir: "konj. notid  de",
	konjPres3Fleir: "konj. notid  dei",

	konjPret1Eint:  "konj. fortid  eg",
	konjPret2Eint:  "konj. fortid  du",
	konjPret3Eint:  "konj. fortid  han",
	konjPret1Fleir: "konj. fortid  me",
	konjPret2Fleir: "konj. fortid  de",
	konjPret3Fleir: "konj. fortid  dei",

	positiv:    "positiv",
	komparativ: "komparativ",
	superlativ: "superlativ",

	samHankjoen:   "hankjøn",
	samHokjoen:    "hokjøn",
	samInkjekjoen: "inkjekjøn",
	samFleirtal:   "fleirtal",
	samBunde:      "bunde form",

	nominativ: "nominativ",
	akkusativ: "akkusativ",
}

// slotRekkja er kva radar tabellen hev, og i kva rekkjefylgd, for kvar
// ordklassa.
var slotRekkja = map[ordklassa][]slot{
	klasseNamnord: {
		eintUb, eintBu, fleirUb, fleirBu,
		akkEintUb, akkEintBu, akkFleirUb, akkFleirBu,
		datEintUb, datEintBu, datFleirUb, datFleirBu,
		genEintUb, genEintBu, genFleirUb, genFleirBu,
	},
	klasseGjerningord: {
		infinitiv, presens, preteritum, perfPart, imperativ,
		supinum, presPart,
		pres1Eint, pres2Eint, pres3Eint, pres1Fleir, pres2Fleir, pres3Fleir,
		pret1Eint, pret2Eint, pret3Eint, pret1Fleir, pret2Fleir, pret3Fleir,
		konjPres1Eint, konjPres2Eint, konjPres3Eint,
		konjPres1Fleir, konjPres2Fleir, konjPres3Fleir,
		konjPret1Eint, konjPret2Eint, konjPret3Eint,
		konjPret1Fleir, konjPret2Fleir, konjPret3Fleir,
	},
	klasseKjenneord: {
		positiv, samHokjoen, samInkjekjoen, samBunde, samFleirtal,
		komparativ, superlativ,
	},
	klassePronomen: {nominativ, akkusativ},
	klasseDeterminativ: {
		samHankjoen, samHokjoen, samInkjekjoen, samBunde, samFleirtal,
		komparativ, superlativ, // «mange, fleire, flest»
	},
	// Berre gradboeygjingi: biordet hev ikkje kjoen og tal.
	klasseBiord: {positiv, komparativ, superlativ},
}

// samsvar gjev rutene til eit ord som rettar seg etter namnordet. Alle
// kjeldone hev dei same fire merki, berre med kvar sine namn.
func samsvar(k ordklassa, hokjoen, inkjekjoen, bunde, fleir bool) slot {
	switch {
	case fleir:
		return samFleirtal
	case bunde:
		return samBunde
	case inkjekjoen:
		return samInkjekjoen
	case hokjoen:
		return samHokjoen
	case k == klasseKjenneord:
		return positiv
	}
	return samHankjoen
}

// ---- teikning i terminalen ----

// teiknMatrise set matrisa upp med strekar. Nettsida teiknar den same
// strukturen som <table>, so dei tvo visingarne kunna ikkje koma i utakt.
func teiknMatrise(m Matrise) []string {
	hovud := []string{m.Klasse}
	for _, k := range m.Kolonnor {
		h := k.Vis
		if h == "" {
			h = k.Maal
		}
		if k.Lemma != "" {
			h += "  " + k.Lemma + k.Merke
		}
		// Ei spalta som kjem av ei anna rot enn jamføringsmaalet er ikkje
		// sikkert det same ordet. Stjerna segjer det; rota stend under.
		if k.Framand {
			h += " ✳"
		}
		hovud = append(hovud, h)
	}

	// Cellorne lyt klippast so heile matrisa fær rom paa skjermen. Merkja
	// stend fyrst og er smal; det som er att, vert delt likt millom maali.
	merkeBreidd := 0
	for _, r := range m.Radar {
		if n := utf8.RuneCountInString(r.Namn); n > merkeBreidd {
			merkeBreidd = n
		}
	}
	att := skjermBreidd() - merkeBreidd - 3*(len(m.Kolonnor)+1) - 2
	perKolonna := att / max(1, len(m.Kolonnor))
	if perKolonna < 12 {
		perKolonna = 12
	}
	if perKolonna > 46 {
		perKolonna = 46
	}

	celler := [][]string{hovud}
	for _, r := range m.Radar {
		rad := []string{r.Namn}
		for _, c := range r.Ruter {
			rad = append(rad, avkort(c.Tekst, perKolonna))
		}
		celler = append(celler, rad)
	}

	breidd := make([]int, len(hovud))
	for _, rad := range celler {
		for i, c := range rad {
			if i < len(breidd) {
				if n := utf8.RuneCountInString(c); n > breidd[i] {
					breidd[i] = n
				}
			}
		}
	}

	var ut []string
	ut = append(ut, kant("┌", "┬", "┐", breidd))
	ut = append(ut, radLinje(celler[0], breidd, true))
	ut = append(ut, kant("├", "┼", "┤", breidd))
	for i, rad := range celler[1:] {
		// Ein tynn skiljestrek der bolken skifter, so auga finn att kvar
		// bøygningi sluttar og tydingarne byrja.
		if i > 0 && m.Radar[i].Bolk != m.Radar[i-1].Bolk {
			ut = append(ut, kant("├", "┼", "┤", breidd))
		}
		ut = append(ut, radLinje(rad, breidd, false))
	}
	ut = append(ut, kant("└", "┴", "┘", breidd))
	return ut
}

// formTabell teiknar samanlikningi. Berre bøygningi — tyding og døme er
// bruk, og dei stend uavkorta under kvar kjelda lenger nede. Ei matrisa
// som ogso ber tri tydingsrader og tvo dømerader vert tvo skjermar lang,
// og daa ser ein ikkje det ho var laga for: formerne, side um side.
func formTabell(ord, jamfor string, alle []Uppslag, knippen []Knippe) []string {
	var ut []string
	framand := false
	for _, m := range byggMatriser(ord, jamfor, alle, knippen) {
		m.Radar = m.Boygningsradar()
		if len(m.Radar) == 0 {
			continue
		}
		if len(ut) > 0 {
			ut = append(ut, "")
		}
		for _, k := range m.Kolonnor {
			if k.Framand {
				framand = true
			}
		}
		ut = append(ut, teiknMatrise(m)...)
		if len(m.Utelatne) > 0 {
			ut = append(ut, dim("  utanfor samanlikningi: "+strings.Join(m.Utelatne, ", ")+" — anna uppslagsord"))
		}
	}
	if framand {
		ut = append(ut, "", dim("✳ = anna rot enn "+jamfor+" — ikkje sikkert same ordet"))
	}
	return ut
}

// skjermBreidd gjev kor breid terminalen er. COLUMNS er det einaste
// haldepunktet me hava utan aa draga inn eit framandt bibliotek; er han
// ikkje sett, tek me ei rimeleg breidd.
func skjermBreidd() int {
	if s := os.Getenv("COLUMNS"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 40 {
			return n
		}
	}
	return 120
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func kant(venstre, midt, høgre string, breidd []int) string {
	var b strings.Builder
	b.WriteString(dim(venstre))
	for i, n := range breidd {
		if i > 0 {
			b.WriteString(dim(midt))
		}
		b.WriteString(dim(strings.Repeat("─", n+2)))
	}
	b.WriteString(dim(høgre))
	return b.String()
}

func radLinje(rad []string, breidd []int, erHovud bool) string {
	var b strings.Builder
	b.WriteString(dim("│"))
	for i, c := range rad {
		fyll := breidd[i] - utf8.RuneCountInString(c)
		tekst := c
		switch {
		case erHovud && c != "":
			tekst = feit(c)
		case i == 0 && c != "":
			tekst = dim(c)
		}
		b.WriteString(" " + tekst + strings.Repeat(" ", fyll) + " ")
		b.WriteString(dim("│"))
	}
	return b.String()
}

func sorterEtterRang(v []Uppslag) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j].rang < v[j-1].rang; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}
