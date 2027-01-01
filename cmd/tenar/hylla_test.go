package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"aasen/internal/bok"
	"aasen/internal/epub"
	"aasen/internal/tei"
)

// prøvehylle er tri oppdikta bøker og Grammatikken.
func prøvehylle(t *testing.T) *Bibliotek {
	t.Helper()
	b := &Bibliotek{verk: &Verk{}}
	b.loadOwn(t.TempDir())
	bok := func(id, tittel, forf, aar, tekst string) *epub.Bok {
		return &epub.Bok{Id: id, Tittel: tittel, Forfattar: forf,
			Aar: aar, Maal: "nn", Kapittel: []epub.Kapittel{
				{Tittel: "Ein", Tekst: tekst},
				{Tittel: "Tvo", Tekst: tekst}}}
	}
	b.egne = prøvekatalog(t,
		bok("aa", "Åkeren", "Kari Ås", "1921", "Kråka flaug"),
		bok("b", "Båten", "Ola Bø", "1934",
			"Fyrste dagen var lang og grå"),
		bok("c", "Ærfuglen", "Ola Bø", "1938", "Han rodde"))
	return b
}

func titlar(s hylleside) string {
	var ut []string
	for _, r := range s.Bøker {
		ut = append(ut, r.Tittel)
	}
	return strings.Join(ut, ", ")
}

func TestHyllevalet(t *testing.T) {
	b := prøvehylle(t)
	for spurt, vil := range map[string]string{
		// Aa og å er same bokstaven, og han kjem sist.
		"sort=tittel":             "Båten, Ærfuglen, Åkeren",
		"sort=tittel&snu=1":       "Åkeren, Ærfuglen, Båten",
		"by=forfattar&shelf=A–B":  "Båten, Ærfuglen",
		"by=aar&shelf=1920-åra":   "Åkeren",
		"by=aar&shelf=1720-åra":   "",
		"q=aakeren":               "Åkeren",
		"q=baten":                 "Båten",
		"q=finst+ikkje":           "",
		"q=baten&by=rusk&shelf=x": "",
	} {
		q, err := url.ParseQuery("vis=liste&" + spurt)
		if err != nil {
			t.Fatal(err)
		}
		if fekk := titlar(b.hylleside(b.lesHylleval(q))); fekk != vil {
			t.Errorf("%s: %q, vil ha %q", spurt, fekk, vil)
		}
	}
}

// indeks er registeret: «A–B 2, W–Å 1».
func indeks(s hylleside) string {
	var ut []string
	for _, l := range s.Index {
		ut = append(ut, fmt.Sprint(l.Namn, " ", l.Tal))
	}
	return strings.Join(ut, ", ")
}

// Registeret syner dei same hyllone som skaapet, og berre dei leitingi
// hev bøker til. I lista styttar eit namn lista, og eit trykk til syner
// alt att.
func TestIndex(t *testing.T) {
	b := prøvehylle(t)
	for spurt, vil := range map[string]string{
		"by=collection":       "Nynorsk og norrønt 3",
		"by=forfattar":        "A–B 2, W–Å 1",
		"by=aar":              "1920-åra 1, 1930-åra 2",
		"by=language":         "Nynorsk 3",
		"by=forfattar&q=ærf":  "A–B 1",
		"by=forfattar&q=xyz":  "",
		"by=aar&shelf=A–B":    "1920-åra 1, 1930-åra 2",
		"by=forfattar&sort=x": "A–B 2, W–Å 1",
	} {
		q, _ := url.ParseQuery(spurt)
		s := b.hylleside(b.lesHylleval(q))
		if fekk := indeks(s); fekk != vil {
			t.Errorf("%s: %q, vil ha %q", spurt, fekk, vil)
		}
		for i, g := range s.Grupper {
			if l := s.Index[i]; l.Lenkja != "#"+g.Id ||
				l.Namn != g.Namn || l.Tal != len(g.Bøker) {
				t.Errorf("%s: %+v vil til %s", spurt, l,
					g.Id)
			}
		}
	}
	q, _ := url.ParseQuery("vis=liste&by=forfattar&shelf=A–B")
	s := b.hylleside(b.lesHylleval(q))
	if s.Shelf == nil || !s.Index[0].Vald || s.Index[1].Vald ||
		strings.Contains(s.Index[0].Lenkja, "shelf=") ||
		!strings.Contains(s.Index[1].Lenkja, "shelf=") {
		t.Errorf("%+v %+v", s.Shelf, s.Index)
	}
}

