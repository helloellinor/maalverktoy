package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// The whole tables follow the column, when there is more than one.
func TestTablesInTheMatrix(t *testing.T) {
	inf := func(form string, tags ...string) string {
		return `{"wordForm":"` + form + `","tags":["` +
			strings.Join(tags, `","`) + `"]}`
	}
	paradigm := func(def, pl string) string {
		return `{"inflections":[` + strings.Join([]string{
			inf("gvest", "Eintal", "Ubestemt"),
			inf(def, "Eintal", "Bestemt"),
			inf(pl, "Fleirtal", "Ubestemt")}, ",") + `]}`
	}
	article := func(all ...string) string {
		return strings.Replace(artikkel("1", "Substantiv", "ein", "gvest"),
			`{"lemma":"gvest"}`, `{"lemma":"gvest","paradigms":[`+
				strings.Join(all, ",")+`]}`, 1)
	}
	one, two := paradigm("gvesten", "gvestar"), paradigm("gvesta", "gvester")
	for _, c := range []struct{ name, article, want string }{
		{"two ways", article(one, two, one), `[{"lemma":"gvest","forms":{` +
			`"eintal bunde":["gvesten"],"eintal ubunde":["gvest"],` +
			`"fleirtal ubunde":["gvestar"]}},{"lemma":"gvest","forms":{` +
			`"eintal bunde":["gvesta"],"eintal ubunde":["gvest"],` +
			`"fleirtal ubunde":["gvester"]}}]`},
		{"the same twice", article(one, one), `null`},
	} {
		ordbokapiProve(t, map[string]string{"gvest": c.article})
		s, err := sokOrdbokapi(context.Background(), "gvest")
		if err != nil {
			t.Fatal(err)
		}
		m := byggMatriser("gvest", "", s.Uppslag, nil)
		if len(m) != 1 || len(m[0].Kolonnor) != 1 {
			t.Fatalf("%s: %+v", c.name, m)
		}
		got, _ := json.Marshal(m[0].Kolonnor[0].Tables)
		if string(got) != c.want {
			t.Errorf("%s: %s", c.name, got)
		}
	}
}
