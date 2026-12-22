package main

// The reading list: web articles saved to read here, kept apart from
// the books. An article is a book in the shared model with one part, so
// lookup, cards, the reading place and offline reading work as in any
// other. How they are saved is in internal/article; how to save one
// from Safari or the phone is in ARTICLES.md.
//
// The list belongs to the owner. friendView does not name it, so a
// friend has none, and gets no routes to it.

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"aasen/internal/article"
	"aasen/internal/bok"
	"aasen/internal/epub"
)

// listName is a working label: the user has not chosen the name yet
// (Leseliste, Lesnad or Gøymt).
const listName = "Leseliste"

// The articles are other people's text: the folder is outside git.
var articleDir = flag.String("articles", "bøker/artiklar",
	"mappa med dei lagra artiklane (utanfor git)")

func init() {
	bibliotekFunc["listName"] = func() string { return listName }
	bibliotekFunc["day"] = nynorskDay
	bibliotekFunc["runs"] = epub.Runs
}

func (b *Bibliotek) openArticles() {
	b.articles = article.Open(*articleDir)
	log.Printf("%d artiklar i %s", b.articles.Len(), *articleDir)
}

// article finds a saved article, also when there is no list.
func (b *Bibliotek) article(id string) (*article.Entry, bool) {
	if b.articles == nil {
		return nil, false
	}
	return b.articles.Get(id)
}

// ---- Articles among the books ----------------------------------------

// model gives a book in the shared model. The articles are not in
// b.modell, for they come and go while the reader runs.
func (b *Bibliotek) model(id string) *bok.Bok {
	if m := b.modell[id]; m != nil {
		return m
	}
	if e, ok := b.article(id); ok {
		return e.Model
	}
	return nil
}

func (b *Bibliotek) findBlock(book, id string) (blokkstad, bool) {
	return modellar{book: b.model(book)}.finn(book, id)
}

// anyBook gives a book as the shelf sees it, an article too.
func (b *Bibliotek) anyBook(id string) *hyllebok {
	if bk := b.hylla().etter[id]; bk != nil {
		return bk
	}
	if e, ok := b.article(id); ok {
		return articleBook(e)
	}
	return nil
}

// allBooks are the books on the shelf and the articles in the list,
// without the archive.
func (b *Bibliotek) allBooks() []*hyllebok {
	all := append([]*hyllebok(nil), b.hylla().bøker...)
	if b.articles == nil {
		return all
	}
	for _, status := range []string{article.Unread, article.Read} {
		for _, e := range b.articles.List(status) {
			all = append(all, articleBook(e))
		}
	}
	return all
}

func articleBook(e *article.Entry) *hyllebok {
	link := veg("/articles/%s", e.Id())
	return &hyllebok{Id: e.Id(), Tittel: e.Title(),
		Forfattar: e.Byline(), Lenkja: link, Ord: e.Words,
		Delar: []bokdel{{Tittel: e.Title(), Namn: e.Title(),
			Lenkja: link, Ord: e.Words}}}
}

// articleKind is the order of sources for an article: Norwegian has
// its own, Danish goes with Ibsen, and the rest are foreign.
func (b *Bibliotek) articleKind(id string) (string, bool) {
	e, ok := b.article(id)
	if !ok {
		return "", false
	}
	if e.Lang() == "da" {
		return "ibsen", true
	}
	return e.Lang(), true
}

// pictureLinks are what an article needs besides its page.
func pictureLinks(e *article.Entry) []string {
	var links []string
	for _, bl := range e.Blocks() {
		if bl.Picture != nil {
			links = append(links, veg("/articles/%s/img/%s", e.Id(),
				bl.Picture.Src))
		}
	}
	return links
}

// ---- Pages -----------------------------------------------------------

type articleTab struct {
	Status, Name string
	On           bool
}

type articleRow struct {
	*article.Entry
	Link string // to the reading place
	Left int    // minutes left, 0: not begun
}

