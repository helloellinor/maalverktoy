# The reading list

Web articles saved to read in the reader. «Leseliste» is a working
label (`listName` in `articles.go`).

The articles lie in `bøker/artiklar` (flag `-articles`). They are other
people's text, so the folder is outside git, and tests use invented
text.

## Saving

- Paste a link on the page `/articles`.
- From outside: `POST /api/v1/articles`.

The endpoint takes JSON, or a form with the same fields:

    {"url": "https://…", "html": "<!doctype html>…"}

`url` may be a shared text with the link inside. `html` is optional: the
page as the browser has it. With it, a page behind a login is saved as
the subscriber sees it. Without it, the server fetches the page. At most
14 MB.

The answer:

    {"id": "art-…", "title": "…", "site": "…", "minutes": 11,
     "extent": "whole", "new": true,
     "message": "Lagra: … · 11 min"}

`message` is ready to show. `extent` is `whole`, `opening` or `unsure`.
`new` is false when the article was there already. A failure has `error`
and `message`, with status 400 (no address), 422 (no article on the
page) or 502 (the page did not answer).

When the reader runs with login (`-accounts`), send the header
`Authorization: Bearer <phone token>`. The owner makes the token under
Lesarar → Telefonar → Legg til telefon; it is shown once. The list is the
owner's: friends have none.

## The Safari Shortcut

For iPhone, iPad and Mac. First, once: Settings → Apps → Shortcuts →
Advanced → Allow Running Scripts. (On a Mac: Shortcuts → Settings →
Advanced.)

Make a new shortcut, and in its details turn on **Show in Share Sheet**,
accepting only **Safari web pages**. Then these actions:

1. **Run JavaScript on Web Page**, on *Shortcut Input*:

       completion({
         url: location.href,
         html: document.documentElement.outerHTML
       });

2. **Get Dictionary Value**: `url` in *JavaScript Result*.
3. **Get Dictionary Value**: `html` in *JavaScript Result*.
4. **Get Contents of URL**: `https://<the reader>/api/v1/articles`
   - Method: POST
   - Headers, with login: `Authorization`, with the value
     `Bearer <phone token>`
   - Request Body: JSON, with two Text fields: `url` is the value from
     2, `html` the value from 3.
5. **Get Dictionary Value**: `message` in *Contents of URL*.
6. **Show Notification**: the value from 5.

In Safari: Share → the shortcut. The phone must reach the reader.

An app with a share menu can post the same, with `url` alone.

## What is kept

An article is a book in the shared model (`SPEC.md`) with one part:

    <id>/book.json       the text, as blocks a1.b1, a1.b2 …
    <id>/article.json    site, day, length, when it was saved
    <id>/img/            the pictures, copied when saved
    <id>/state.json      unread/read/archived, corrected author
    ids/<id>.json        the table that keeps the block ids

The model has a `figure` block, `href` on runs and `extent` on the book
for this. A list item is a `para` with `•` or `1.` as its number.

A saved copy never changes, so a block id and an offset hold for good:
notes and highlights can point at them. One exception: an opening gives
way to a fuller copy sent from the browser. The blocks that were there
keep their ids, and the opening is kept beside it.

Cards, answers and the reading place are in the reader's log, as for any
book. An article is in `/api/v1/library` until it is archived, and «Ta
med» takes it along with its pictures and lookups.

## Whole, or only the opening

A page that says it is locked, or that states more words than came
along, is marked in the list and in the article. In the list its title
goes to the paper's own page.

## Lookup

The article's language is the page's own claim checked against the text.

- Nynorsk and Bokmål: the reader's own order of sources.
- Danish: the order used for Ibsen.
- English and the rest: English Wiktionary, and the origin from
  `/kjede`. No Norwegian dictionary is asked.
