package epub

import (
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

const safariLanguage = "../../safari/rift/language.js"

// The extension in Safari guesses the language of a page as GjetMaal does.
// It has its own copy of the marks, and must give the same answers.
func TestSafariLanguages(t *testing.T) {
	raw, err := os.ReadFile(safariLanguage)
	if err != nil {
		t.Fatal(err)
	}
	var known []string
	for _, m := range regexp.MustCompile(`(?m)^    (\w\w): "([^"]+)"`).
		FindAllStringSubmatch(string(raw), -1) {
		known = append(known, m[1])
		if maalmerke[m[1]] != m[2] {
			t.Errorf("%s: %q there, %q here", m[1], m[2],
				maalmerke[m[1]])
		}
	}
	if strings.Join(known, " ") != "nn nb da sv en de fr nl" {
		t.Fatalf("languages: %q", known)
	}
	samples := [][2]string{
		{"nn", "Ho sa at ho ikkje visste kva dei ville, og eg gjekk heim."},
		{"nb", "Hun sa at hun ikke visste hva de ville, og jeg gikk hjem."},
		{"da", "Hun sagde noget om toppen af bakken, men hvad hun mente, " +
			"blev ikke klart."},
		{"sv", "Hon sade att det inte var hennes båt, och jag gick hem."},
		{"en", "The boat lay at the end of the pier, and it was cold."},
		{"de", "Das Boot lag nicht am Steg, und der Wind ist kalt."},
		{"fr", "Le bateau est dans le port et les voiles ne sont pas " +
			"sèches."},
		{"nl", "De boot lag niet in het water, en ik zag dat van ver."},
		{"nn", "Skipet, «Havdis», er (ikkje) heile."},
		{"", "Reykjavík 1944"},
		{"", ""},
	}
	var texts []string
	for _, s := range samples {
		texts = append(texts, s[1])
		if g := GjetMaal(s[1], known...); g != s[0] {
			t.Errorf("%q: %q here, want %q", s[1], g, s[0])
		}
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node to run the extension's code in")
	}
	in, _ := json.Marshal(texts)
	out, err := exec.Command(node, "-e", `const L = require(
		require("path").resolve(process.argv[1]));
		console.log(JSON.stringify(JSON.parse(process.argv[2])
			.map((t) => L.guess(t).lang)))`, safariLanguage,
		string(in)).Output()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	for i, s := range samples {
		if got[i] != s[0] {
			t.Errorf("%q: %q in Safari, want %q", s[1], got[i], s[0])
		}
	}
}
