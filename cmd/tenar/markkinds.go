package main

// What an underline says about the words. This is the one place that has
// the names the reader sees; the log has only the English kinds
// (internal/drill), so a name can be changed here at any time.

import (
	"encoding/json"

	"aasen/internal/drill"
)

type markKind struct {
	Kind string `json:"kind"`
	N    int    `json:"n"` // the line
	Name string `json:"name"`
	// Settle is the button that takes a mark off the list, if it has one.
	Settle string `json:"-"`
}

// markKinds are in the order of the page «Merke».
var markKinds = []markKind{
	{drill.Quote, 1, "Sitat", ""},
	{drill.Unclear, 4, "Uklårt", "Skjønar"},
	{drill.Vocabulary, 3, "Ordskatt", ""},
	{drill.Typo, 2, "Stavefeil", "Retta"},
}

// unsortedName heads the marks from before there were kinds.
const unsortedName = "Frå før"

func init() {
	bibliotekFunc["markKinds"] = func() (string, error) {
		s, err := json.Marshal(markKinds)
		return string(s), err
	}
}

// kindOf is nil for a mark from before, and for a kind not known here.
func kindOf(kind string) *markKind {
	for i := range markKinds {
		if markKinds[i].Kind == kind {
			return &markKinds[i]
		}
	}
	return nil
}

// kindOfLine is the kind the line n stands for.
func kindOfLine(n int) *markKind {
	for i := range markKinds {
		if markKinds[i].N == n {
			return &markKinds[i]
		}
	}
	return nil
}
