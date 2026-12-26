# The reader's shared format, v1

Two readers follow this: tenar (Go, web) and the one on the phone
(Kotlin). When they disagree, this file and `vectors/` decide. All JSON
is UTF-8; a field that is missing is empty, zero or false. Fields a
reader does not know are kept and passed on.

## Signing in

    Authorization: Bearer <token>

goes with every request to `/api/v1/`. A token is 43 characters of
`A-Z a-z 0-9 _ -`, with nothing to read in it. It opens `/api/v1/` and no
other page. There are two kinds, and a phone need not know which it has:

- one the library made, on the owner's page `/readers`;
- one from Nøklar, the house's own sign-in. How an app gets it is in
  `docs/apps.md` there.

| Answer | Meaning | The phone |
|---|---|---|
| 401 | the token is unknown, or has been ended | signs in again |
| 403 | signed in, but not a reader here | says so |
| 500, 502 | trouble in the library or Nøklar | stays in, tries later |

None of them is a reason to throw away books, or events not sent yet. After
a new sign-in, `dev` in the log tells whether it is the same reader.

**The library's side.** It looks for the token's SHA-256 in
`access/sessions/` first, and Nøklar is not asked about one that is there. A
file that can't be read is a 500. For any other token it asks

    GET /noklar/check?service=bibliotek

on Nøklar's socket, given with `-noklar`; without that flag it is a 401.
Nøklar's 401 and 403 are passed on. Any other answer than a 200 with an
account in it, or none within 3 seconds, is a 502.

The account ids are the same in both. `account` in the answer is the file in
`access/readers/`, and the cards and the log stay in that reader's folder. If
it has no file, but one of the `former` ids has, that is the reader. With no
file at all it is a 403. That file says who the owner is; Nøklar's `owner`
does not count. The library can't put two readers' cards together yet, so it
must not have `joins` in Nøklar's settings.

A 200 is remembered for 10 seconds, counted from before it was asked for, and
nothing else is. So a phone ended at Nøklar is out after 10 seconds at most,
also when Nøklar goes down right after. A reader removed on `/readers` is out
at once.

## Books

    GET /api/v1/library        [{id, kind, title, author, lang, year,
                                 collection, genre, rev, bytes}]
    GET /api/v1/books/{id}.zip ETag = rev
        book.json              the book, with parts:[{id, title, kind}]
        parts/a1.json          {id, title, kind, blocks:[…]}
        lookup.jsonl           the words looked up so far
    GET /api/v1/books/{id}/img/{src}  a picture in a book or article

`collection` is the shelf the book stands on on the web, named as it should
read, and `genre` is what the book calls itself: `Roman`. The genre is often
missing, and an article has neither. The books come in the order of the
shelves, so show the collections in the order they first turn up, and don't
keep a list of them. Two editions of the same work have the same collection.

`bytes` is about how big the package is. The zip has no pictures.

`rev` changes whenever anything in the zip or in this list does, so a reader
fetches a book again only when its `rev` is new. That goes for the format
too: when the server starts to send a new field, as with `kind` on parts, or
decides it in another way, every book it touches gets a new `rev`.

A book is parts, a part is blocks, a block is runs. One model for plays,
the grammar, the reader's own books and saved web articles. An article
has one part; those in the archive are left out of the library.

| Field | On | Meaning |
|---|---|---|
| `kind` | book | `play`, `grammar`, `book`, `article` |
| `source` | book | where the text is from; an article's web address |
| `extent` | article | `opening`: only the start is here; `unsure`: maybe |
| `lang` | book | `da` `nn` `nb` `non`, or an EPUB's own: `en`, `sv` |
| `lang` | block | the same, where it differs from the book's |
| `lang` | article | any language: `en`, `sv` |
| `hyph` | book | the hyphenation pattern: `da`, `nn`, `nb` |
| `cast` | play | `{id, name, desc, speeches, words}` |
| `kind` | part | `cover`, `title`, `copyright`; see below |
| `id` | block | `a3.b17`; see below |
| `kind` | block | one of the kinds below |
| `level` | heading | 1 is the highest; 4 in a poem is the stanza number |
| `n` | block | the number as printed: `§ 112`, `a)`, `•`; a speech's place |
| `who`, `speaker` | speech | ids from `cast`; the name, in ordinary letters |
| `pair` | block | the stanza this belongs to in a bilingual poem |
| `start` | block | the first line of a stanza, or the first block of a box |
| `box` | block | stands in a box beside the text |
| `quote` | block | indented |
| `runs` | block | `{t, dir, em, b, sc, sup, sub, href}`, or a mark: |
| `page` | run | `84`: a printed page begins here |
| `picture` | run | a small picture in the line, as in a figure |
| `note` | run | `{part, block, mark}`: a note mark, and its note |
| `rows` | table | rows of cells, `{span, down, head, runs}` |
| `picture` | figure | `{src, alt, width, height}`; may be missing |