func TestLetterShelf(t *testing.T) {
	for namn, vil := range map[string]string{
		"Kari Berg": "A–B", "Ola Holm": "H", "Per Quist": "Q–R",
		"Eva Ås": "W–Å", "Ivar Aas": "W–Å", "Liv Øen": "W–Å",
		"Jón Ólafsson": "O–P", "Eva Émile": "E–G", "Per Zahl": "W–Å",
		"Kari Vik & Ola Berg": "T–V", "": andreForfattarar,
		"孔子": andreForfattarar} {
		if s := letterShelf(namn); s != vil {
			t.Errorf("%q: %q, vil ha %q", namn, s, vil)
		}
	}
}

// Ei bok paa tvo maal stend paa baae hyllone, og er for seg paa kvar.
func TestTwoLanguages(t *testing.T) {
	r := []*hyllerad{{hyllebok: &hyllebok{Tittel: "Katten",
		Maal: []string{"Norrønt", "Engelsk"}}},
		{hyllebok: &hyllebok{Tittel: "Hunden",
			Maal: []string{"Norrønt"}}}}
	g := shelves(r, byLanguage)
	if len(g) != 2 || g[0].Namn != "Engelsk" || len(g[0].Bøker) != 1 ||
		len(g[1].Bøker) != 2 {
		t.Fatalf("%+v", g)
	}
	g[0].set(visHylle)
	if !g[0].Bøker[0].Framme || g[1].Bøker[1].Framme {
		t.Error("boki er vend likt paa baae")
	}
}

// Det boki ikkje segjer um seg sjølv, vert ikkje gissa: ho er med under
// hylla for deim utan forfattar. Forma svarar ikkje, for ei
// lærebok kann hava mange linor som ser ut som talarnamn.
func TestUkjentSlag(t *testing.T) {
	b := &Bibliotek{verk: &Verk{}}
	b.loadOwn(t.TempDir())
	var tala []*bok.Blokk
	for range 60 {
		tala = append(tala, &bok.Blokk{Slag: bok.Talar})
	}
	b.egne = prøvekatalog(t,
		&epub.Bok{Id: "a", Tittel: "Katten", Forfattar: "Prøve, J.K.",
			Undertittel: "roman", Kapittel: []epub.Kapittel{{}}},
		&epub.Bok{Id: "b", Tittel: "Lærebok",
			Kapittel: []epub.Kapittel{{Blokker: tala}}})
	h := b.hylla().etter
	if h["a"].Slag != "Roman" || h["b"].Slag != "" {
		t.Errorf("slaget: %q, %q", h["a"].Slag, h["b"].Slag)
	}
	s := b.hylleside(b.lesHylleval(url.Values{
		"by": {etterForfattar}}))
	if f := indeks(s); f != "O–P 1, Andre forfattarar 1" {
		t.Error(f)
	}
}

func TestNamnFram(t *testing.T) {
	for inn, vil := range map[string]string{
		"Prøve, Kari":       "Kari Prøve",
		"Prøve, J.R.R.":     "J. R. R. Prøve",
		"J.K. Prøve":        "J. K. Prøve",
		"J. K. Prøve":       "J. K. Prøve",
		"Kari Prøve;":       "Kari Prøve",
		"Ei, Kari, To, Ola": "Ei, Kari, To, Ola",
		"Dr. Kari T. Prøve": "Dr. Kari T. Prøve",
		"":                  "",
	} {
		if fekk := namnFram(inn); fekk != vil {
			t.Errorf("%q: %q, vil ha %q", inn, fekk, vil)
		}
	}
}

