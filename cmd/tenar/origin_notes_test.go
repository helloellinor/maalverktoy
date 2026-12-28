package main

import (
	"bytes"
	"encoding/json"
	"html"
	"html/template"
	"regexp"
	"slices"
	"testing"
)

var slipPart = regexp.MustCompile(
	`<div class="klassedel" data-klassa="([^"]*)">`)
var slipNote = regexp.MustCompile(
	`<p class="note"><span class="merk">([^<]*)</span>([^<]*)</p>`)

// The phone gets the notes under the origin just as the web's slip has
// them: the same ones for each class and gender, in the same order. For a
// small word a Bokmål or Danish book leaves out what Nynorsk says.
func TestNotesAsOnTheSlip(t *testing.T) {
	var svar sogaSvar
	if err := json.Unmarshal([]byte(`{"ord":"gvelv","upphav":[
		{"klassa":"namnord · hankjøn","rot":{"maal":"norrønt",
		"ord":"gvelfr"},"linor":[
		{"maal":"nynorsk","kjelda":"Gvordboki",
			"tekst":"norrønt gvelfr ‘tak’"},
		{"maal":"Aasen","kjelda":"Gvaasen","tekst":"G.N. gvelfr"},
		{"maal":"NAOB","kjelda":"Gvaob",
			"tekst":"av norrønt gvelfr & \"gvolf\""},
		{"maal":"bokmål","kjelda":"Gvokmaal",
			"tekst":"samanheng med gvolv"}]},
		{"klassa":"namnord · inkjekjøn","rot":{"maal":"norrønt",
		"ord":"gvelf"},"linor":[
		{"maal":"NAOB","kjelda":"Gvaob","tekst":"av norrønt gvelf"}]},
		{"klassa":"gjerningord","rot":{"maal":"norrønt","ord":"gvelfa"},
		"linor":[{"maal":"bokmål","kjelda":"Gvokmaal",
			"tekst":"norrønt gvelfa"}]},
		{"klassa":"pronomen","rot":{"maal":"norrønt","ord":"gvér"},
		"linor":[
		{"maal":"Aasen","kjelda":"Gvaasen","tekst":"G.N. gvér"},
		{"maal":"NAOB","kjelda":"Gvaob",
			"tekst":"av norrønt gveir"}]}]}`), &svar); err != nil {
		t.Fatal(err)
	}
	mal := template.Must(template.New("").Funcs(template.FuncMap{
		"veg": base("").veg, "rom": func(s string) string { return s },
		"skil":    func(any) string { return "" },
		"punktum": func(s string) string { return s },
	}).Funcs(bibliotekFunc).ParseFS(malar, "malar/*.html"))
	for dict, want := range map[string][]int{
		"nn": {3, 1, 0, 2}, "nb": {3, 1, 0, 1}, "ibsen": {3, 1, 0, 1}} {
		s := byggSoga(svar.forBook(dict))
		var b bytes.Buffer
		if err := mal.ExecuteTemplate(&b, "soga.html", s); err != nil {
			t.Fatal(err)
		}
		parts := slipPart.FindAllStringSubmatchIndex(b.String(), -1)
		origins := historyOf(s).Origins
		if len(parts) != len(want) || len(origins) != len(want) {
			t.Fatalf("%s: %d parts, %d origins", dict, len(parts),
				len(origins))
		}
		for i, o := range origins {
			at, end := parts[i], b.Len()
			if i+1 < len(parts) {
				end = parts[i+1][0]
			}
			klassa := b.String()[at[2]:at[3]]
			class, gender := splitClass(klassa)
			var slip []lineNote
			for _, m := range slipNote.FindAllStringSubmatch(
				b.String()[at[1]:end], -1) {
				slip = append(slip, lineNote{
					html.UnescapeString(m[1]),
					html.UnescapeString(m[2])})
			}
			if o.Class != class || o.Gender != gender ||
				len(o.Notes) != want[i] ||
				!slices.Equal(o.Notes, slip) {
				t.Errorf("%s %s: %+v\nthe slip: %+v", dict,
					klassa, o.Notes, slip)
			}
			raatt, _ := json.Marshal(o)
			if bytes.Contains(raatt, []byte(`"notes"`)) !=
				(want[i] > 0) {
				t.Errorf("%s: %s", dict, raatt)
			}
		}
	}
}
