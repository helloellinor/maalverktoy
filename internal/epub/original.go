package epub

// Ei umsetjing segjer oftast kva boki heiter paa grunnmaalet, paa sida med
// rettane. Biblioteket finn paa det at ho er same verket som ei onnor bok
// (cmd/tenar/translations.go).

import (
	"regexp"
	"strings"

	"aasen/internal/bok"
)

// rightsMost er det meste ei slik sida hev av tekst, i byte.
const rightsMost = 4000

var (
	reRights   = regexp.MustCompile(`(?i)©|\be?ISBN\b|copyright`)
	reOriginal = []*regexp.Regexp{
		regexp.MustCompile(`(?im)\boriginal(?:en|ens|ets)?[ -]?` +
			`(?:title|tittel|titel)\b\s*:?\s*(\S.*)$`),
		regexp.MustCompile(`(?im)\btranslation of:\s*(\S.*)$`),
		// «as a paperback» er ingen tittel; han hev stor bokstav.
		regexp.MustCompile(`(?m)\b(?:[Oo]riginally|[Ff]irst) published ` +
			`(?:in \pL+ )?(?:as|under the title) ` +
			`([\p{Lu}\p{N}“‘"'«].*)$`),
	}
	// reAfter er det som kann standa etter tittelen paa same lina.
	reAfter = regexp.MustCompile(`(?i)\s*(?:©|\(c\)|\be?ISBN\b|` +
		`\bcopyright\b).*$`)
)

// original er tittelen paa grunnmaalet, eller tomt.
func original(kk []Kapittel) string {
	for _, k := range kk {
		if len(k.Tekst) > rightsMost {
			continue
		}
		var s strings.Builder
		for _, bl := range k.Blokker {
			if bl.Slag != bok.Note {
				s.WriteString(bl.Tekst() + "\n")
			}
		}
		if t := originalIn(s.String()); t != "" {
			return t
		}
	}
	return ""
}

func originalIn(s string) string {
	if !reRights.MatchString(s) {
		return ""
	}
	for _, re := range reOriginal {
		if m := re.FindStringSubmatch(s); m != nil {
			t := reAfter.ReplaceAllString(m[1], "")
			t = strings.Trim(rein(t), " .,;“”‘’\"'«»")
			if t != "" && len(t) < 200 {
				return t
			}
		}
	}
	return ""
}
