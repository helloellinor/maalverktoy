package epub

// Bolkar som hev si eigi sida i boki: «[ I ]», og so «Kua».
// Kapitli kjem etter, kvart i si fil.

import (
	"encoding/xml"
	"path"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"aasen/internal/bok"
)

// listedUnder er innhaldslista: fili til kvar rad, og fili til rada ho
// stend under, eller "".
func listedUnder(p pakke, post map[string]element, mappe string,
	les lesar) map[string]string {
	ut := map[string]string{}
	for _, e := range p.Manifest {
		if !strings.Contains(" "+e.Eigen+" ", " nav ") {
			continue
		}
		sti := fullSti(mappe, e.Href)
		if raatt, err := les(sti); err == nil {
			if rot, err := lesXhtml(raatt); err == nil {
				navUnder(rot, path.Dir(sti), "", false, ut)
			}
		}
	}
	e, ok := post[p.Spine.Toc]
	if len(ut) > 0 || !ok {
		return ut
	}
	sti := fullSti(mappe, e.Href)
	raatt, err := les(sti)
	var ncx struct {
		Punkt []navPunkt `xml:"navMap>navPoint"`
	}
	if err != nil || xml.Unmarshal(raatt, &ncx) != nil {
		return ut
	}
	var walk func([]navPunkt, string)
	walk = func(pp []navPunkt, over string) {
		for _, np := range pp {
			f := fullSti(path.Dir(sti), np.Innhald.Src)
			setUnder(ut, f, over)
			walk(np.Under, f)
		}
	}
	walk(ncx.Punkt, "")
	return ut
}

func navUnder(n *html.Node, mappe, over string, toc bool,
	ut map[string]string) {
	if n.DataAtom == atom.Nav {
		t := attr(n, "type")
		toc = t == "" || strings.Contains(t, "toc")
	}
	if toc && n.DataAtom == atom.Li {
		if a := child(n, atom.A); a != nil {
			f := fullSti(mappe, attr(a, "href"))
			setUnder(ut, f, over)
			over = f
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		navUnder(c, mappe, over, toc, ut)
	}
}

// setUnder: den fyrste rada som peikar paa fili, gjeld.
func setUnder(ut map[string]string, f, over string) {
	if _, ok := ut[f]; !ok && f != over {
		ut[f] = over
	}
}

// partPage er namnet paa bolken naar sida ikkje hev anna enn det: merket,
// og kann henda ein tittel under. Elles er det tomt. «12» aaleine er
// nummeret paa eit kapittel.
func (k *Kapittel) partPage() string {
	bb := k.Blokker
	if len(bb) == 0 || len(bb) > 2 {
		return ""
	}
	for _, bl := range bb {
		if bl.Slag != bok.Yverskrift || text(bl) == "" {
			return ""
		}
	}
	mark := bok.PartMark(text(bb[0]))
	if mark == "" || mark[0] <= '9' {
		return ""
	}
	name := mark
	switch {
	case len(bb) == 1:
	case bok.IsNumbered(mark):
		name = strings.TrimSuffix(mark, ".") + ". " + text(bb[1])
	default:
		name += ": " + text(bb[1])
	}
	// Er det same namnet i innhaldslista, gjeld skrivemaaten der.
	if _, ok := bok.Like(name, k.Tittel); ok {
		return k.Tittel
	}
	return name
}

// setPartPages set bolken paa kapitli etter kvar bolkside. Det lyt vera
// minst tvo slike sidor; ei aaleine kann vera kva som helst. Bolken
// varer til den neste, eller til eit kapittel som stend utanfor honom i
// innhaldslista: «Takk». under er listedUnder.
func (b *Bok) setPartPages(under map[string]string, files []string) {
	names, pages := make([]string, len(files)), 0
	for i := range files {
		k := &b.Kapittel[i]
		if k.Bolk != "" {
			return // bolkane er alt funne
		}
		// Etter ei bolkside kjem eit kapittel.
		if names[i] = k.partPage(); names[i] != "" {
			if i > 0 && names[i-1] != "" {
				return
			}
			pages++
		}
	}
	if pages < 2 || names[len(names)-1] != "" {
		return
	}
	part := -1
	for i, f := range files {
		k := &b.Kapittel[i]
		if names[i] != "" {
			part, k.PartPage = i, true
			k.Blokker[0].Nivaa = 1
		} else if over, listed := under[f]; part >= 0 && listed &&
			over != files[part] && !bok.IsCountedChapter(k.Tittel) {
			part = -1
		}
		if part >= 0 {
			k.Bolk = names[part]
		}
	}
}