The kinds of blocks are `heading`, `speech`, `direction`, `para`,
`verse`, `speaker`, `remark`, `table`, `figure`, `note` and `break`. The
runs of a figure are its caption. A `note` has its mark in `n`, and
stands last in the chapter, or where the book has its notes.

A part with a `kind` is a page before or after the text, which a reader
sets by itself; all other parts are without one.

- `cover`: the picture of the cover, and at most its name. Only the first
  part can be it. The picture is the first figure in the part.
- `title`: a title page. A book may have more than one, as a half title
  comes before the full one.
- `copyright`: the page with the rights and the ISBN, near the front
  or the back.

The server decides this when a book is read in, and a reader takes it as
it is. Only when no part of a book has a `kind` may a reader look for
itself, for then the book may come from an older server.

A book made from a PDF is put together again when it is read in: the foot
of each page (title, author, `Page 12`) is taken out, the sentences it cut
in two are joined, and each chapter is a part. Its parts then get other
numbers, so look a place up by its block. A line that ends or opens nearly
every part of a book (`Prepared for …`) is kept only the first time.

Text is NFC, with white space collapsed as a browser does it. `\n` in a
run is a line break. **Offsets count UTF-16 units** in the runs of a
block joined together; pages, pictures and note marks have no length.

**Block ids never change.** When a book is read in again, blocks that are
the same keep their id, so does one whose text was corrected in place,
and a number is never given twice. The part in an id is where the block
was first seen; ask the book where it is now. Parts are only numbered:
their ids may move.

### The reader's own books

The EPUBs lie in a folder. Two hand-made files beside them put right what
the books say about themselves; both stay out of git, as the books do.

    aar.txt      file name, a space, year
    books.txt    file name | title | author | year | language | collection

The file name is without its ending. An empty field leaves things as
they are, and `#` begins a comment. The language is a code; `da` is also
for Norwegian in the old Danish spelling, which is otherwise found from
the text (`af`, where later books have `av`). Where the files spell one
author in two ways, choose a spelling here; initials (`J.K.`) are spaced
alike without it. The collection is the shelf the book stands on in the
library, named as it should read; without one, the language decides. A
book's kind is its subtitle, and is otherwise left unknown. What the
reader knows about each book is kept in `catalog.json`, among the cards.
It may be thrown away; the next start makes it again.

### Headings in capitals

Titles, chapter headings and speaker names are shown in ordinary letters.
The web server does it when a book is read in; a reader does the same
with a book from an older server. Only the case changes, never the length,
so offsets hold. A text is in capitals when it has at least two capital
letters and no small ones; any other text stays as printed, and so does
the whole copyright page.

1. If the library or the contents has the same words in ordinary letters,
   they are spelled as there. The source may go on after them.
2. Else names of people and publishers, and headings in English, get a
   capital first in each word. The heading's own `lang` wins over the
   book's.
3. Else the heading is a sentence: a capital first, the rest small. A
   number in front does not use up the capital: `1. Heimkoma`.
   - A word keeps the capital the book gives it inside a sentence: right
     after another word, with only spaces or commas between. Headings,
     speaker names and text in capitals do not count. The word loses the
     capital when the rest of the book has it in small letters, anywhere
     in a sentence, at least 10 times for each such capital.
   - A new capital comes after `.`, `!` and `?`, but not after `...`, and
     after a chapter number followed by a colon, a dash or a new line. A
     month right after a number in digits stays small, with or without
     the full stop: `17. mai`, `17 maj`. It does so even when someone in
     the book is called Mai, who keeps the capital elsewhere:
     `Heim til Mai`. The months are the Norwegian, Danish and Swedish
     names. What is joined to one with a hyphen follows the ordinary
     rule: `17. mai-feiring`, but `17. mai-Guro` when the book has Guro.
     After `II.` it is a new sentence.
   - One letter with a full stop after it is an initial: `J. K.`
   - Letters right after a digit are small, in 2 as well, and they are the
     first word: `2ND` is `2nd`, `2nd edition`, in English
     `2nd Edition`. Rule 5 wins: `3D` stays when the book writes it so.
   - A word joined to a number in digits by `-` with no space follows the
     ordinary rule for a word inside the sentence, and is the first word:
     `På 1800-talet`, `80-åra og Guro`, `Dei 3-Guro`, in English
     `20-Year`. A `-` with a space on either side, and any `–`, is a dash
     after a chapter number: `Kapittel 1 - Heimkoma`, `1- Heimkoma`,
     `1–Heimkoma`.