func TestProsent(t *testing.T) {
	b := prøvehylle(t)
	bk := b.hylla().etter["b"]
	for _, d := range []struct {
		s   lesestad
		vil int
	}{{lesestad{}, 0}, {lesestad{Del: 1}, 50},
		{lesestad{Del: 1, Brok: 0.5}, 75},
		{lesestad{Del: 1, Brok: 1}, 100}} {
		if p := bk.Prosent(&d.s); p != d.vil {
			t.Errorf("%+v: %d, vil ha %d", d.s, p, d.vil)
		}
	}
}

func TestLeseplassKvarSin(t *testing.T) {
	x := newRig(t)
	eig, ven := x.in(ownerID, "Eigar", true), x.in(friendID, "Ven", false)
	stad := "bok=grammatik&del=0&brok=0.5&merke=p3&nr=3"
	x.want(x.do("POST", "/leseplass", eig, stad), 204)
	for _, feil := range []struct {
		stad string
		kode int
	}{{"bok=grammatik&del=9&brok=0", 400},
		{"bok=grammatik&del=0&brok=2", 400},
		{"bok=grammatik&del=0&brok=0&merke=%22%3E%3Cb", 400},
		{"bok=ukjend&del=0&brok=0", 404}} {
		x.want(x.do("POST", "/leseplass", eig, feil.stad), feil.kode)
	}
	if s := x.do("GET", "/", eig, "").Body.String(); !strings.Contains(s,
		`class="siste"`) {
		t.Error("eigaren finn ikkje staden sin")
	}
	if s := x.do("GET", "/", ven, "").Body.String(); strings.Contains(s,
		`class="siste"`) {
		t.Error("venen ser staden til eigaren")
	}
}

// Bøkene til eigaren finst ikkje for ein ven: korkje paa hylla, i
// registeret, i leitingi eller som leseplass.
func TestVenSerIkkjeEigneBøker(t *testing.T) {
	x := newRig(t)
	eig, ven := x.in(ownerID, "Eigar", true), x.in(friendID, "Ven", false)
	for _, p := range []string{"/", "/?vis=liste", "/?q=oppdikta"} {
		s := x.do("GET", p, eig, "").Body.String()
		if !strings.Contains(s, "Oppdikta bok") {
			t.Errorf("%s: eigaren saknar boki", p)
		}
		s = x.do("GET", p, ven, "").Body.String()
		if strings.Contains(s, "Oppdikta") {
			t.Errorf("%s: venen ser boki", p)
		}
	}
	x.want(x.do("GET", "/bok/eiga/1", ven, ""), 404)
	x.want(x.do("POST", "/leseplass", ven,
		"bok=eiga&del=0&brok=0"), 404)
}

