# Framlegg: all marks and notes in one place, and sending excerpts

The reader chose A, with B as a second view, and all four ways to send. The
page is built: `cmd/tenar/allmarks.go` and `excerpts.go`, and SPEC.md under
Excerpts. This folder is the drawing it came from. The books, authors and words
in them are made up. The words on the buttons
are from before the names were chosen: «Merke», «Sitat» and «Del».

    FIREFOX=<path to firefox> node docs/mocks/marks/shoot.mjs <folder>

`view.html?view=list`, `notebook`, `cards` and `pick` are the pages,
`pair.html` shows one at Mac and phone width, and `ways.html` is the four
ways to send. They use tenar's own stylesheets.

## What was there before

- Marks and notes are the events `mark.set`, `mark.delete` and `note.set`
  in each reader's log. The words themselves are in `mark.set`.
- `GET /marks/{id}` gives the marks of one book, where they are now. Nothing
  gives them across books.
- The list in a book already jumps to a mark on another page, through
  `sessionStorage`. The new page can use the same way.
- The time kept with a mark is that of its last `mark.set`, so changing the
  line changes the date. To group by the day it was made, `drill.State` must
  keep the first time too.
- Not every book has printed page numbers. Then the chapter stands alone.

## The three layouts

- **A, list**: by book, in reading order; the books in a column beside it.
- **B, notebook**: by day; the book's words left, the reader's own right.
- **C, cards**: a tray for each book, a card for each mark.

All need one new page and one Go handler that reads the reader's own state.
It takes words and places from the log and opens no books, so it is quick.
Search and the four lines filter in the browser.

## Sending

| Way | Needs |
|---|---|
| Plain text | Nothing on the server. The phone's `Mark.quote` is the form |
| Picture | Drawn in the browser. A long excerpt makes a taller picture |
| Read-only page | A stored copy, an open route, and a way to take it back |
| Svar chat | A chat picker in Svar, which takes `eg.svar:/share` on the Mac |

The read-only page keeps a copy of the chosen words, author, title and place
and nothing else: no book id, no way into the book, no note unless chosen.
Its address is a random token, stored only as a hash, as sessions are. It
opens without a login, asks search engines to stay away, has a limit on
length, and is gone when the reader takes it back.