4. Roman numerals stay in capitals: 1–99, and years of four letters or
   more, so `MIX` is a word. `I`, `VI`, `LI` and `LIV` are words too.
   They are numbers only at the end or before `.` `:` `)`, a dash or a
   new line, and then only when they stand alone or after a word like
   `kapittel`, `del`, `akt`, `chapter`. So `LIV` alone is chapter 54,
   unless 1 gives `Liv`.
   `I` and `VI` are also numbers after any word at the very end or before
   one of the marks, but not before a new line: `Haakon VI`.
   Letters right after a digit are never a Roman numeral.
5. In titles and headings, a word the book mostly writes in capitals keeps
   them: `PDF-filer`, `Hus i 3D`. This goes before 2, 3 and 4, but not
   before 1. Names of people and publishers have no such list.
   - A word here is a run of letters, marks and digits, with ſ as s and
     compared in small letters. It is in capitals when it has at least two
     characters, a capital letter and no small ones.
   - Running text is every block in the book, notes, verse and tables
     too, but not blocks of kind `heading` or `speaker`, and not a
     block that is itself in capitals. It is the same text as for names
     in 3.
   - In it, count a word, in capitals or not, only when the word before it
     in the same block has a small letter. So `NOTE:` first in a block
     does not count, nor the second of two words in capitals.
   - Of the places counted, `c` are in capitals and `n` are all. The
     word keeps its capitals when `c` ≥ 2 and 2 × `c` > `n`: 2 of 3 is
     enough, 2 of 4 and 1 of 1 are not.

`vectors/headings.json` has examples, all invented.

### Lookups

    {"dict":"ibsen", "form":"iaften", "hit":"aften",
     "entries":[{src, lemma, class, gender, senses[], origin[], lines[]}],
     "chain":[{lang, word, sense}]}
    {"dict":"ibsen", "form":"xyz", "miss":true}

`form` is the word as it stands, with ſ as s, and a capital first letter
made small when the rest is small. A word with no line has not been
looked up. `dict` is `non` for blocks in Old Norse, and the language
itself (`en`) for articles that are neither Norwegian nor Danish.

A word that has not been looked up, a reader can ask for:

    POST /api/v1/lookup  {book, lang, form}   the line, as above

`lang` is the block's, or empty. The answer is remembered, and is in the
next package. `X-Late: 1`: a dictionary did not answer in time, so ask
again another day. 502: none of them answered. The word is sent in the
body, so that it does not end up in a request log.

## The log

The log is the truth: cards, schedules, stars, streak and places are
replayed from it, and any of them can be thrown away.

    GET  /api/v1/log?have=s-1f3a:902,phone:184  {dev, events:[…]}
    POST /api/v1/log  {events:[…]}              {have, progress}

`have` is the last `seq` known from each device; what comes back is the
rest. `dev` is the server's own name, one per reader: a device that has
kept events for another `dev` belongs to another reader.

    {"dev":"phone", "seq":185, "t":"2026-12-21T08:14:03+01:00",
     "type":"answer", …}

- `(dev, seq)` names an event. Each device counts its own from 1 with no
  gaps. Events are never changed. Sending one twice does nothing.
- 409: events are missing before the ones sent; `have` tells which.
  400: an event is not valid, and nothing in the request was kept.
  Up to 1 MB a request and 16 kB an event.
- `t` has the UTC offset where the reader is.
- A `type`, or a `kind` of card, that a reader does not know is no error.
  It is stored and passed on as it came, and the card is never asked;
  answers to it count as usual, by `right` if the card has no `answer`.