func TestLeseplassVertLesenAtt(t *testing.T) {
	mappe := t.TempDir()
	l := lesLeseplassar(mappe)
	stad := lesestad{Del: 2, Merke: "s7", Brok: 0.25, Nr: 7,
		Tid: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	if err := l.endra(func() { l.Bok["x"] = stad }); err != nil {
		t.Fatal(err)
	}
	if s := lesLeseplassar(mappe).hent("x"); s == nil || *s != stad {
		t.Errorf("fekk %+v", s)
	}
}

// Versjonane av same verket stend som éin rygg, og ryggen gjeng til den
// versjonen lesaren sist las.
func TestUtgaavor(t *testing.T) {
	b := &Bibliotek{verk: &Verk{}}
	b.loadOwn(t.TempDir())
	akt := []tei.Akt{{Tittel: "FØRSTE AKT"}}
	for _, s := range [][3]string{
		{"spel-paa", "Spelet paa Tunet, 1. versjon", "1850"},
		{"spel-pa", "Spelet på Tunet, 2. versjon", "1875"},
		{"anna", "Eit anna spel", "1860"}} {
		b.stykke = append(b.stykke, &tei.Stykke{Id: s[0],
			Tittel: s[1], Aar: s[2], Akter: akt})
	}
	b.egne = prøvekatalog(t, &epub.Bok{Id: "ny", Tittel: "Spelet på Tunet",
		Forfattar: "Ibsen, Henrik", Maal: "nb", Utgjeven: "2013",
		Kapittel: []epub.Kapittel{{Tittel: "Ein", Tekst: "x"}}})
	side := func(q string) hylleside {
		v, _ := url.ParseQuery(q)
		return b.hylleside(b.lesHylleval(v))
	}
	s := side("vis=liste&sort=aar")
	if titlar(s) != "Spelet på Tunet, Eit anna spel" || s.Alle != 2 {
		t.Fatalf("%q, %d", titlar(s), s.Alle)
	}
	r := s.Bøker[0]
	if r.Aar != 1850 || r.Lenkja() != "/ibsen/spel-pa" ||
		r.Versjonar() != "3 versjonar" {
		t.Errorf("%d %s %s", r.Aar, r.Lenkja(), r.Versjonar())
	}
	var namn []string
	for _, u := range r.Utgaavor {
		namn = append(namn, u.Utgaava)
	}
	if n := strings.Join(namn, "; "); n !=
		"1. versjon, 1850; 2. versjon, 1875; Bokmål, 2013" {
		t.Error(n)
	}
	if r.Samling != samlingSpel {
		t.Errorf("utgaava paa bokmaal flutte verket til %s", r.Samling)
	}
	if n := b.anyBook("ny").Samling; n != samlingSpel {
		t.Errorf("utgaava paa bokmaal stend under %s", n)
	}
	// Verket stend i tiaaret det kom ut, og paa kvart maal det hev.
	for q, vil := range map[string]string{"by=aar": "1850-åra 1, " +
		"1860-åra 1", "by=language": "Bokmål 1, Dansk-norsk 2"} {
		if f := indeks(side(q)); f != vil {
			t.Errorf("%s: %q", q, f)
		}
	}
	b.plass.Bok["spel-paa"] = lesestad{Tid: time.Now()}
	r = side("vis=liste&sort=aar").Bøker[0]
	if l := r.Lenkja(); l != "/ibsen/spel-paa" {
		t.Error(l)
	}
}

// Vel ein ei utgaava, syner hylla umslaget hennar i alle visingane, med ei
// onnor adressa, og telefonen fær vita det utan at boki fær ny rev.
func TestShelfFollowsChosenEdition(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	elg := func(id, maal string) *epub.Bok {
		return &epub.Bok{Id: id, Tittel: "Elgen", Forfattar: "Vik, Anne",
			Maal: maal, Cover: &bok.Picture{Src: id + ".jpg", Width: 200,
				Height: 300}, Kapittel: []epub.Kapittel{
				{Tittel: "Ein", Tekst: "x"}}}
	}
	x.b.egne = prøvekatalog(t, elg("elgen-en", "en"), elg("elgen", "nb"))
	for id, farge := range map[string]string{"elgen-en": "#203040",
		"elgen": "#702010"} {
		x.b.egne.syn(id).Colour = farge
	}
	type item struct {
		Id, Rev string
		Shown   bool
	}
	library := func() map[string]item {
		w := x.do("GET", "/api/v1/library", owner, "")
		var list []item
		if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		ut := map[string]item{}
		for _, p := range list {
			ut[p.Id] = p
		}
		return ut
	}
	shows := func(id, not string) {
		t.Helper()
		s := x.do("GET", "/?vis=covers", owner, "").Body.String()
		// «Sist lese» fyre skaapet gjeng til staden i den utgaava han er i.
		_, s, _ = strings.Cut(s, `class="bookcase"`)
		if !strings.Contains(s, "/bok/"+id+"/thumb?v=") ||
			strings.Contains(s, "/bok/"+not+"/thumb?v=") {
			t.Errorf("covers: not %s", id)
		}
		bk := x.b.anyBook(id)
		s = x.do("GET", "/?vis=liste", owner, "").Body.String()
		if !strings.Contains(s, string(bk.Drakt())) ||
			!strings.Contains(s, "/bok/"+id+"\"") {
			t.Errorf("list: not %s", id)
		}
		var home []string
		for _, h := range x.b.homeSpines() {
			home = append(home, h.Id)
		}
		if !slices.Contains(home, id) || slices.Contains(home, not) {
			t.Errorf("home: %v", home)
		}
		if l := library(); !l[id].Shown || l[not].Shown || l["eiga"].Shown {
			t.Errorf("library: %+v", l)
		}
	}
	shows("elgen-en", "elgen")
	before := library()
	page := x.do("GET", "/bok/elgen-en", owner, "").Body.String()
	if !strings.Contains(page, `data-edition="elgen"`) {
		t.Error("the button does not say which edition it is")
	}
	at := func(seq int, ago time.Duration, rest string) string {
		return fmt.Sprintf(`{"dev":"w-1a","seq":%d,"t":%q,%s}`, seq,
			time.Now().Add(-ago).Format(time.RFC3339), rest)
	}
	x.want(x.do("POST", "/api/v1/log", owner, events(at(1, time.Hour,
		`"type":"edition.set","book":"elgen"`))), 200)
	shows("elgen", "elgen-en")
	for id, p := range library() {
		if p.Rev != before[id].Rev {
			t.Errorf("%s has a new rev", id)
		}
	}
	// Det ein les sidan, gjeld framum; so vel ein paa nytt.
	x.want(x.do("POST", "/api/v1/log", owner, events(at(2, time.Minute,
		`"type":"place","book":"elgen-en","part":"a1","frac":0.5`))), 200)
	shows("elgen-en", "elgen")
	x.want(x.do("POST", "/api/v1/log", owner, events(at(3, 0,
		`"type":"edition.set","book":"elgen"`))), 200)
	shows("elgen", "elgen-en")
	if u, s := x.b.sistLesi(x.b.anyBook("elgen")); u.Id != "elgen" ||
		s != nil {
		t.Errorf("%s %v", u.Id, s)
	}
}

func TestTwoAuthors(t *testing.T) {
	if g := namnenykel("Anne Vik & Per Aas"); g != namnenykel("Anne Vik") {
		t.Errorf("sorts as %q", g)
	}
}

func TestPlaceSaves(t *testing.T) { runNode(t, "testdata/place_test.mjs") }

// The sheet makes room for the slips beside it, and goes back after.
func TestSheetGoesBack(t *testing.T) {
	runNode(t, "testdata/sheet_test.mjs")
}

// Ein stad fraa ei side som hev lege open, skal ikkje gjelda framum det
// ein annan skjerm saag sidan.
func TestOldPlaceLoses(t *testing.T) {
	b := prøvehylle(t)
	b.plass = lesLeseplassar(t.TempDir())
	mux := http.NewServeMux()
	b.plassruter(mux)
	send := func(del, ago string) {
		t.Helper()
		w := post(mux, "/leseplass", "bok=b&brok=0&del="+del+
			"&ago="+ago, "")
		if w.Code != http.StatusNoContent {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	send("1", "1000")
	send("0", "60000")
	if s := b.plass.hent("b"); s.Del != 1 {
		t.Error("den gamle staden vann")
	}
	send("0", "-99999999")
	s := b.plass.hent("b")
	if s.Del != 0 || s.Tid.After(time.Now()) {
		t.Errorf("%+v", s)
	}
}
