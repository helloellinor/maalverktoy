package epub

// Sida med rettane, løyvet eller kolofonen: det fili sjølv segjer um
// henne. Um ho er stutt nok, stend langt nok fremst eller bak og talar um
// rettar, ser internal/bok/front.go etter.

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// rightsTypes er epub:type paa slike sidor.
var rightsTypes = []string{"copyright-page", "colophon", "imprint"}

// reRightsTitle er heile namnet paa sida. Hev ho ikkje noko namn i boki,
// er det byrjingi paa teksten: «Copyright © 1999 by …».
var reRightsTitle = regexp.MustCompile(`(?i)^((un)?copyright` +
	`( (page|notice|information|\d+|(©|\(c\)).*))?|` +
	`colophon|kolofon|imprint|permissions|` +
	`rettar|rettighei?ter|rettigheder|rättigheter|` +
	`åndsverklovens bestemmelser)$`)

// reRightsFile er namnet paa fili. «rights» lyt standa aaleine, for det
// kann òg vera det boki handlar um.
var reRightsFile = regexp.MustCompile(`(?i)(^|[^a-z])` +
	`((un)?copyright|colophon|kolofon|imprint)([^a-z]|$)|` +
	`^(bokbasen_)?rights$`)

// saysRights segjer um fili kallar kapitlet ei slik sida.
func saysRights(d *dokument, title string) bool {
	file := path.Base(d.namn)
	return reRightsTitle.MatchString(strings.Trim(title, " .:")) ||
		reRightsFile.MatchString(
			strings.TrimSuffix(file, path.Ext(file))) ||
		d.body != nil && rightsType(d.body, len(tekstAv(d.body)))
}

// rightsType segjer um n, eller noko i n som hev mest all teksten paa
// sida, er merkt med ein av typane.
func rightsType(n *html.Node, all int) bool {
	if n.Type != html.ElementNode || len(tekstAv(n))*5 < all*4 {
		return false
	}
	for _, t := range strings.Fields(attr(n, "type")) {
		if slices.Contains(rightsTypes, t) {
			return true
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if rightsType(c, all) {
			return true
		}
	}
	return false
}
