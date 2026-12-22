package article

import (
	"errors"
	"net/url"
	"strings"

	"aasen/internal/bok"
	"aasen/internal/epub"

	readability "codeberg.org/readeck/go-readability/v2"
	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Why a link can not be saved, when the network is not to blame.
var (
	ErrNoText  = errors.New("no article on the page")
	ErrAddress = errors.New("not a web address")
)

// draft is an article read from a page, before its pictures and its
// date from the feed are fetched and it is frozen.
type draft struct {
	book   *bok.Bok // without its part
	meta   Meta
	blocks []*bok.Blokk
	feed   string
}

// read makes a draft of a page. loggedIn says that the page came from
// the reader's own browser, where they may be logged in to the paper.
func read(doc *html.Node, page *url.URL, loggedIn bool) (*draft, error) {
	f := readFacts(doc, page)
	clean(doc, page)
	art, err := readability.FromDocument(doc, page)
	if err != nil || art.Node == nil {
		return nil, ErrNoText
	}
	blocks := toBlocks(art.Node, page)

	site := first(f.site, art.SiteName(),
		strings.TrimPrefix(page.Hostname(), "www."))
	title := cleanTitle(first(f.title, art.Title(), site), site)
	blocks = trimStart(blocks, title)
	author := first(f.author,
		authorLine([]string{art.Byline()}, site))
	name, i := bylineIn(blocks)
	if i >= 0 && (author == "" || strings.Contains(author, name)) {
		author = first(author, name)
		blocks = without(blocks, i)
	}
	blocks = tidy(blocks)
	n := words(blocks)
	if n == 0 || n < stubText && !f.notFree && !hasPicture(blocks) {
		return nil, ErrNoText
	}
	if f.picture != "" && !hasPicture(blocks) {
		lead := &bok.Blokk{Slag: bok.Figure,
			Picture: &bok.Picture{Src: f.picture}}
		blocks = append([]*bok.Blokk{lead}, blocks...)
	}

	text := textOf(blocks)
	lang := language(f.lang, text)
	book := &bok.Bok{Slag: Kind, Tittel: title, Forf: author,
		Maal: lang, Kjelde: page.String()}
	if e := extent(f, doc, text, n, loggedIn); e != Whole {
		book.Extent = e
	}
	return &draft{feed: f.feed, blocks: blocks, book: book,
		meta: Meta{Site: site, Published: f.published, Words: n,
			Stated: f.words}}, nil
}

// stubText in words: less than this is no article, only a page that
// wants JavaScript, or wants to know whether you are a robot.
const stubText = 20

// cleanTitle takes the paper's name and a subscriber's mark off.
func cleanTitle(t, site string) string {
	for _, sep := range []string{" - ", " | ", " – ", " — "} {
		i := strings.LastIndex(t, sep)
		if i > 0 && strings.EqualFold(t[i+len(sep):], site) {
			t = t[:i]
		}
	}
	return strings.TrimSpace(strings.TrimPrefix(t, "(+)"))
}

func hasPicture(blocks []*bok.Blokk) bool {
	for _, b := range blocks {
		if b.Picture != nil {
			return true
		}
	}
	return false
}

// ---- How much came through ------------------------------------------

// wholeShare of the stated length counts as the whole article. The rest
// is captions and boxes, which papers count and tidy drops.
const (
	wholeShare = 0.8
	sureShare  = 0.95
)

// lockNotices end an opening. They are looked for at the end of the
// text only.
var lockNotices = []string{
	"logg inn for å les", "logg inn for å fortset",
	"abonner for å les", "du må ha abonnement",
	"subscribe to continue", "subscribe to read",
	"to continue reading", "log in to read", "sign in to read",
}

// offers can stand under a whole, open article too. They count only
// when the text is short, or the page says it is not free.
var offers = []string{
	"bli abonnent", "ver abonnent", "for abonnentar",
	"for abonnenter", "allereie abonnent", "allerede abonnent",
	"kjøp tilgang", "already a subscriber", "for subscribers only",
}

// shortText in words: an opening is seldom longer.
const shortText = 300

// extent compares what came through with what the paper states. An
// opening often reads like a finished piece, so the text alone never
// settles it.
func extent(f facts, doc *html.Node, text string, n int,
	loggedIn bool) string {
	if f.words > 0 && float64(n) < wholeShare*float64(f.words) {
		return Opening
	}
	low := strings.ToLower(text)
	if len(low) > 600 {
		low = strings.ToValidUTF8(low[len(low)-600:], "")
	}
	// A stated length far below what came through is no length at all
	// (Framtida states 9 words for a long piece).
	if f.words > 0 && f.words >= n/2 {
		// as long as the paper says; but a locked paper that lets
		// nearly all of a short piece through may still keep its end
		sure := float64(n) >= sureShare*float64(f.words)
		if f.notFree && !loggedIn && !sure {
			return Unsure
		}
		return Whole
	}
	if containsAny(low, lockNotices) ||
		(f.notFree || n < shortText) && containsAny(low, offers) {
		return Opening
	}
	switch {
	case !f.notFree:
		return Whole
	case lockedPartIsHere(f, doc):
		return Whole
	case loggedIn:
		return Unsure
	}
	return Opening
}

func containsAny(s string, parts []string) bool {
	for _, p := range parts {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

// lockedPartIsHere says whether the part the paper marks as not free is
// on the page with text in it.
func lockedPartIsHere(f facts, doc *html.Node) bool {
	for _, css := range f.lockedParts {
		sel, err := cascadia.Parse(css)
		if err != nil {
			continue
		}
		for _, n := range cascadia.QueryAll(doc, sel) {
			if words(toBlocks(n, nil)) > 100 {
				return true
			}
		}
	}
	return false
}

// ---- Language --------------------------------------------------------

// language settles which language the article is in. Papers state it,
// but some state Bokmål for everything or only "no"; between Nynorsk,
// Bokmål and English the text itself decides.
func language(stated, text string) string {
	base, _, _ := strings.Cut(
		strings.ReplaceAll(strings.ToLower(stated), "_", "-"), "-")
	switch base {
	case "", "no", "nn", "nb", "en":
	default:
		if len(base) == 2 || len(base) == 3 {
			return base
		}
		base = ""
	}
	if g := epub.GjetMaal(text, "nn", "nb", "en"); g != "" {
		return g
	}
	if base == "" || base == "no" {
		return "nb"
	}
	return base
}

// ---- Address ---------------------------------------------------------

// trackers are parameters that say where a link was shared, and nothing
// about the page.
func isTracker(key string) bool {
	switch key {
	case "fbclid", "gclid", "igshid", "mc_cid", "mc_eid", "si":
		return true
	}
	return strings.HasPrefix(key, "utm_")
}

// CleanURL checks an address and takes off what is not the page: the
// trackers and the place on the page.
func CleanURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw != "" && !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, ErrAddress
	}
	if u.Scheme != "http" && u.Scheme != "https" ||
		!strings.Contains(u.Hostname(), ".") || u.User != nil {
		return nil, ErrAddress
	}
	u.Host = strings.ToLower(u.Host)
	u.Fragment, u.RawFragment = "", ""
	q := u.Query()
	n := len(q)
	for k := range q {
		if isTracker(k) {
			q.Del(k)
		}
	}
	if len(q) != n {
		u.RawQuery = q.Encode()
	}
	return u, nil
}

func parsePage(s string) (*html.Node, error) {
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return nil, err
	}
	if len(findAll(doc, atom.Body)) == 0 {
		return nil, ErrNoText
	}
	return doc, nil
}