type articleList struct {
	Tabs    []articleTab
	Status  string
	Entries []articleRow
	Failed  string // why the last link was not saved
	Address string // that link
	Due     int    // cards due
}

type articlePage struct {
	*article.Entry
	Top toppdata
}

var tabNames = [][2]string{{article.Unread, "Ulesne"},
	{article.Read, "Lesne"}, {article.Archived, "Arkiv"}}

func (b *Bibliotek) articleList(status string) articleList {
	if status != article.Read && status != article.Archived {
		status = article.Unread
	}
	l := articleList{Status: status, Due: b.kort.forfalne()}
	for _, e := range b.articles.List(status) {
		row := articleRow{Entry: e}
		place := b.plass.hent(e.Id())
		row.Link = articleBook(e).Attende(place)
		if place != nil {
			row.Left = e.MinutesLeft(place.Blokk)
		}
		l.Entries = append(l.Entries, row)
	}
	for _, t := range tabNames {
		on := t[0] == status
		l.Tabs = append(l.Tabs, articleTab{t[0], t[1], on})
	}
	return l
}

var months = strings.Fields("januar februar mars april mai juni juli " +
	"august september oktober november desember")

func nynorskDay(s string) string {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d. %s %d", t.Day(), months[t.Month()-1],
		t.Year())
}

func (b *Bibliotek) articleRoutes(mux *http.ServeMux,
	show func(http.ResponseWriter, string, any)) {
	if b.articles == nil {
		return
	}
	mux.HandleFunc("GET /articles", func(w http.ResponseWriter,
		r *http.Request) {
		show(w, "articles.html", b.articleList(r.FormValue("status")))
	})
	mux.HandleFunc("GET /articles/{id}", func(w http.ResponseWriter,
		r *http.Request) {
		e, ok := b.article(r.PathValue("id"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		show(w, "article.html", articlePage{e, b.topp(e.Id(), 0)})
	})
	mux.HandleFunc("GET /articles/{id}/img/{name}", b.articlePicture)
	mux.HandleFunc("GET /api/v1/books/{id}/img/{name}",
		b.articlePicture)
	mux.HandleFunc("POST /articles", ownPages(func(
		w http.ResponseWriter, r *http.Request) {
		addr := r.FormValue("url")
		_, _, err := b.articles.Save(r.Context(), findAddress(addr), "")
		if err != nil {
			log.Printf("article: %v", err)
			l := b.articleList(article.Unread)
			l.Failed, _ = saveFailure(err)
			l.Address = addr
			show(w, "articles.html", l)
			return
		}
		http.Redirect(w, r, veg("/articles"), http.StatusSeeOther)
	}))
	mux.HandleFunc("POST /articles/{id}", ownPages(b.changeArticle))
	mux.HandleFunc("POST /api/v1/articles",
		ownPages(b.saveFromOutside))
}

func (b *Bibliotek) articlePicture(w http.ResponseWriter,
	r *http.Request) {
	file, ok := b.articles.Picture(r.PathValue("id"),
		r.PathValue("name"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, file)
}

// changeArticle sets what the form names: status or author.
func (b *Bibliotek) changeArticle(w http.ResponseWriter,
	r *http.Request) {
	id := r.PathValue("id")
	e, ok := b.article(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	r.ParseForm()
	form := r.PostForm
	status := form.Get("status")
	switch status {
	case "", article.Unread, article.Read, article.Archived:
	default:
		http.Error(w, "unknown status", http.StatusBadRequest)
		return
	}
	err := b.articles.Update(id, func(s *article.State) {
		if status != "" {
			s.Status = status
		}
		if form.Has("author") {
			s.Author = oneLine(form.Get("author"), 200)
		}
	})
	if err != nil {
		log.Printf("article %s: %v", id, err)
		http.Error(w, "vart ikkje lagra",
			http.StatusInternalServerError)
		return
	}
	to := veg("/articles?status=%s", e.State.Status)
	if form.Has("author") {
		to = veg("/articles/%s", id)
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func oneLine(s string, most int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	return string(r[:min(len(r), most)])
}
