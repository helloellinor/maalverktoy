package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aasen/internal/bok"
	"aasen/internal/epub"
)

// All the text here is made up.
func TestOldSpelling(t *testing.T) {
	const (
		landsmaal = "Guten hev gjenge upp paa fjellet, og um kvelden " +
			"kom han heim yver myrane. "
		vesaasTid = "Noken hadde vori der, og dei hadde komi til " +
			"einannen i stoga. "
		nynorsk = "Guten har gått opp på fjellet, og om kvelden kom " +
			"han heim over myrane. "
		dansknorsk = "Hvad skulde han gjøre, naar hun vilde gaa op " +
			"paa loftet efter katten? "
		riksmaal = "Hvad skulde han gjøre, når hun vilde gå op på " +
			"loftet efter katten? "
		bokmaal = "Hva skulle han gjøre, når hun allerede hoppet " +
			"opp på loftet etter katten? "
		dansk = "Hvad skulle han gøre, når hun ville gå op på loftet " +
			"efter katten? "
	)
	for _, d := range []struct {
		name, lang, text  string
		old, unsure, many bool
	}{
		{"landsmaal", "nn", landsmaal, true, false, true},
		{"older nynorsk", "nn", vesaasTid, true, false, true},
		{"nynorsk", "nn", nynorsk, false, false, true},
		{"dano-norwegian", "da", dansknorsk, true, false, true},
		{"with å", "da", riksmaal, true, false, true},
		{"riksmaal", "nb", riksmaal, true, false, true},
		{"bokmaal", "nb", bokmaal, false, false, true},
		{"danish of today", "da", dansk, false, false, true},
		{"another language", "en", dansknorsk, false, false, true},
		// A name keeps its spelling, and one quote is only a quote.
		{"names", "nb", "Paal Aasen og Kaare Haaland. ", false, false,
			true},
		{"one quote", "nb", riksmaal + strings.Repeat(bokmaal, 100),
			false, true, false},
		{"short", "nb", "Skiltet sa «sprog».", false, false, false},
	} {
		text := d.text
		if d.many {
			text = strings.Repeat(text, 200)
		}
		m := &bok.Bok{Maal: d.lang, Delar: []bok.Del{{
			Blokker: []*bok.Blokk{para("a1.b1", text)}}}}
		rate := oldWords(m)
		old, unsure := isOldSpelling(d.lang, rate)
		if old != d.old || unsure != d.unsure {
			t.Errorf("%s: %.1f, old %v, unsure %v", d.name, rate,
				old, unsure)
		}
	}
}

// What an editor of today wrote around an old text doesn't count.
func TestOldSpellingOtherLanguage(t *testing.T) {
	old := para("a1.b1", strings.Repeat("Han vilde ikke gaa. ", 300))
	notes := para("a1.b2", strings.Repeat("Ei note um det. ", 9000))
	notes.Maal = "nn"
	m := &bok.Bok{Maal: "da", Delar: []bok.Del{{
		Blokker: []*bok.Blokk{old, notes}}}}
	if is, _ := isOldSpelling("da", oldWords(m)); !is {
		t.Errorf("%.1f", oldWords(m))
	}
}

// The flag is in the list and in book.json, left out when false. A line in
// books.txt goes before the text, without reading the book again, and
// gives the book a new rev.
func TestOldSpellingInAPI(t *testing.T) {
	mappe, kort := t.TempDir(), t.TempDir()
	skrivEpub(t, filepath.Join(mappe, "gamal.epub"), "Myri",
		strings.Repeat("Han hev gjenge upp paa myri. ", 100))
	skrivEpub(t, filepath.Join(mappe, "ny.epub"), "Myra",
		strings.Repeat("Han har gått opp på myra. ", 100))
	type post struct {
		Rev         string
		OldSpelling *bool
	}
	library := func(table string) (map[string]post, map[string]bool) {
		t.Helper()
		err := os.WriteFile(filepath.Join(mappe, epub.Rettetavla),
			[]byte(table), 0o600)
		if err != nil {
			t.Fatal(err)
		}
		b := prøvebibliotek(t, t.TempDir())
		k := nyKatalog([]string{mappe}, kort,
			func(string) bool { return false })
		read := map[string]bool{}
		for _, e := range k.bøker {
			read[e.fil.Id] = e.syn.Load() == nil
		}
		k.rekn()
		b.egne = k
		mux := http.NewServeMux()
		b.apiruter(mux)
		get := func(path string) []byte {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			return w.Body.Bytes()
		}
		var list []struct {
			Id string
			post
		}
		if err := json.Unmarshal(get("/api/v1/library"),
			&list); err != nil {
			t.Fatal(err)
		}
		out := map[string]post{}
		for _, p := range list {
			out[p.Id] = p.post
			raw := get("/api/v1/books/" + p.Id + ".zip")
			z, err := zip.NewReader(bytes.NewReader(raw),
				int64(len(raw)))
			if err != nil {
				t.Fatal(p.Id, err)
			}
			f, err := z.Open("book.json")
			if err != nil {
				t.Fatal(err)
			}
			var in post
			if err := json.NewDecoder(f).Decode(&in); err != nil {
				t.Fatal(err)
			}
			if in.Rev != p.Rev || (in.OldSpelling == nil) !=
				(p.OldSpelling == nil) {
				t.Errorf("%s: book.json is not as the list",
					p.Id)
			}
		}
		return out, read
	}
	check := func(l map[string]post, id string, want bool) {
		t.Helper()
		p, ok := l[id]
		if !ok || (p.OldSpelling != nil) != want ||
			want && !*p.OldSpelling {
			t.Errorf("%s: %+v, want %v", id, p, want)
		}
	}
	plain, _ := library("")
	check(plain, "gamal", true)
	check(plain, "ny", false)
	check(plain, "prøve", true) // a play

	fixed, read := library("gamal | | | | | | new\nny | | | | | | old\n")
	check(fixed, "gamal", false)
	check(fixed, "ny", true)
	if read["gamal"] || read["ny"] {
		t.Error("a line in books.txt made it read the books again")
	}
	if fixed["gamal"].Rev == plain["gamal"].Rev ||
		fixed["ny"].Rev == plain["ny"].Rev ||
		fixed["prøve"].Rev != plain["prøve"].Rev {
		t.Error("rev does not follow the spelling")
	}
}
