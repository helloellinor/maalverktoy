package article

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// facts is what the page itself states about the article, in its
// metadata. Nothing here is guessed from the text.
type facts struct {
	title, site, author string
	published           string // 2006-01-02
	lang                string
	picture             string
	feed                string
	words               int      // stated length, 0: not stated
	notFree             bool     // the page says it is not free
	lockedParts         []string // CSS selectors of what is not free
}

// articleTypes are the schema.org types that are the article itself.
var articleTypes = map[string]bool{"Article": true,
	"NewsArticle": true, "BlogPosting": true, "Report": true,
	"ReportageNewsArticle": true, "OpinionNewsArticle": true,
	"AnalysisNewsArticle": true, "ReviewNewsArticle": true,
	"BackgroundNewsArticle": true, "ScholarlyArticle": true,
	"TechArticle": true}

// paperNames are papers that misspell their own name in the metadata.
var paperNames = map[string]string{"dagogtid": "Dag og Tid"}

func readFacts(doc *html.Node, base *url.URL) facts {
	metas := readMetas(doc)
	meta := func(keys ...string) string {
		for _, k := range keys {
			if len(metas[k]) > 0 {
				return metas[k][0]
			}
		}
		return ""
	}

	// The site first: its own name is no author.
	f := facts{site: meta("og:site_name", "application-name")}
	if name := paperNames[f.site]; name != "" {
		f.site = name
	}
	f.jsonLD(doc)
	f.title = first(f.title, meta("og:title", "twitter:title"))
	names := metas["article:author"]
	if len(names) == 0 {
		names = metas["author"]
	}
	f.author = first(f.author, authorLine(names, f.site))
	f.published = first(f.published,
		day(meta("article:published_time", "date", "dc.date",
			"citation_publication_date")))
	f.picture = webLink(base,
		meta("og:image:secure_url", "og:image"))
	for _, h := range findAll(doc, atom.Html) {
		f.lang = first(attr(h, "lang"), f.lang)
	}
	f.lang = first(f.lang, meta("og:locale"))
	if strings.EqualFold(meta("article:content_tier"), "locked") {
		f.notFree = true
	}
	f.feed = feedLink(doc, base)
	f.words = max(f.words, statedWords(doc))
	return f
}

func readMetas(doc *html.Node) map[string][]string {
	metas := map[string][]string{}
	for _, m := range findAll(doc, atom.Meta) {
		key := first(attr(m, "property"), attr(m, "name"))
		if v := oneLine(attr(m, "content")); v != "" {
			key = strings.ToLower(key)
			metas[key] = append(metas[key], v)
		}
	}
	return metas
}

func feedLink(doc *html.Node, base *url.URL) string {
	for _, l := range findAll(doc, atom.Link) {
		if attr(l, "rel") != "alternate" {
			continue
		}
		switch attr(l, "type") {
		case "application/atom+xml", "application/rss+xml":
			return webLink(base, attr(l, "href"))
		}
	}
	return ""
}

func first(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// ---- JSON-LD ---------------------------------------------------------

type object = map[string]any

func (f *facts) jsonLD(doc *html.Node) {
	var nodes []object
	for _, s := range findAll(doc, atom.Script) {
		if attr(s, "type") != "application/ld+json" ||
			s.FirstChild == nil {
			continue
		}
		var v any
		if json.Unmarshal([]byte(s.FirstChild.Data), &v) == nil {
			nodes = append(nodes, objectsIn(v)...)
		}
	}
	byId := map[string]object{}
	for _, n := range nodes {
		if id := str(n["@id"]); id != "" && n["name"] != nil {
			byId[id] = n
		}
	}
	for _, n := range nodes {
		if isArticle(n) {
			f.articleObject(n, byId)
		}
	}
}

func (f *facts) articleObject(n object, byId map[string]object) {
	f.title = first(f.title, str(n["headline"]), str(n["name"]))
	paper := strings.Join(namesIn(n["publisher"], byId), ", ")
	f.site = first(f.site, paper)
	f.author = first(f.author,
		authorLine(namesIn(n["author"], byId), f.site))
	f.published = first(f.published, day(str(n["datePublished"])))
	f.lang = first(f.lang, langIn(n["inLanguage"]))
	f.words = max(f.words, number(n["wordCount"]))
	if saysNo(n["isAccessibleForFree"]) {
		f.notFree = true
	}
	for _, p := range list(n["hasPart"]) {
		o, _ := p.(object)
		css := str(o["cssSelector"])
		if saysNo(o["isAccessibleForFree"]) && css != "" {
			f.notFree = true
			f.lockedParts = append(f.lockedParts, css)
		}
	}
}

// objectsIn gives the top-level objects, and those in @graph.
func objectsIn(v any) []object {
	var out []object
	for _, e := range list(v) {
		if o, ok := e.(object); ok {
			out = append(out, o)
			out = append(out, objectsIn(o["@graph"])...)
		}
	}
	return out
}

func list(v any) []any {
	switch v := v.(type) {
	case nil:
		return nil
	case []any:
		return v
	}
	return []any{v}
}

func str(v any) string {
	s, _ := v.(string)
	return oneLine(html.UnescapeString(s))
}

func number(v any) int {
	switch v := v.(type) {
	case float64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	}
	return 0
}

func saysNo(v any) bool {
	s, _ := v.(string)
	return v == false || strings.EqualFold(s, "false")
}

func isArticle(n object) bool {
	for _, t := range list(n["@type"]) {
		if articleTypes[str(t)] {
			return true
		}
	}
	return false
}

// namesIn reads the names of people or papers, by reference too.
func namesIn(v any, byId map[string]object) []string {
	var out []string
	for _, e := range list(v) {
		switch e := e.(type) {
		case string:
			out = append(out, oneLine(e))
		case object:
			byRef := byId[str(e["@id"])]
			out = append(out,
				first(str(e["name"]), str(byRef["name"])))
		}
	}
	return out
}

func langIn(v any) string {
	for _, e := range list(v) {
		if o, ok := e.(object); ok {
			return first(str(o["alternateName"]), str(o["name"]))
		}
		if s := str(e); s != "" {
			return s
		}
	}
	return ""
}

// day keeps the date of a time stamp, as the page wrote it.
func day(s string) string {
	if len(s) < 10 {
		return ""
	}
	if _, err := time.Parse("2006-01-02", s[:10]); err != nil {
		return ""
	}
	return s[:10]
}

// wordCountRE finds a length stated in a page's scripts, as Dag og Tid
// does for its statistics: "wordCount": "326".
var wordCountRE = regexp.MustCompile(`"wordCount"\s*:\s*"?(\d+)`)

// statedWords is that length, when all the scripts agree on one: other
// numbers may be about other articles on the page.
func statedWords(doc *html.Node) int {
	found := 0
	for _, s := range findAll(doc, atom.Script) {
		if s.FirstChild == nil ||
			attr(s, "type") == "application/ld+json" {
			continue
		}
		text := s.FirstChild.Data
		for _, m := range wordCountRE.FindAllStringSubmatch(text, -1) {
			n, _ := strconv.Atoi(m[1])
			if found != 0 && n != found {
				return 0
			}
			found = n
		}
	}
	return found
}
