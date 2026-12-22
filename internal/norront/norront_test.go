package norront

import "testing"

// Headwords and forms from any Old Norse grammar or dictionary, written
// out by hand from Barnes's rules.
var spoken = map[string]string{
	"fara": "ˈfɑ.rɑ", "kalla": "ˈkɑlː.ɑ", "vitra": "ˈwit.rɑ",
	"nótt": "ˈnoːtː", "systir": "ˈsys.tir", "timbri": "ˈtim.bri",
	"dagr": "ˈdɑɣr", "gefa": "ˈɡe.vɑ", "sagt": "ˈsɑxt",
	"gløggt": "ˈɡløxt", "egg": "ˈeɡː", "hringr": "ˈhriŋɡr",
	"langt": "ˈlɑŋɡt", "banki": "ˈbɑŋ.ki", "eptir": "ˈep.tir",
	"hvass": "ˈhwɑsː", "jafn": "ˈjɑvn", "úlfr": "ˈuːlvr",
	"þurft": "ˈθurft", "offra": "ˈofː.rɑ", "lauss": "ˈlɑusː",
	"hey": "ˈhey", "bein": "ˈbein", "øx": "ˈøxs", "vaxa": "ˈwɑxs.ɑ",
	"íslenzkr": "ˈiːs.lentskr", "gnúa": "ˈɡnuː.ɑ", "hljóð": "ˈhljoːð",
	"kǫttr": "ˈkɔtːr", "ǿpa": "ˈøː.pɑ", "eyjar": "ˈey.jɑr",
	"tryggja": "ˈtryɡː.jɑ", "tryggva": "ˈtryɡː.wɑ",
	"spyrja": "ˈspyr.jɑ", "fingr": "ˈfiŋɡr", "Þórr": "ˈθoːrː",
}

func TestRead(t *testing.T) {
	for word, want := range spoken {
		w, ok := Read(word)
		if got := w.IPA(); !ok || got != want {
			t.Errorf("%s: got %s, want %s", word, got, want)
		}
	}
}

func TestCompounds(t *testing.T) {
	for word, want := range map[string]string{
		// f and g first in the second part
		"valfǫðr":  "ˈwɑlˌfɔðr",
		"miðgarðr": "ˈmiðˌɡɑrðr",
		"ógóðr":    "ˈoːˌɡoːðr",
		// n and g on each side of a join are two sounds, not ŋ
		"jǫrmungandr": "ˈjɔr.munˌɡɑndr",
		// h and þ show the join by themselves
		"jǫtunheimr": "ˈjɔ.tunˌheimr",
		"alþingi":    "ˈɑlˌθiŋɡ.i",
		// three parts
		"ørlǫglauss": "ˈørˌlɔɣˌlɑusː",
		// a hyphen in the text is a join too
		"vest-firðir": "ˈwestˌfir.ðir",
		// not a compound
		"óðinn": "ˈoː.ðinː",
	} {
		w, _ := Read(word)
		if got := w.IPA(); got != want {
			t.Errorf("%s: got %s, want %s", word, got, want)
		}
	}
}

func TestSpelling(t *testing.T) {
	a, _ := Read("o\u0328nd")
	b, _ := Read("ǪND")
	if a.IPA() != b.IPA() || a.IPA() != "ˈɔnd" {
		t.Errorf("got %s and %s", a.IPA(), b.IPA())
	}
	for _, word := range []string{"", "18", "würde", "hm", "-", "å"} {
		if w, ok := Read(word); ok {
			t.Errorf("%q: read as %s", word, w.IPA())
		}
	}
}

// Every sound must have its line in the key, and the letters of a word
// must come back whole.
func TestKeyCovers(t *testing.T) {
	words := append([]string(nil), compoundStems...)
	for w := range spoken {
		words = append(words, w)
	}
	for _, word := range words {
		w, ok := Read(word)
		if !ok {
			t.Errorf("%s: not read", word)
			continue
		}
		letters := ""
		for _, syl := range w.Syllables {
			for _, s := range syl.Sounds {
				letters += s.Letters
				e, ok := Lookup(s.Key)
				if !ok || e.Rule == "" || s.IPA == "" {
					t.Errorf("%s: no key for %+v", word, s)
				}
			}
		}
		if hyphenless := join(split(clean(word))); letters != hyphenless {
			t.Errorf("%s: letters %s", word, letters)
		}
	}
}

func join(parts []string) string {
	s := ""
	for _, p := range parts {
		s += p
	}
	return s
}

// The verses are made up for the test.
func TestScan(t *testing.T) {
	mark := func(line string, beats []Beat) string {
		out := ""
		for i, c := range []rune(line) {
			for _, b := range beats {
				if i == b.StaveStart && b.StaveEnd > i {
					out += "["
				}
				if i == b.StaveEnd && b.StaveStart < i {
					out += "]"
				}
				if i == b.Start {
					out += "*"
				}
			}
			out += string(c)
		}
		return out
	}
	poem := [][]string{
		{"Hestr rann hvítr", "um háva brú", "steinn á stóli stendr",
			"en úlfr", "í eyju sitr", "ok fiskr í fljóti"},
		// nothing rhymes, so there are no staves
		{"Bátr á sæ", "ok fugl í lundi", "maðr í skógi"},
	}
	want := [][]string{
		{"[H]*estr rann [h]v*ítr", "um [h]*áva br*ú",
			"[st]*einn á [st]*óli [st]*endr", "en [*ú]lfr",
			"í [*ey]ju s*itr", "ok [f]*iskr í [f]lj*óti"},
		{"B*átr á s*æ", "ok f*ugl í l*undi", "m*aðr í sk*ógi"},
	}
	got := Scan(poem)
	for i, lines := range poem {
		for j, l := range lines {
			if m := mark(l, got[i][j]); m != want[i][j] {
				t.Errorf("got %s, want %s", m, want[i][j])
			}
		}
	}
}

// A question has one right answer.
func TestChoices(t *testing.T) {
	for _, word := range append(compoundStems, "gløggt", "axla", "góz",
		"hvatr", "lopt", "úlfs", "ýtar", "ǿpa") {
		w, _ := Read(word)
		for _, syl := range w.Syllables {
			for _, s := range syl.Sounds {
				choices, right := Choices(s), 0
				for _, c := range choices {
					if c.Right {
						right++
					}
				}
				if len(choices) > 0 && right != 1 {
					t.Errorf("%s, %s: %v", word, s.Letters, choices)
				}
			}
		}
	}
}
