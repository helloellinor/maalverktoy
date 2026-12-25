package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// «min, mit, mine» rettar seg etter namnordet og stend under determinativ,
// som hjaa dei norske. «jeg, mig» er framleis pronomen, og namnordet «et
// jeg» er ikkje med naar ein slær upp «min».
func TestDanishPronounForms(t *testing.T) {
	articleFixture(t)
	folder, err := bufferMappa()
	if err != nil {
		t.Fatal(err)
	}
	for file, text := range map[string]string{
		ddoBuffer: "gvig\tgvig\t1\tsb.\t31\ngvig\tgvig\t2\tpron.\t32\n" +
			"gvin\tgvig\t2\tpron.\t32\ngvin\tgvin\t\tpron.\t33\n" +
			"gvit\tgvin\t\tpron.\t33\ngvine\tgvin\t\tpron.\t33\n",
		flexikonBuffer: "*\ngvig\nO\n2\tgvig\n4\tgvag\n*\ngvig\nS\n" +
			"2\tgvig\n8\tgviget\n*\ngvin\nO\n16\tgvin\n64\tgvit\n" +
			"256\tgvine\n512\tgvines\n*\n",
	} {
		if err := os.WriteFile(filepath.Join(folder, file),
			[]byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	forms := func(word string) map[string][]string {
		s, err := sokDansk(context.Background(), word)
		if err != nil {
			t.Fatal(err)
		}
		ut := map[string][]string{}
		for _, u := range s.Uppslag {
			for _, r := range slotRekkja[u.Klassa] {
				ut[u.Klassa.namn()] = append(ut[u.Klassa.namn()],
					u.Former[r]...)
			}
		}
		return ut
	}
	for _, word := range []string{"gvin", "gvit", "gvine"} {
		f := forms(word)
		if !slices.Equal(f["determinativ"],
			[]string{"gvin", "gvit", "gvine"}) || f["namnord"] != nil {
			t.Errorf("%s: %v", word, f)
		}
	}
	f := forms("gvig")
	if !slices.Equal(f["pronomen"], []string{"gvig", "gvag"}) ||
		!slices.Equal(f["namnord"], []string{"gvig", "gviget"}) {
		t.Errorf("gvig: %v", f)
	}
}
