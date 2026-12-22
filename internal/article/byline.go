package article

import (
	"regexp"
	"strings"
	"unicode"

	"aasen/internal/bok"
)

// The byline, in this order: what the page's metadata states, a name set
// as a byline in the text, else none. The feed's author is never used:
// it is whoever posted the article (Gossamer's feed names one person,
// and the text another). The reader can correct it either way.

// authorLine joins the names that can be people: a paper's own name, an
// address or a link is no author.
func authorLine(names []string, site string) string {
	var out []string
	seen := map[string]bool{}
	for _, n := range names {
		n, _, _ = strings.Cut(n, " / ") // "Kari Nordmann / Journalist"
		n = strings.TrimSpace(strings.TrimSuffix(n, " null"))
		if n == "" || strings.EqualFold(n, site) || seen[n] ||
			strings.ContainsAny(n, "@/") || len(n) > 120 {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return joinNames(out)
}

func joinNames(names []string) string {
	n := len(names)
	if n < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:n-1], ", ") + " og " + names[n-1]
}

var bylineRE = regexp.MustCompile(
	`(?i)^(?:(?:words |text |story |written )?by|` +
		`(?:skrive |skrevet )?av|tekst(?: og foto)?)[: ]+(.+)$`)

// bylineIn finds the byline in the text itself, among the first blocks:
// "By Kari Nordmann", a name alone in capitals, or names over the line
// that says when. It gives the name and the number of the block, or -1.
func bylineIn(blocks []*bok.Blokk) (string, int) {
	for i, b := range blocks[:min(5, len(blocks))] {
		if b.Slag != bok.Avsnitt {
			continue
		}
		t, when, two := strings.Cut(b.Tekst(), "\n")
		if two {
			if areNames(t) && publishedRE.MatchString(when) {
				return t, i
			}
			continue
		}
		if m := bylineRE.FindStringSubmatch(t); m != nil {
			if isName(m[1]) {
				return nameCase(m[1]), i
			}
		} else if t == strings.ToUpper(t) && isName(t) {
			return nameCase(t), i
		}
	}
	return "", -1
}

var betweenNames = regexp.MustCompile(`, | og | and `)

func areNames(s string) bool {
	for _, n := range betweenNames.Split(s, -1) {
		if !isName(n) {
			return false
		}
	}
	return true
}

// isName: two to four words of letters, each with a capital first.
func isName(s string) bool {
	parts := strings.Fields(s)
	if len(parts) < 2 || len(parts) > 4 {
		return false
	}
	for _, p := range parts {
		if !unicode.IsUpper([]rune(p)[0]) {
			return false
		}
		for _, c := range p {
			mark := strings.ContainsRune("-'’.", c)
			if !unicode.IsLetter(c) && !mark {
				return false
			}
		}
	}
	return true
}

// nameCase writes KARI NORD-MANN as Kari Nord-Mann.
func nameCase(s string) string {
	if s != strings.ToUpper(s) {
		return s
	}
	start := true
	return strings.Map(func(c rune) rune {
		if !unicode.IsLetter(c) {
			start = true
			return c
		}
		if start {
			start = false
			return c
		}
		return unicode.ToLower(c)
	}, s)
}
