package main

import (
	"reflect"
	"slices"
	"strings"
)

// Table is one whole way to inflect a word. A column has every form in one
// cell, and then nobody can see that «blokka» goes with «blokker» and
// «blokken» with «blokkar».
type Table struct {
	Lemma string `json:"lemma"`
	// Forms has the names of the rows in the matrix: «eintal bunde».
	Forms map[string][]string `json:"forms"`
}

func (t Table) add(s slot, form string) {
	name, form := slotNamn[s], strings.TrimSpace(form)
	if name != "" && form != "" && !slices.Contains(t.Forms[name], form) {
		t.Forms[name] = append(t.Forms[name], form)
	}
}

// severalTables is the tables that are not the same as another, and none
// when only one is left: then there is nothing to choose.
func severalTables(all []Table) []Table {
	var out []Table
	for _, t := range all {
		if len(t.Forms) > 0 && !slices.ContainsFunc(out, func(o Table) bool {
			return reflect.DeepEqual(o, t)
		}) {
			out = append(out, t)
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}
