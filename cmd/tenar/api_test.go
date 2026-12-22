package main

import (
	"encoding/json"
	"os"
	"testing"
	"unicode/utf16"
)

// u16 gjev talet paa UTF-16-einingar i s: offseti i SPEC.md.
func u16(s string) int { return len(utf16.Encode([]rune(s))) }

type ordVektor struct {
	W, Form    string
	Start, End int
}

// TestOrdVektorar køyrer spec/ord.json, som Svar òg køyrer.
func TestOrdVektorar(t *testing.T) {
	raatt, err := os.ReadFile("spec/ord.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Cases []struct {
			Text  string
			Words []ordVektor
		}
	}
	if err := json.Unmarshal(raatt, &v); err != nil {
		t.Fatal(err)
	}
	for _, c := range v.Cases {
		treff := reOrd.FindAllStringIndex(c.Text, -1)
		if len(treff) != len(c.Words) {
			t.Errorf("%q: %d ord, venta %d", c.Text, len(treff),
				len(c.Words))
			continue
		}
		for i, p := range treff {
			ord := c.Text[p[0]:p[1]]
			fekk := ordVektor{ord, rettOrd(ord),
				u16(c.Text[:p[0]]), u16(c.Text[:p[1]])}
			if fekk != c.Words[i] {
				t.Errorf("%q: %+v, venta %+v", c.Text, fekk,
					c.Words[i])
			}
		}
	}
}

func TestReineRunar(t *testing.T) {
	inn := []apiRun{{T: "\n  Ja, "}, {T: "(ler)", Dir: true},
		{T: "  so\n"}, {T: "  "}, {T: "visst", Em: true}, {T: " \n"}}
	ut := reineRunar(inn)
	venta := []apiRun{{T: "Ja, "}, {T: "(ler)", Dir: true},
		{T: " so "}, {T: "visst", Em: true}}
	if len(ut) != len(venta) {
		t.Fatalf("%+v", ut)
	}
	for i := range ut {
		if ut[i] != venta[i] {
			t.Errorf("%d: %+v, venta %+v", i, ut[i], venta[i])
		}
	}
}
