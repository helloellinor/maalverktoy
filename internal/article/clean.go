package article

import (
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"aasen/internal/bok"
)

// Readability finds the article, but takes some of the site along when
// the article is short or in many boxes. clean goes before it, tidy
// after it.

// notText are the names sites give their cookie notices.
var notText = regexp.MustCompile(
	`(?i)cookie|consent|gdpr|onetrust|newsletter`)

// clean takes out of the page what is never the article: the site's own
// header and footer, menus, cookie notices and paid pictures.
func clean(doc *html.Node, page *url.URL) {
	var drop []*html.Node
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && isSite(n, page) {
			drop = append(drop, n)
		}
	}
	for _, n := range drop {
		if n.Parent != nil {
			n.Parent.RemoveChild(n)
		}
	}
}

func isSite(n *html.Node, page *url.URL) bool {
	switch n.DataAtom {
	case atom.Html, atom.Body, atom.Main, atom.Article:
		return false
	case atom.Nav:
		return true
	case atom.Header, atom.Footer: // an article can have its own
		return !inArticle(n)
	case atom.A:
		return isAdvert(n, page)
	case atom.Div, atom.Section, atom.Aside:
		return notText.MatchString(attr(n, "id")) &&
			len(findAll(n, atom.Article)) == 0
	}
	return false
}

func inArticle(n *html.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.DataAtom == atom.Main || p.DataAtom == atom.Article {
			return true
		}
	}
	return false
}

// isAdvert: a picture that links to another site and counts the clicks.
func isAdvert(a *html.Node, page *url.URL) bool {
	u, err := url.Parse(attr(a, "href"))
	if err != nil || u.Host == "" || u.Host == page.Host {
		return false
	}
	return strings.Contains(u.RawQuery, "utm_") &&
		len(findAll(a, atom.Img)) > 0
}

// moreRE are headings over links to other articles.
var moreRE = regexp.MustCompile(`(?i)^(relaterte? (saker|artiklar|` +
	`artikler)|les (også|meir|mer)|meir om|mer om|siste saker|` +
	`mest lese|mest lest|related( articles| stories| posts)?|` +
	`read (more|next)|more from .*|you may also like)[: ]*$`)

// publishedRE is a line that says when, as the metadata does already.
var publishedRE = regexp.MustCompile(
	`(?i)^(publisert|oppdatert|sist oppdatert|published|updated)\b.*\d`)

// tidy drops what is left of the site around the article: everything
// from a heading over other articles near the end, links to other pages
// at the end, headings with nothing under them, and scene breaks that
// part nothing.
func tidy(blocks []*bok.Blokk) []*bok.Blokk {
	total, seen := words(blocks), 0
	for i, b := range blocks {
		seen += words(blocks[i : i+1])
		if isMore(b) && seen*4 > total*3 {
			blocks = blocks[:i]
			break
		}
	}
	for len(blocks) > 0 {
		last := blocks[len(blocks)-1]
		if last.Slag != bok.Skil && last.Slag != bok.Yverskrift &&
			!onlyLinks(last) {
			break
		}
		blocks = blocks[:len(blocks)-1]
	}
	var out []*bok.Blokk
	for _, b := range blocks {
		n := len(out)
		if b.Slag == bok.Skil && (n == 0 || out[n-1].Slag == bok.Skil) {
			continue
		}
		t := b.Tekst()
		if b.Slag == bok.Avsnitt && len(t) < 90 &&
			publishedRE.MatchString(t) {
			continue
		}
		out = append(out, b)
	}
	return out
}

func isMore(b *bok.Blokk) bool {
	return (b.Slag == bok.Yverskrift || b.Slag == bok.Avsnitt) &&
		moreRE.MatchString(b.Tekst())
}

func onlyLinks(b *bok.Blokk) bool {
	if b.Slag == bok.Figure || b.Slag == bok.Tabell {
		return false
	}
	for _, r := range b.Bitar {
		plain := strings.Trim(r.T, " \n,·|/•")
		if r.Href == "" && plain != "" {
			return false
		}
	}
	return true
}

// trimStart drops the title where the text repeats it.
func trimStart(blocks []*bok.Blokk, title string) []*bok.Blokk {
	for i, b := range blocks[:min(3, len(blocks))] {
		if b.Slag == bok.Yverskrift &&
			strings.EqualFold(b.Tekst(), title) {
			return without(blocks, i)
		}
	}
	return blocks
}

func without(blocks []*bok.Blokk, i int) []*bok.Blokk {
	return append(blocks[:i:i], blocks[i+1:]...)
}
