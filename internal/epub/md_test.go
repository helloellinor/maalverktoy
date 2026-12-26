package epub

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aasen/internal/bok"
)

// Teksten her er oppdikta.
const mdBok = `---
title: Katten i kjellaren
subtitle: roman
author: Kari Prøve
year: 1931
published: Oslo:Prøveforlaget, 1931
source: https://example.org/katt
pages: 'merke: [s. N]'
---

# I

## 1

[s. 9] Katten sat i kjellaren og *venta*. Det var mørkt [s. 10] og kaldt.

* * *

– Mjau, sa katten.

## 2

Ei mus kom.

[s. 11] Ho gjekk att.

# II. Loftet

## 3

[s. 12] Katten song:  
Mørkt er det her.  
Kaldt er det her.
`

func TestMd(t *testing.T) {
	b, err := tolkMd("katt", mdBok)
	if err != nil {
		t.Fatal(err)
	}
	if b.Tittel != "Katten i kjellaren" || b.Aar != "1931" ||
		b.Undertittel != "roman" || b.Forfattar != "Kari Prøve" ||
		b.Sider != 12 || b.Kjelde != "https://example.org/katt" {
		t.Errorf("hovudet: %+v", b)
	}
	if len(b.Kapittel) != 3 {
		t.Fatalf("%d kapittel, venta 3", len(b.Kapittel))
	}
	for i, v := range []struct {
		namn string
		side int
	}{{"Kapittel 1", 9}, {"Kapittel 2", 10}, {"Kapittel 3", 12}} {
		k := b.Kapittel[i]
		if k.Namn() != v.namn || k.Side != v.side {
			t.Errorf("kapittel %d: %q side %d, venta %q side %d",
				i, k.Namn(), k.Side, v.namn, v.side)
		}
		if strings.Contains(k.Tekst, "[s.") {
			t.Errorf("sidemerke i teksten: %q", k.Tekst)
		}
	}
	ein := string(b.Kapittel[0].Sats(""))
	for _, v := range []string{
		`<h2 class="tekst">I</h2>`, `<h2 class="tekst number">1</h2>`,
		`id="side10" data-side="10"></span>og kaldt`,
		"<em>venta</em>", `<hr class="skil">`} {
		if !strings.Contains(ein, v) {
			t.Errorf("vantar %q i %s", v, ein)
		}
	}
	bb := b.Kapittel[0].Blokker
	bb[0].Id, bb[0].Label = "a1.b1", "I. Kua"
	bb[0].Opening = &bok.Opening{Part: true, Over: "I", Title: "Kua"}
	bb[1].Id, bb[1].Label = "a1.b2", "Kapittel 1"
	bb[1].Opening = &bok.Opening{Title: "Kapittel 1"}
	if s := string(b.Kapittel[0].Sats("")); !strings.HasPrefix(s,
		`<h2 class="tekst opening opening-part" id="a1.b1">`+
			`<span class="heading-label">`+
			`<span class="opening-over"><span>I</span></span>`+
			`<span class="opening-title"><span>Kua</span></span></span>`+
			`<span class="visuelt-skjult" aria-hidden="true">I</span>`+
			"</h2>\n"+
			`<h2 class="tekst opening" id="a1.b2">`+
			`<span class="heading-label">`+
			`<span class="opening-title"><span>Kapittel 1</span></span></span>`+
			`<span class="visuelt-skjult" aria-hidden="true">1</span>`) {
		t.Errorf("éi yverskrift: %s", s)
	}
	if n := strings.Count(string(b.Kapittel[2].Sats("")), " vers"); n != 3 {
		t.Errorf("%d verseliner, venta 3", n)
	}
}

// Finst same boki som .md og .epub, vert ho lesi éin gong, or .md.
func TestMdFyreEpub(t *testing.T) {
	dir := t.TempDir()
	for namn, s := range map[string]string{"katt.md": mdBok,
		"katt.epub": "ikkje ein zip", "LESMEG.md": "Berre ei fil."} {
		err := os.WriteFile(filepath.Join(dir, namn), []byte(s), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}
	filer, err := Filer(dir)
	if len(filer) != 2 || err != nil {
		t.Fatalf("filer: %v %v", filer, err)
	}
	if _, err := filer[0].Les(); filer[0].Id != "LESMEG" || err == nil {
		t.Errorf("%s: %v, venta ein feil", filer[0].Id, err)
	}
	b, err := filer[1].Les()
	if err != nil || b.Tittel != "Katten i kjellaren" {
		t.Errorf("%v %v", b, err)
	}
}
