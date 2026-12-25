package epub

// Bolkane i ei EPUB. Stend tittelen paa bolken i same fili som det fyrste
// kapitlet, peikar innhaldslista tvo gonger dit: fyrst med bolken, og so
// med kapitlet under honom.

import (
	"path"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"aasen/internal/bok"
)

// contentsPart er ein bolk i innhaldslista, med kapitli sine.
type contentsPart struct {
	title string
	files []string
	names []string
}

func contentsParts(p pakke, mappe string, les lesar) (ut []contentsPart) {
	for _, e := range p.Manifest {
		if !strings.Contains(" "+e.Eigen+" ", " nav ") {
			continue
		}
		sti := fullSti(mappe, e.Href)
		raatt, err := les(sti)
		if err != nil {
			return nil
		}
		rot, err := lesXhtml(raatt)
		if err != nil {
			return nil
		}
		var gaa func(*html.Node, bool)
		gaa = func(n *html.Node, toc bool) {
			if n.DataAtom == atom.Nav {
				t := attr(n, "type")
				toc = t == "" || strings.Contains(t, "toc")
			}
			if toc && n.DataAtom == atom.Li {
				if b, ok := partOf(n, path.Dir(sti)); ok {
					ut = append(ut, b)
					return
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				gaa(c, toc)
			}
		}
		gaa(rot, false)
	}
	return ut
}

// partOf les ei rad med rader under seg. Ho er ein bolk naar den fyrste
// under peikar paa same fili, og kvar av dei hev si eigi fil. Det lyt
// vera minst tvo: ein akt med berre ein scene er ikkje ein bolk.
func partOf(li *html.Node, mappe string) (b contentsPart, ok bool) {
	a, under := child(li, atom.A), child(li, atom.Ol)
	if a == nil || under == nil {
		return b, false
	}
	b.title = rein(tekstAv(a))
	seen := map[string]bool{}
	for c := under.FirstChild; c != nil; c = c.NextSibling {
		if c.DataAtom != atom.Li {
			continue
		}
		l := child(c, atom.A)
		if l == nil {
			return b, false
		}
		f := fullSti(mappe, attr(l, "href"))
		if seen[f] {
			return b, false
		}
		seen[f] = true
		b.files = append(b.files, f)
		b.names = append(b.names, rein(tekstAv(l)))
	}
	return b, b.title != "" && len(b.files) > 1 &&
		b.files[0] == fullSti(mappe, attr(a, "href"))
}

func child(n *html.Node, slag atom.Atom) *html.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.DataAtom == slag {
			return c
		}
	}
	return nil
}

// trueParts er dei bolkane som opens godtek, og som verkeleg er bolkar.
// «1. Jord» kann like godt vera eit kapittel med underkapittel. Ein bolk
// med berre eit nummer fremst gjeld difor naar boki hev tvo av dei eller
// fleire, med talde kapittel under. Ein med namn, eller «Fyrste del»,
// gjeld alltid. Telefonen hev same regelen (BookParts.kt).
func trueParts(parts []contentsPart,
	opens func(contentsPart) bool) (ut []contentsPart) {
	counted := 0
	for _, bo := range parts {
		if opens(bo) && bok.IsNumbered(bo.title) &&
			bok.IsCountedChapter(bo.names[0]) {
			counted++
		}
	}
	for _, bo := range parts {
		if opens(bo) && (counted > 1 || !bok.IsNumbered(bo.title)) {
			ut = append(ut, bo)
		}
	}
	return ut
}

// setParts set bolken paa kapitli hans. Det fyrste lyt opna med tvo
// yverskrifter: bolken, og so kapitlet. files er fili til kvart kapittel.
func (b *Bok) setParts(parts []contentsPart, files []string) {
	stad := map[string]int{}
	for i, f := range files {
		stad[f] = i
	}
	opens := func(bo contentsPart) bool {
		i, ok := stad[bo.files[0]]
		if !ok {
			return false
		}
		bb := b.Kapittel[i].Blokker
		return len(bb) > 1 && bb[0].Slag == bok.Yverskrift &&
			bb[1].Slag == bok.Yverskrift && text(bb[0]) == bo.title &&
			text(bb[1]) == bo.names[0]
	}
	for _, bo := range trueParts(parts, opens) {
		i := stad[bo.files[0]]
		b.Kapittel[i].Blokker[0].Nivaa = 1
		b.Kapittel[i].Tittel = bo.names[0]
		for _, f := range bo.files {
			if j, ok := stad[f]; ok {
				b.Kapittel[j].Bolk = bo.title
			}
		}
	}
}