- State = replay of all events, sorted by `(t, dev, seq)`.

| `type` | Fields |
|---|---|
| `card.add` | `card, kind, book, part, block, form, text, answer, n` |
| `card.remove` | `card` |
| `answer` | `card, choices[], chose, right, ms` |
| `place` | `book, part, block, frac, n` |
| `mark.set` | `mark, book, part, block, from, last, to, n, text` |
| `mark.delete` | `mark, book` |
| `note.set` | `mark, book, text` |

`place`: `block` is the first one in view, `frac` how far into the part
(0–1), `n` the number the book counts by there. The last one counts.

### Marks

`mark` is a name the device makes up, `m-` and twelve hex digits. The words
go from the offset `from` in `block` to the offset `to` in `last`; `last` is
left out when it is the same block. `text` is those words, with `\n` between
blocks, at most 3000 UTF-16 units. `n` is which of the four marks it is,
1–4. They have no names; the web draws a solid, a wavy, a dotted and a
double line. In a bilingual poem a mark is in one language, and passes over
the blocks in the other.

A second `mark.set` for the same `mark` replaces the first and keeps the
note. `mark.delete` takes the note too. A `note.set` with no `text` takes the
note away, and one for a mark that is gone does nothing. A mark without
`mark`, `book` or `block` is stored and never shown.

When a book has been corrected, the words decide: a reader compares letters
and digits only, capitals as small letters and ſ as s, and takes the place
nearest the offsets. If the block is gone, it looks through the whole book.
A mark whose words are gone is kept, and shown in the list only.

## Cards

- `word:<book>:<form>`, the form in lower case: which word is missing.
  One card per form and book; the first sentence stays.
- `line:<book>:<block>`: who says this. `answer` is the name as in `cast`.
  Older cards may have it in capitals: show it in ordinary letters, and
  send `chose` as `answer` stands.
- Three kinds for Old Norse. `kind` is the first word of the id, `form`
  is in lower case in it, and a word in `text` is in lower case too.
  - `sound:<book>:<text>:<n>`: which sound `form` has in the word `text`,
    where it begins at offset `n`. `answer` is the sound in IPA.
  - `rhyme:<book>:<block>:<form>`: which word in `text` shares the stave
    rhyme with `form`. `block` is the stanza, `answer` in lower case.
  - `aloud:<book>:<form>`: say the word, look, and judge yourself.
    `answer` is `yes`; the other choice is `no`, and `ms` is left out.
- `passage:<book>:<mark>`: the words `form` are hidden in `text`, where they
  begin at offset `n`; say them, look, and judge yourself, as with `aloud`.
  The note on `mark` is on the back. A mark on a single word makes a `word`
  card instead, with `mark` in it too.
- **Right** is `chose == answer`, white space collapsed. `right` in the
  event is only what the device showed; it is used when the card is gone.
- A second `card.add` for a card that is there does nothing.

Grade: wrong → Again; right after more than 10 s → Hard; else Good. The
clock starts when the choices are drawn. FSRS-6 with its default
weights, 90 % retention, at most 36 500 days, short-term steps on, fuzz
off, and the answer's own `t`. Next is the card that has been due
longest; ties by id. The wrong choices are three words from the same
part, at most two letters longer or shorter.

## Days

- A day is the date in `t`, by its own offset. Days never go backwards:
  an answer dated before the current day counts for the current one.
- A right answer gives one star and 10 XP, and counts towards the goal
  of 20. A new day starts at 3.
- The first right answer in a day adds a day to the streak. A missed day
  breaks it. It is repaired by 20 right answers for today and 20 for
  each day missed, on one day, when at most 3 were missed.

## Offline on the web

The web reader keeps books in the browser through addresses of its own.
They serve finished HTML and may change; another reader uses the zip and
the log instead.

    GET /offline/{id}          the pages of a book, and its rev
    GET /offline/{id}/lookups  the words looked up in it
    GET /cards/deck            the cards due within two days
    GET /marks/{id}            the marks in a book, where they are now,
                               and which of its words have cards

What is done offline goes to `POST /api/v1/log` like everything else.

## Vectors

`vectors/log.json`: logs, and the state after every event. Made by
`go test ./internal/drill -run Vectors -update`.

`vectors/headings.json`: headings and names in capitals, and how they are
spelled.
