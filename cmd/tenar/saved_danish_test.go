package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Eit dansk ord som vart gøymt fyrr Heads kom, hev norske endingar som
// segjer seg ferdige. Trykkjer nokon paa det, kjem dei danske, og dei
// norske vert ikkje standande att.
func TestSavedDanishEndingsAreAskedAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "uppslag.json")
	if err := os.WriteFile(path, []byte(`{"ibsen|gvim":{"Ord":"gvim",`+
		`"Utg":10,"Lemmas":["gvim"],"Kjelder":[{"kjelde":"naob",`+
		`"uppslag":[{"lemma":"gvem","klassa":"namnord",`+
		`"tydingar":["fals"],"ordbok":"NAOB"}]}],`+
		`"History":{"Edition":2,"Endings":[{"class":"namnord",`+
		`"lang":"bokmål","text":"-en","forms":["gvem","gvemen"]}]}}}`),
		0o600); err != nil {
		t.Fatal(err)
	}
	b := danishBooks(t, true)
	b.minne = readStore(path, time.Hour)
	_, l := askWhole(t, b, `{"book":"peer","form":"gvim"}`)
	if len(l.Endings) != 1 || l.Endings[0].Lang != "dansk" ||
		l.Endings[0].Forms[0] != "gvim" {
		t.Errorf("endingane: %+v", l.Endings)
	}
	s, _ := b.minne.hent("ibsen|gvim")
	if s.Heads["namnord"].Danish != "gvim" || !s.heil() ||
		s.History == nil || !s.History.whole() ||
		len(s.History.Endings) != 1 ||
		s.History.Endings[0].Lang != "dansk" {
		t.Errorf("gøymt: %+v %+v", s.Heads, s.History)
	}
}

// Spurde nokon um soga til det gamle svaret medan det nye kom, vert ikkje
// den lagd attaat det nye.
func TestOldHistoryDoesNotJoinNewHeads(t *testing.T) {
	b := danishBooks(t, true)
	old := Ordside{Ord: "gvim", Utg: ordutgaave, Late: true,
		Lemmas: []string{"gvim"}, Kjelder: []Ordkjelda{{Kjelde: "naob"}}}
	now := old
	now.Late = false
	now.Heads = map[string]danishHead{"namnord": {Danish: "gvim"}}
	b.minne.legg("ibsen|gvim", now)
	if _, ok := b.sogaOf(t.Context(), old, "ibsen", false); !ok {
		t.Fatal("inga soga")
	}
	if s, _ := b.minne.hent("ibsen|gvim"); s.History != nil {
		t.Errorf("%+v", s.History)
	}
}
