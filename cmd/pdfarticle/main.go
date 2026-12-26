// pdfarticle saves a web page that was printed to PDF on the reading
// list, for sites that let in browsers only.
//
//	go run ./cmd/pdfarticle -to <folder> page.pdf
//
// It needs pdftohtml and pdfinfo (brew install poppler). Title, author
// and address are taken from the PDF; the flags go before them. Safari
// prints the address when «Print headers and footers» is on. Pictures
// are not taken along. The folder is laid out like bøker/artiklar
// (cmd/tenar/ARTICLES.md), and is other people's text: keep it outside
// git.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"

	"aasen/internal/article"
)

func main() {
	log.SetFlags(0)
	to := flag.String("to", "bøker/artiklar", "folder of articles")
	link := flag.String("url", "", "the address of the page")
	title := flag.String("title", "", "the title")
	author := flag.String("author", "", "the author")
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	e, isNew, err := save(*to, flag.Arg(0), *link, *title, *author)
	if err != nil {
		log.Fatal(err)
	}
	if !isNew {
		fmt.Print("was there already: ")
	}
	fmt.Printf("%s  %s · %s · %s · %d words\n", e.Id(), e.Title(),
		e.Byline(), e.Site, e.Words)
}

func save(to, file, link, title, author string) (*article.Entry, bool,
	error) {
	info, err := run("pdfinfo", "-enc", "UTF-8", file)
	if err != nil {
		return nil, false, err
	}
	for _, l := range strings.Split(string(info), "\n") {
		name, value, _ := strings.Cut(l, ":")
		value = strings.TrimSpace(value)
		switch {
		case name == "Title" && title == "":
			title = value
		case name == "Author" && author == "":
			author = value
		}
	}
	if title == "" {
		return nil, false, errors.New("no title in the PDF: use -title")
	}
	raw, err := run("pdftohtml", "-xml", "-i", "-enc", "UTF-8",
		"-stdout", file)
	if err != nil {
		return nil, false, err
	}
	pdf, err := article.ReadPDF(bytes.NewReader(raw), title)
	if err != nil {
		return nil, false, err
	}
	if link == "" {
		link = pdf.URL
	}
	if link == "" {
		return nil, false, errors.New("no address in the PDF: use -url")
	}
	return article.Open(to).Save(context.Background(), link,
		pdf.Page(title, author))
}

func run(name string, args ...string) ([]byte, error) {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		return nil, fmt.Errorf("%s (from poppler): %w", name, err)
	}
	return out, nil
}
