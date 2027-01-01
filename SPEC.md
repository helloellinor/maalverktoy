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
| 403 | signed in, but may not use the library | says so |
| 500, 502 | trouble in the library or Nøklar | stays in, tries later |

None of them is a reason to throw away books, or events not sent yet. After
a new sign-in, `lesar` in the log tells whether it is the same reader.

**The library's side.** It looks for the token's SHA-256 in
`access/sessions/` first, and Nøklar is not asked about one that is there. A
file that can't be read is a 500. For any other token it asks

    GET /noklar/check?service=bibliotek

on Nøklar's socket, given with `-noklar`; without that flag it is a 401.
Nøklar's 401 and 403 are passed on. Any other answer than a 200 with an
account in it, or none within 3 seconds, is a 502.

**A browser** is asked about in the same way, with Nøklar's cookie
`__Host-noklar` and no other. Signed out, a page goes to `/login`, which
sends it on to `/noklar/login?to=…` and so back to the page it wanted. A 403
and a 502 are told on a page: they never lead to the login, and sign nobody
out. `/logout` sends the browser's form on to `/noklar/logout`.

**Who is a reader.** With `-noklar`, Nøklar's owner says who may use the
library, on «Tilgang» there. The account ids are the same in both. `account`
in the answer is the file in `access/readers/`, and the cards and the log
stay in that reader's folder. If it has no file, but one of the `former` ids
has, that is the reader. With no file at all, one is made: a new reader, with
the plays and the grammar. The file says who the library's owner is; Nøklar's
`owner` does not count, and a file made this way never does. The library
can't put two readers' cards together yet, so it must not have `joins` in
Nøklar's settings.

A 200 is remembered for 10 seconds, counted from before it was asked for, and
nothing else is. So someone signed out at Nøklar, or whose access is taken
away there, is out after 10 seconds at most, also when Nøklar goes down right
after.

**An address of its own.** With `-own-address` the library is at another
host too, where Nøklar's cookie never comes. There `/login` sends the browser
to Nøklar's `authorize`, and `/login/done` trades the code it comes back with
for the account. The library then has a session of its own, for a day. A page
opened in the second half of it makes the trip again, unseen. The API is the
same at both addresses, and a phone may use either.

With `moved` in that file, a page at the old address answers 410 with a page
that sends the events the browser still holds, and then goes on to the same
place at the new one. All else there answers as before.

Without `-noklar`, `-accounts` signs browsers in with Gehør's accounts. It
goes away once Nøklar has taken over.

## Books

    GET /api/v1/library        [{id, kind, title, author, lang, year,
                                 collection, genre, work, edition,
                                 oldSpelling, shown, rev, bytes}]
    GET /api/v1/books/{id}.zip ETag = rev
        book.json              the book, with
                               parts:[{id, title, kind, section, partPage}]
        parts/a1.json          the same fields, and blocks:[…]
        lookup.jsonl           the words looked up so far
    GET /api/v1/books/{id}/img/{src}  a picture in a book or article

`collection` is the shelf the book stands on on the web, named as it should
read, and `genre` is what the book calls itself: `Roman`. The genre is often
missing, and an article has neither. The books come in the order of the
shelves, so show the collections in the order they first turn up, and don't
keep a list of them. Two editions of the same work have the same collection.

`work` is the same for every edition of a work, and is there for every book
but an article. It is only for comparing: don't read anything out of it, and
don't show it. `edition` is what to call this edition beside the others, as
the web does: `1. versjon, 1850`, or `Bokmål, 2013`. It is left out when the
work has only one edition here. The list is not in the order of the versions;
the web shows the numbered ones first, by number, and then the others, those
that name their original last. Each edition is still a book of its own, with its own `id`, place, marks and cards.
From a server that sends no `work`, every book is a work of its own.

`shown` is true on the one edition of a work that the shelf shows, with its
cover: the one the reader last chose (`edition.set`) or read in, or else the
main one. It is left out on the others, and when there is only one edition.
A list with one row for each work shows this one. Neither `shown` nor `read`
changes `rev`.

`read` is there when the reader has marked the book as read, and is the time
of the mark: `"2026-12-26T21:14:03+01:00"`. Many books were read long before
they were marked, so never show it as the day the book was read. It is not in
`book.json`. The mark is made with `read.set` in the log, and goes for one
edition; the web shows the work as read when any edition is.

`oldSpelling` is true when the text is in an older spelling than today's:
Norwegian in the old Danish spelling, Landsmål, Riksmål, and older Bokmål
and Nynorsk. It is left out otherwise, and is in `book.json` too. An old form
can be another word in today's dictionaries (`sig`, `bog`), so for such a book
ask the library first, and the dictionaries on the phone only without a
connection. It says nothing about the language: a book in today's Danish has
`lang` `da` and no `oldSpelling`, and its words are not in the Norwegian
dictionaries either. A server from before the field sends it for no book; one
that has it sends it for every play and for the grammar.

The text decides, not the year, which is often that of the work: words are
counted that today's spelling does not have (`cmd/tenar/oldspelling.go`). A
book with a few of them is taken as new, and the log says so (`spelling:`). A
line in `books.txt` goes before the count.

`bytes` is about how big the package is. The zip has no pictures.

`rev` changes whenever anything in the zip or in this list does, so a reader
fetches a book again only when its `rev` is new. Only `read` and `shown`
are left out of it. That goes for the format too: when the server starts to send a new field, as with `kind` on parts, or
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
| `hyph` | book | the hyphenation pattern: `da`, `nn`, `nb`; see Hyphenation |
| `cast` | play | `{id, name, desc, speeches, words}` |
| `kind` | part | `cover`, `title`, `copyright`; see below |
| `section` | part | the part of the book it belongs to; see below |
| `partPage` | part | true on the page of such a part itself; see below |
| `id` | block | `a3.b17`; see below |
| `kind` | block | one of the kinds below |
| `level` | heading | 1 is the highest; 4 in a poem is the stanza number |
| `label` | heading | what to show in place of the runs; see below |
| `opening` | heading | `{part, over, title}`; see below |
| `n` | block | the number as printed: `§ 112`, `a)`, `•`; a speech's place |
| `who`, `speaker` | speech | ids from `cast`; the name, in ordinary letters |
| `pair` | block | the stanza this belongs to in a bilingual poem |
| `start` | block | the first line of a stanza, of a box, of code |
| `box` | block | stands in a box beside the text |
| `quote` | block | indented |
| `runs` | block | `{t, dir, em, b, sc, sup, sub, href}`, or a mark: |
| `page` | run | `84`: a printed page begins here |
| `picture` | run | a small picture in the line, as in a figure |
| `code` | run | a word of code in the line |
| `note` | run | `{part, block, mark}`: a note mark, and its note |
| `rows` | table | rows of cells, `{span, down, head, runs}` |
| `picture` | figure | `{src, alt, width, height}`; may be missing |

The kinds of blocks are `heading`, `speech`, `direction`, `para`,
`verse`, `speaker`, `remark`, `table`, `figure`, `note`, `break` and
`code`. The runs of a figure are its caption. A `note` has its mark in
`n`, and stands last in the chapter, or where the book has its notes. In a
play the notes explain old words. They are in Bokmål (`lang`), stand last
in their act and are numbered from 1 in each. An act may have several
hundred, so show a note when its mark is pressed, never the whole list.
A play may open with a prologue in `verse` that nobody in it speaks.

A block of `code` is set in a fixed width and never justified, hyphenated
or wrapped: a long line scrolls sideways. Its spaces and `\n` stand as in
the book, and a tab is four spaces. Some books make each line its own
block; `start` is on the first of those that belong together. A run with
`code` is a word of code in the line. A reader that knows neither shows
them as text.

A part with a `kind` is a page before or after the text, which a reader
sets by itself; all other parts are without one.

- `cover`: the picture of the cover, and at most its name. Only the first
  part can be it. The picture is the first figure in the part.
- `title`: a title page. A book may have more than one, as a half title
  comes before the full one.
- `copyright`: a page with the rights, the licence, the ISBN or the
  colophon, near the front or the back. A book often has more than one.
  Its paragraphs have no first-line indent and a little space between
  them, also when the page is longer than one screen. A `heading` on it
  may be shown as one.

The server decides this when a book is read in, and a reader takes it as
it is. Only when no part of a book has a `kind` may a reader look for
itself, for then the book may come from an older server.

«Part» is two things here: a piece of the package (`a3`), and what the
printed book calls a part, «Part One», with chapters in it. `section` and
`partPage` tell which pieces make up a part of the second sort:

    {"id": "a4", "title": "I. The Barn", "section": "I. The Barn",
     "partPage": true}
    {"id": "a5", "title": "Kapittel 1", "section": "I. The Barn"}
    {"id": "a6", "title": "Kapittel 2", "section": "I. The Barn"}
    {"id": "a7", "title": "Thanks"}

- `section` (text) is the whole name of the part, number and all, ready to
  show. It is on every piece that belongs to the part, its own page too,
  and is the same text on them all.
- Without `section` a piece belongs to no part: a preface, thanks, an
  appendix, an index. It never belongs to the part before it.
- `partPage` (`true`, or left out) is the page with nothing but the name of
  the part. It always has a `section`, and comes before the chapters. In
  the contents it is the heading of the part and links to the page, and is
  not a row of its own as well.
- Many books have `section` and no `partPage`: the name then stands over
  the first chapter, on the same page. Make a heading where `section`
  is another than on the piece before.

A reader takes these as they are and does not guess from the titles or the
headings. When no piece of a book has a `section`, the book has no parts, or
comes from an older server.

A book made from a PDF is put together again when it is read in: the foot
of each page (title, author, `Page 12`) is taken out, the sentences it cut
in two are joined, and each chapter is a part. Its parts then get other
numbers, so look a place up by its block. A line that ends or opens nearly
every part of a book (`Prepared for …`) is kept only the first time.

A chapter the book only gives a number, has the title «Kapittel 4»; the
heading itself is still `4`. A heading with `level: 1` is the number or
name of a part of the book, and stood on a leaf of its own in the print.
A heading with a `label` is shown as the label, in place of its runs:
«Del 1: Siss og Unn», «Kapittel 4». Runs, levels and offsets are as in the
book. The part and its first chapter are two headings, each shown by
itself. No heading of a chapter names its part; `section` does.

A heading that opens a part or a chapter has an `opening`, the same words
in up to two lines. It goes before the `label`. All other headings are
without one.

| Field | Part | Chapter | How it is set |
|---|---|---|---|
| `part` | true | not there | which of the two sizes |
| `over` | Del 1 | Kapittel 2 | small, soft ink, a rule on each side |
| `title` | Siss og Unn | Unn | large, under it |

| Size, times the text | Part | Chapter |
|---|---|---|
| `over` | 1.35 | 1 |
| `title` | 3.6, on a narrow screen 2.4 | 1.6 |
| rules | the whole line | short |

All are centred, in the ordinary weight. A line that is not there is not
in the data. A part or chapter with only a number has it as the `title`,
with the rules beside it; so has a chapter with only a name. When the book
has «Chapter 3» and the name as two headings, the first has only `over`
and the next only `title`; they stand close, and the title has no rules.
So it is with a part on a page of its own (`partPage`) that has «VI» and the
name as two headings: both are `part`, and the name is no chapter.
A `\n` in a line is a line break. The act of a play has no heading block;
the web sets the title of the part as a `title`.

Text is NFC, with white space collapsed as a browser does it, but not in
`code`. `\n` in a
run is a line break. **Offsets count UTF-16 units** in the runs of a
block joined together; pages, pictures and note marks have no length.

The text of a `table` is its own `runs`, which are the caption, and then
the cells, row by row. These signs are in the text and count one each, but
are not in the runs:

- `\n` after the caption, when it has any text and the table has rows;
- a tab after each cell, the last in a row and an empty one too;
- `\n` after each row.

The caption «Fisk i vatnet» over the rows «Slag, Tal» and «Aure, 3» is
`Fisk i vatnet\nSlag\tTal\t\nAure\t3\t\n`, and «Slag» goes from 14 to 18.

**The `\n` after the caption came on 2026-12-27.** Before that, «Slag» went
from 13 to 17, and looking up «vatnet» gave «vatnetSlag». The files of a
book, its `rev` and its block ids are the same as before; only the counting
is new. Offsets in the log from before are one too small from the first
cell on. The log does not say which kind it has, so when a mark is placed:
if its words (letters and digits only, as under Marks) are not from `from`
to `to`, add one to `from` when it is at least the length of the caption,
and to `to` when it is more than that, each in its own block. Are the words
there, that is the place. If not, go on with the offsets as they came.

**Block ids never change.** When a book is read in again, blocks that are
the same keep their id, so does one whose text was corrected in place,
and a number is never given twice. The part in an id is where the block
was first seen; ask the book where it is now. Parts are only numbered:
their ids may move.

### Side by side

Two editions of a work in different languages can be read side by side. The
web does it: the server pairs the paragraphs (`internal/pair`), and
`cmd/tenar/statisk/saman.js` shows them. **The package does not have the
pairs yet.** This is the shape they will have when a phone wants them, as a
file of its own, so a reader that does not know it is not disturbed:

    pairs.json    {"book": "naive-super", "rev": "…",
                   "rows": [{"a": ["a4.b2"], "b": ["a5.b2"]},
                            {"a": ["a4.b3", "a4.b4"], "b": ["a5.b3"],
                             "steps": [[1, 0, 0, 41]]}, …]}

- `book` is the other edition, and `rev` the one the rows were made for.
  When the phone has another `rev` of it, the rows still hold, for block ids
  never change, but `steps` may be some letters off: leave them out.
- `rows` are in reading order. `a` is blocks in this book, `b` blocks in
  the other that say the same. One of them is left out when the other
  edition has nothing there. Neither the pages before and after the text
  (`kind` on the part), notes nor breaks are in any row.
- A row may have up to 14 blocks on one side. `steps` are the places inside
  it where both sides start on the same thing again: the block in `a` (from
  0) and the offset in its text, and the same for `b`. The start of the row
  is a step too, and is not in the list. A step holds whole blocks, or a
  piece of one block, never a piece together with another block.
- The text is not in the file. A phone needs both books to show both
  languages without a connection.
- The rows are made by machine, and about one in fifty is wrong by a
  paragraph. The next rows are right again.

A phone has no room for columns. There a word that is looked up can show its
paragraph in the other language: find the block in `a`, take the steps it is
in, and show the same steps of `b`. To turn the whole page over, open the
other book at the first block of the row the reader is in.

### The reader's own books

The EPUBs lie in a folder. Two hand-made files beside them put right what
the books say about themselves; both stay out of git, as the books do.

    aar.txt      file name, a space, year
    books.txt    file name | title | author | year | language | collection |
                 spelling

The file name is without its ending. An empty field leaves things as
they are, and `#` begins a comment. The language is a code; `da` is also
for Norwegian in the old Danish spelling, which is otherwise found from
the text (`af`, where later books have `av`). Where the files spell one
author in two ways, choose a spelling here; initials (`J.K.`) are spaced
alike without it. The collection is the shelf the book stands on in the
library, named as it should read; without one, the language decides. The
spelling is `old` or `new`, for a book where the text is judged wrongly.

**The language belongs to the edition.** Each file is one edition with a
`lang` of its own, so a work can stand on the shelf in Danish as it was
first printed and in a modern Norwegian edition beside it. Looking up a
word follows the edition it was touched in. A line in `books.txt` is for
one file, so a correction is for one edition too. The plays from DraCor
and Aasen's grammar are `da`, and have no line there. A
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
     "heads":[{class, word}],
     "entries":[{src, dictionary, lemma, class, gender, article, senses[],
                 examples[][], count, origin[], lines[]}],
     "chain":[{lang, word, sense}],
     "origins":[{class, gender, word,
                 "chain":[{lang, word, sense, time, weak}],
                 "notes":[{source, text}]}],
     "endings":[{class, gender, lang, text, forms[], alt[][],
                 tables[], chosen}],
     "late":true}
    {"dict":"ibsen", "form":"xyz", "miss":true}

`form` is the word as it stands, with ſ as s, and a capital first letter
made small when the rest is small. A word with no line has not been
looked up. An expression of several words is looked up as it stands, or
missed: never by its last word. `dict` is `non` for blocks in Old Norse, and the language
itself (`en`) for articles that are neither Norwegian nor Danish.

`article` is there for Dutch nouns only: `de`, `het` or `de/het`. Show it
before the lemma: *het* huis. Dutch entries stand in Wiktionary's order, and
one may be of a word the form belongs to: `huis` has the noun `huis` and then
the verb `huizen`. There are no `endings` for Dutch yet: the web has the
plural and the diminutive, which are not the rows a Norwegian noun has.

`entries` stand in the order to show them, the edition's own language
first. For `da` (`dict` is `ibsen`) that is the Danish dictionaries, then
the Norwegian ones as help, then the rest. There `hit` is the Danish base
word, and the Norwegian entries may have another `lemma`: `kvinde`, and
`kvinne` from NAOB. In the first of the `endings` for a class, the forms
are Danish when they are known. A Danish row whose base form is another word
than the one in `heads` is not sent: `å` is no form of `ås`. Then the first
row is Norwegian, or the class has none, and step 2 below applies.

`heads` is the word to put at the top for each word class, in the edition's
own language, as the web does. It is there for `da`, also when no Danish
dictionary has the word and every `lemma` is Norwegian: `snig`, where NAOB
has `snik`. For a class that is not in it, and when the field is missing,
use `lemma` as before. In other editions the `lemma` is already right.

Danish dictionaries call `min` and `hver` a `pronomen`, and most Norwegian
ones a `determinativ`. In a Danish edition such a word comes under
`determinativ` from all of them, so it is on one tab. `den` and `de` are both
in Danish too, and stay so.

`dictionary` is the dictionary's own name. `src` says who answered, and
`ordbokapi` answers for three: Nynorskordboka, Bokmålsordboka and Norsk
Ordbok, and `dansk` for two: Den Danske Ordbog first, and then Ordbog over
det danske Sprog (1918–56), which explains older Danish in its own spelling.
It is left out for `wiktionary` in languages other than Norwegian.

`senses` has every meaning in the entry, and `count` is how many there
are, for «NAOB · 1 av 4». `examples` shows the word in use: `examples[i]`
is a list for `senses[i]`, `[]` when that meaning has none. The field is
left out when no meaning in the entry has any. A word looked up before the
examples came has at most three `senses` and no `dictionary`. It is `late`,
so asking for it again when someone touches it brings the rest.

No meaning is ever cut. The Danish ones come from the whole article, fetched
the first time someone touches the word and kept for good. Until then the
Danish entry may have no `senses`, and the line is `late`. An article in
Ordbog over det danske Sprog can have hundreds of meanings; `senses` has at
most the 30 first, without its quotations.

When no entry from a source has `senses`, the meaning is in the `lines` of
another entry with the same `src`, if it is known: Wiktionary has the origin
in one and the meaning in the other. The meaning is the line that begins
with `1. `.

`origins` is the origin of each word class, and `endings` how it is
inflected. `class` is as in `entries`; `gender` is there when the class is
split by it, and then an entry with the same gender fits best. A chain goes
from the youngest step to the oldest, as `chain` does; `word` beside it is
the word today, `time` when the language was spoken, and `weak` a step that
only Wiktionary has. `text` is the short way dictionaries write it, `-en,
-ar, -ane`, and `forms` the whole words, the base form first, in the
language `lang`. A final `-e` gives way to the ending: `kvinne` has `-a, -er,
-ene`. A form is whole in `text` only when the stem changes, as in `-a,
bøker, bøkene`, and `–` is a form like the base. Pronouns and
determiners are always whole: `min` has `mi, mitt, mine`.

`notes` is what the dictionaries say about that origin beside the chain, as
the web shows it under the steps: `source` is the dictionary's name, ready to
show, and `text` its line, whole and unchanged. Show them in the order they
come, and only those of the origin you show. A line that begins with the
first step of the chain (`norrønt heimr`) is not sent, and `notes` is left out
when there are none. `heim` in Nynorsk, the masculine noun:

    {"class":"namnord", "gender":"hankjøn", "word":"heim",
     "chain":[{"lang":"norrønt", "word":"heimr", "time":"800–1350"},
              {"lang":"urgermansk", "word":"*haimaz",
               "time":"ca. 500 f.Kr.–200", "weak":true},
              {"lang":"urindoeuropeisk", "word":"*ḱóymos",
               "time":"ca. 4500–2500 f.Kr.", "weak":true}],
     "notes":[{"source":"NAOB", "text":"av norrønt heimr"}]}

`entries[].origin` is something else: what one entry says, in its own words.
An answer with an origin from before `notes` came is `late`, so asking again
when someone touches the word brings them.

`alt` has the other ways to write each form: `alt[i]` is a list for
`forms[i]`, `[]` when there are none. It is as long as `forms`, and left out
when no form has any. `jente` in Bokmål:

    "text":"-en/-a, -er, -ene",
    "forms":["jente", "jenten", "jenter", "jentene"],
    "alt":[[], ["jenta"], [], []]

`forms` is as it was before `alt` came. `alt` has all that the web's table
shows after «òg», and that is more than other spellings: the first row of an
adjective has its gender and plural (`fint`, `fine`), the superlative its
definite form (`finaste`), and a word that is written the same may be mixed
in (`boker`, of another `bok`). So don't make the line beside the word from
it: `text` has only the word's own, after a slash. With more than two ways in
one place, or more than 40 characters in all, `text` has only `forms`. An
answer from before `alt` is `late`, so asking again when someone touches the
word brings it.

`tables` and `chosen` are the ways to inflect the word one by one, and the
one this reader wants to see (Inflection, below).

`text` only makes sense beside its own `forms[0]`: `-en` of `snik` is wrong
beside `snig`, and a Danish book may have `snig` on the card and only the
Norwegian row. So, for the class on the card:

1. Take the row whose `forms[0]` is the word on the card, and show its
   `text`. Capital and small letters are the same, and a leading `å`, `at` or
   `att` in `forms[0]` doesn't count.
2. If no row has it, take the row that fits the class and gender best, and
   show its `forms[0]` before its `text`: `snik -en, -er, -ene` beside
   `snig`. A row with only one form is left out.

The card then has the base word and the endings after the stem, with whole
forms only where the stem changes: `bok -a, bøker, bøkene`. The button
«Bøyingstabell» beside the word opens the whole table under it, and closes it
again. There every form is whole and has its name: *eintal*, *bunde*,
*fleirtal*. In the dictionary files (below) UiB's tags say what each form is.
In a line from here it goes by the class and the order of `forms`. When that
doesn't settle it, there is no button.

`late` is there when a dictionary did not answer, or was not asked. What the
line says is good, but there may be more: ask for the word again when
someone touches it. A `miss` that is `late` is not certain. It means the
same as `X-Late`, except when only the origin is on its way.

An origin without a `class` is for the word whatever its class. Otherwise a
class that has entries and no origin has an unknown one: show none, and
never that of another class. `endings` work the same way.

`origins` and `endings` are left out when they are not known: for a word
looked up before they were kept, or taken along but never touched. Asking
for the word fills them in. Show `chain` when there are no `origins`.

A word that has not been looked up, a reader can ask for:

    POST /api/v1/lookup  {book, lang, form}   the line, as above

`lang` is the block's, or empty. For a word that is in no book, `book` is
empty and `lang` says it all: `nn`, `nb`, `da`, `sv`, `en`, `de`, `fr`
or `nl`, without a region. The `dict` in the answer is the same, but
`ibsen` for `da`. Any other language without a book is a 400, and nothing is
looked up or kept. With neither a book nor a language the word is read as
Danish, as before; don't send that. The answer is remembered, and is in the
next package. 502: none of the dictionaries answered. The word is sent in
the body, so that it does not end up in a request log.

The answer comes as soon as one dictionary has a meaning, and the rest is
fetched meanwhile. `X-Late: 1` says that something is still missing: the
origin, or a slower dictionary. Show the line, and ask again after a second
or two, then a few times more with longer pauses. The next line takes the
place of the first: `hit` and the order of `entries` may have changed, since
a better dictionary may give another base form. A word can stay late for
minutes, or longer when a dictionary is down. If so, ask again when someone
touches it.

Each 200 has an `ETag` made from that one answer. Send it back as
`If-None-Match` with the same body, and an unchanged answer is a 304 with
nothing in it. A 304 carries `X-Late` too. JSON answers of 1 kB or more under
`/api/v1/` are sent with gzip to those who accept it.

`X-Prefetch: 1` on the request says that nobody has touched the word yet:
the reader is only fetching it in case. Wiktionary answers about ten
questions a minute, so it is asked about touched words only, and so are the
Danish articles, the origin and the endings. A prefetched answer has the
meanings from the other dictionaries. It is `late` until someone touches the
word, unless the server had the whole answer already. A word only Wiktionary
knows is a `miss` that is `late`. A request without the header is a touch, so
ask again without it when someone touches a word that is `late`. Words
Wiktionary refused wait in a queue, two or three a minute.

**The card as HTML.** One who would rather show the web's own card than draw
one, as the extension in Safari does (`safari/rift`), asks for it in two
pieces, with the same token and the word in the body:

    POST /api/v1/ord   {book, lang, form, shown}    the word and its meaning
    POST /api/v1/soga  {book, lang, form, quotes}   origin, forms, quotes

They answer with the HTML of `/ord` and `/soga`, with the forms this reader
has chosen, and with 400 as above. `card.js` puts the pieces together, dressed
by `stil.css` and `bibliotek.css`; the HTML changes with them, and is not a
format to read data from. When the first piece has `data-shown="1"`, more is
on its way: ask again with that number as `shown`, and the answer waits for
the next round. `data-pending="quotes"` in the second piece says that
`"quotes": true` will give more. `X-Late` is as above.

### Inflection

The dictionaries allow several forms of many words. A reader sees one of
them, the one they have chosen under «Referansebøying», or ours. Looking up
goes by every form that is allowed, whatever the reader has chosen:
`gjestane` finds `gjest` also for one who sees `gjestene`.

The choice is always among whole tables. `blokk` is `-a, -er, -ene` or
`-en, -ar, -ane`, and never a mix. Each table has marks for what sets it
apart from the others of the same word:

    "endings":[{"class":"namnord", "lang":"nynorsk",
      "text":"-en, -ar/-er, -ane/-ene", "forms":[…], "alt":[…],
      "tables":[
        {"marks":["ar"], "text":"-en, -ar, -ane", "forms":[…]},
        {"marks":["er","norse"], "default":true, "text":"-en, -er, -ene",
         "forms":[…]}],
      "chosen":{"text":"-en, -er, -ene", "forms":[…]}}]

`tables` is there when the word has more than one; `marks` may be `[]`.
`chosen` is in the answers to `POST /api/v1/lookup` for rows in `nynorsk`
and `bokmål`. The lines in `lookup.jsonl` don't have it, since all readers
share them. Beside the word and in its table, show:

1. with `tables`: the one the reader's marks give, as below. A change of
   mind then shows at once, with a network and without.
2. otherwise `chosen`,
3. otherwise `forms`, and of `text` only what is before each slash.

A card shows only the chosen forms: beside the word, and in the table under
«Bøyingstabell» or Bøygning too. No «òg», no slash, and nothing that says
there are others. In languages without a choice, show the first form in each
place. `text`, `forms` and `alt` are as before, and are there for looking
up and for older phones.

A reader's choice is a list of marks for each language, one for each row:

    GET /api/v1/inflection
    {"chosen":{"nn":["f","umlaut","norse",…], "nb":[…]},
     "t":{"nn":"2026-12-27T14:02:11.480+01:00"},
     "default":{"nn":[…], "nb":[…]},
     "rows":{"nn":[{"name":"fleirtal", "ways":[
       {"mark":"norse","words":"gjester, reimar"}, …]}, …], "nb":[…]}}

    PUT /api/v1/inflection  {"nn":[marks], "nb":[marks], "t":{"nn":…}}

`rows` is what to show in the settings, in that order; `words` are the
buttons. The PUT answers like the GET. A language that is left out stays as
it was, a row without a mark is ours, and marks we don't know are passed
over. 400: not JSON of this kind. The choice belongs to the reader, and is
the same on the web and the phone.

`t` is when the reader chose, for each language, and the newest choice
stands. A language nobody has chosen for has no `t` in the answer. In a PUT
it is the time of the choice, and not of the sending: a choice older than the
one the library has is passed over, and the answer has the one that stands.
Without a `t` it is from now, and so is one from a clock that is ahead. Send
only the language that was changed.

Offline or signed out, the phone uses its own choice, or the defaults:

    nn  f, umlaut, norse, strong, norse-past, short-neuter, inf-a
    nb  usual-f, et, usual-def

They are in `meta.inflection` in the dictionary files too, and those go
before the ones here. The phone keeps its choice with its `t`. With a network
again it sends what it has not sent, and then keeps what the answer says.

**To choose a table:**

1. Begin with the tables whose `lemma` is the word on the card. Other ways
   to write it (`møkkgreip` beside `møkgreip`) have tables of their own, and
   are left out. If none has it, take the article's first `lemma`. In a line
   from the library they are left out already.
2. Take the marks in `chosen` in the order they stand, which is not that of
   `rows`. For each, keep the tables that have it, if any do.
3. Is there more than one left, take the one with `"default":true`, and if
   none of them has it, the first in the order of the file or the line.

`default` is our own table, worked out where the marks are. For a reader who
has not chosen, take that one straight away. It is there when the word has
more than one table, on exactly one for each `lemma`. In files and answers
from before it, use the marks in the defaults instead.

**To choose a form** where one table has several in the same place, take the
first whose `mark` is among the reader's. If the first of them has no
`mark`, or none fits, take the first. `default` is on the one for who has
not chosen. This is for Nynorsk infinitives and
imperatives in the dictionary files, which often have only one table:

    {"form":"kaste", "tags":"Inf", "mark":"inf-e"},
    {"form":"kasta", "tags":"Inf", "mark":"inf-a", "default":true}
    {"form":"adl", "tags":"Imp", "default":true}, {"form":"adle", …, "mark":"inf-e"}, …

A line from the library has no marks on its forms. There, for a `nynorsk`
`gjerningord` and a reader with `inf-a`, a `forms[0]` in `-e` gives way to
the same word in `-a` if `alt[0]` has it: `å kaste`, `å kasta`. That is for
the table. The word on the card stays `kaste`, and the endings are counted
from it.

`vectors/inflection.json` has both rules and the defaults.

| `nn` | |
|---|---|
| `f`, `m` | blokka, blokken: only for words that may be both |
| `umlaut`, `no-umlaut` | born, barn |
| `norse` | the plural the word had in Old Norse: gjester, reimar |
| `ar`, `er` | the same ending in every word that may have it |
| `strong`, `weak` | teke, tatt |
| `norse-past`, `e-past` | the past as in Old Norse (bruka, flytte); always brukte |
| `short-neuter`, `t-neuter` | ope, opent |
| `inf-a`, `inf-e` | å kasta, å kaste |

| `nb` | |
|---|---|
| `usual-f` | -a for the words that are only feminine in Nynorsk: jenta, klassen |
| `f`, `m` | always jenta, klassa; always jenten, klassen |
| `et`, `a` | kastet, kasta |
| `usual-def` | husene, but barna |
| `def-a`, `def-ene` | husa, barna; husene, barnene |

The marks and the default are worked out when the files and the lines are
made, by the same code from the same facts, so the phone needs no list of
which words are `norse` or `usual-f`, and never has to look in the Nynorsk
file for a Bokmål word.

`short` in the files stays as it is: on the article it has the alternatives
after a slash, for phones from before the choice, and on a table that table's
own line. A phone may use the table's `short`, or work it out from the forms
by the rules above under Lookups. Never show the article's when it has a
slash.

### The dictionaries whole

    GET /api/v1/dictionaries/{lang}   ETag = SHA-256 of the file, in hex

`nn` and `nb`: a file with every article, to look up in without a network.
`cmd/tolkuib/README.md` says what is in it. 404 when the server has none.
Each table in it has `marks`, so the choice works without a network too.
The phone checks the sum before it puts a new file in the place of the old
one. An answer from a file is never kept as a lookup: the library may have
a better one.

### Taking a book along

A reader can have the rest of a book's words looked up while the phone is
put away. It is slow on purpose, a word or two a second at most, and a long
book takes many hours.

    POST   /api/v1/books/{id}/lookups   look them up
    DELETE /api/v1/books/{id}/lookups   stop
                            both answer {left, ready, waiting}
    GET    /api/v1/books/{id}/lookups   what has come so far
    GET    …/lookups?since={cursor}     only what is new since then

`left` is how many words have not been asked about, and `ready` how many
answers are waiting to be fetched or have been. `waiting` is how many of
the asked words in a Danish book still lack a Danish article (below). It is 0
for other books, and an older server leaves it out. 404: the reader does not
have the book.

**The queue is in memory only.** When the server is started again it is
gone until the next `POST`, so send one each time the book is opened and
now and then while it is wanted. A `POST` for a book that is in the queue
changes nothing, and the answers that have come are kept. The queue is the
reader's: a `DELETE` stops the same book on the web too.

`GET` gives lines as in `lookup.jsonl`, with only the answers that are not
in the package. They are kept out of it so that the book does not get a new
`rev` every night. It has an `ETag`; send it back as `If-None-Match`, and
304 means nothing new has come. It is sent with gzip to those who accept
it. When someone touches one of the words, its line moves to the package,
so keep the lines from both, and let the package win.

**Only the new lines.** Every `GET`, a 304 too, has a cursor in the header
`X-Since`. Keep it with the lines, and send it as it is in `since` the next
time: the answer is then only the lines that are new or changed, and a new
cursor. Put each line in place of the one with the same `dict` and `form`,
and store the cursor once the lines are stored. Nothing new is a 200 with an
empty body. The server may send the whole list anyway, when it doesn't know
the cursor or the book has changed; it is read in the same way. There is no
`ETag` with `since`. A cursor is for one book, and holds when the server is
started again. A server that sends no `X-Since` only has the whole list.

The lines have no origin, and Wiktionary has not been asked, so they are
all `late`. A word that no dictionary knew has no line here, and can still
be asked for with `POST /api/v1/lookup`.

**Danish articles need a touch, and the internet.** Den Danske Ordbog and
Ordbog over det danske Sprog are not asked ahead for a whole book. An article
is fetched the first time someone looks the word up, and the server keeps it
for good. Articles it already has are used here. So a word in a Danish edition
(`da`) may have only Norwegian meanings in these lines, or no line at all.

`waiting` is 0 for now. It counts words whose article is on its way, for a
server that fetches them ahead. Then `left` can be 0 while `waiting` is not:
fetch with `since` now and then, and send the `POST`, until both are 0.

## The log

The log is the truth: cards, schedules, stars, streak and places are
replayed from it, and any of them can be thrown away.

    GET  /api/v1/log?have=s-1f3a:902,phone:184  {dev, lesar, events:[…]}
    POST /api/v1/log  {events:[…]}              {have, progress}

`have` is the last `seq` known from each device; what comes back is the
rest. `lesar` is the reader, the same id as in `/cards/deck`. A device that
has kept events for another `lesar` belongs to another reader. `dev` only
names the server. It may change, as when the machine gets a new hostname, and
the reader is still the same: the device keeps its log and sends what it has
not sent yet.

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
| `mark.set` | `mark, book, part, block, from, last, to, n, text, kind, done` |
| `mark.delete` | `mark, book` |
| `note.set` | `mark, book, text` |
| `bookmark.set` | `book, part, block, from, text` |
| `bookmark.delete` | `book, part, block, from` |
| `edition.set` | `book` |
| `read.set` | `book` |
| `read.clear` | `book` |

`place`: `block` is the first one in view, `frac` how far into the part
(0–1), `n` the number the book counts by there. The last one counts.

`edition.set`: the reader chose `book` among the editions of its work. The
newest of these and the places in the editions decides which is `shown`.

`read.set` marks a book as read and `read.clear` takes the mark away. The
last one counts. Reading on in a marked book does not change the mark.

### Marks

`mark` is a name the device makes up, `m-` and twelve hex digits. The words
go from the offset `from` in `block` to the offset `to` in `last`; `last` is
left out when it is the same block. `text` is those words, with `\n` between
blocks, at most 3000 UTF-16 units. `n` is which of the four marks it is,
1–4: a solid, a wavy, a dotted and a double line. In a bilingual poem a mark is in one language, and passes over
the blocks in the other.

A mark was made at the `t` of its first `mark.set`, also when it has been
changed since, or deleted and set again. A second `mark.set` for the same `mark` replaces the first and keeps the
note. `mark.delete` takes the note too. A `note.set` with no `text` takes the
note away, and one for a mark that is gone does nothing. A mark without
`mark`, `book` or `block` is stored and never shown.

`kind` is what the reader says the words are. The log has these values
only; the names shown are in `cmd/tenar/markkinds.go`.

| `kind` | Line `n` | Shown as |
|---|---|---|
| `quote` | 1, solid yellow | Sitat |
| `typo` | 2, wavy red | Stavefeil; the note is the right spelling |
| `vocabulary` | 3, dotted green | Ordskatt |
| `unclear` | 4, double blue | Uklårt; drawing it looks the words up |
| `none` | any | Frå før: not sorted, as when the field was never there |

`done` is true when the reader has taken the mark off the list of its kind
(«Retta», «Skjønar»), and false when it is put back. The mark itself stays.

- A `mark.set` without `kind`, or without `done`, and with the `n` the mark
  had, changes neither: the mark keeps the last ones, also when it was
  deleted in between. A device that does not know the fields loses nothing.
- When `kind` is missing and `n` is another of the four lines, a mark with
  one of the four kinds gets the kind of the new line. It is then on the
  list again (`done` false), unless the event has `done`.
- A mark that was never given a `kind`, or has `none`, is from before there
  were kinds. It keeps its note and its yellow slip, and stays unsorted
  whatever its line is. Only the reader sorts it.
- A device that knows the fields writes the `kind` of the line when the
  reader draws or changes one, and `"done":false` if the mark was done.
  Undoing the first `kind` of an old mark writes `none`.
- A value that is not in the table is shown as `none` and passed on.

When a book has been corrected, the words decide: a reader compares letters
and digits only, capitals as small letters and ſ as s, and takes the place
nearest the offsets. If the block is gone, it looks through the whole book.
A mark whose words are gone is kept, and shown in the list only.

A letter in the words themselves may be what was corrected. Let `n` be how
many letters the mark has, `some` = 1 + n/10 rounded down, and `near` =
`some` + the smaller of n and 20. If the block is there, but the exact words
are not within `near` letters of the old place:

- The mark goes on the words there most like them, where at most `some`
  letters are changed, missing or added. Of equals, whole words come first,
  then the nearest. The mark always covers whole words then.
- When one letter is more than a third of the mark, it must begin exactly
  where it did.
- If the exact words are farther off in the part, the likeness must begin
  within `some` letters of the old place. Otherwise the mark goes to them.

Signs at the ends of `text`, such as a comma or a quotation mark, are in the
mark if the book has them there too. The log is never changed.

### Bookmarks

    {"type":"bookmark.set", "book":"…", "part":"a4", "block":"a4.b17",
     "from":212, "text":"Ho rekna bylgjene til ho kom til hundre."}

A bookmark stands at a line in the text; the reader calls it «Bokmerke».
There may be many in a book, and they have nothing to do with `place`.

- `from` is the offset in `block` of the first word that begins on the
  line, counted as for marks, and may be left out when it is 0. Lines are not
  the same on two screens: a reader shows the bookmark at the line where that
  word is now.
- `text` is the words from there on, from the same block: at most 80 UTF-16
  units, ending with a whole word and before any `\n`. Beside a picture it is
  empty or left out, and `from` is 0.
- `part` is where the block was when the bookmark was set.
- **It has no name of its own.** `book`, `block` and `from` together name
  it. A second `bookmark.set` with the same three replaces the first, and
  `bookmark.delete` takes away the one with the same three. They must be as in
  the `bookmark.set`, also when a corrected book has moved the words.
- When a book has been corrected, `text` finds the place by the rules for
  marks above. One whose words are gone is kept, and shown in the list only.
  With no `text` the block alone decides.
- One without `book` or `block` is stored and never shown. A bookmark is not
  a mark: it has no note or card, and is not sent as an excerpt.

On the web a tap in the margin beside a line sets one, and a tap on a line
that has one takes it away, with every other that stands at the same line
there. The list has marks and bookmarks together, in the order of the book.

## Excerpts

An excerpt is the words of a mark, sent to someone. The reader sees it as
«Sitat», the page with all the marks as «Merke», and sending as «Del».

### As text

    «Havet lyer lenge før det svarar.»
    Ingvild Straumnes, Fyrvaktaren si dotter, s. 9

- Line 1 is `text` of the mark in « », with ſ as s. Words that already are
  one whole quotation, from « to », keep their own marks and get no more. A
  `\n` between blocks stays.
- Line 2 is author, title and place with `, ` between; what is missing is
  left out. The place is the number the book counts by: `s. 9`, `§ 112`,
  `strofe 7`. If all three are missing there is no line 2.
- An article has its web address on a line of its own after that.
- The reader's note only when the reader chose it for this sending, never
  by itself: a line of its own after those, `Merknad: ` and the note.
- Several excerpts have one empty line between them, in the order they
  stand in the list.
- When a page has been made for just these excerpts (below), its address is
  last: on the next line after one excerpt, after an empty line when there
  are several.

A link must open for the one who gets it. So there is never an address into
the library itself: either such a page, or an article's own address, or none.

It is plain text, without markup. The words of the marks sent at once are at
most 3000 UTF-16 units, and the whole text into Svar at most 4000. A longer
one is refused with a word about why; it is never cut.

### Into a chat in Svar

The reader picks the chat in Svar, and the text goes into the field where one
writes. It is not sent until they press send. Any web page can open Svar this
way, so Svar never sends by itself.

- **On the phone**: `ACTION_SEND`, `text/plain`, with the text in
  `EXTRA_TEXT` and no subject. The phone's reader does it, and so does the
  browser, through `navigator.share({text})`.
- **On the Mac**: `eg.svar:/share?text=…&url=…`, in UTF-8 and
  percent-encoded: a space is `%20`, a new line `%0A`, a plus `%2B`; `+` is
  only a plus. `url` is `http` or `https`, and is left out when there is no
  link, or more than one. The link stands in `text` too, so Svar must not add
  it again. Parameters it does not know are ignored.

A browser does not say whether anything opened, so «Kopier» stands beside it.

### As a page

A page with the chosen words, author, title and place, and the notes if they
were chosen, for anyone with the address. It says nothing about which book in
the library it is, and has no way into it.

    POST   /api/v1/excerpts        {marks:["m-…"], notes:false}
                                   201 {id, path, made, first}
    GET    /api/v1/excerpts        [{id, made, first, by}], the newest first
    DELETE /api/v1/excerpts/{id}   204: taken back, gone at once
    GET    /excerpt/{token}        the page; no sign-in

`path` is `/excerpt/` and a token, to be put after the library's address. It
is told only once: the server keeps the token's SHA-256, which is the `id`.
`first` is how the first excerpt begins, to know the page by.

A friend gets and can delete only their own pages. The owner gets every
page, and can delete any: a page stays open when its maker is removed as a
reader. `by` is the name of the friend who made it, as it was then, and is
left out of one's own.

The server takes the words from the reader's own log, so send the events
first. 404: a mark it does not have. 413: more than 3000 units of words. The
page is a copy: it stays as it was when the mark is changed or deleted, and
until it is taken back. `error` and `message` are as for the articles.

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
    POST                       the book is taken along: look up the rest
                               of its words, slowly; {left, ready,
                               waiting}
    DELETE                     it is put back: stop
    GET /cards/deck            the cards due within two days, and whose
                               they are: `lesar` stays the same when
                               the server's `dev` changes
    GET /marks/{id}            the marks in a book, where they are now,
                               and which of its words have cards

What is done offline goes to `POST /api/v1/log` like everything else.

## Vectors

`vectors/log.json`: logs, and the state after every event. Made by
`go test ./internal/drill -run Vectors -update`.

Replay each log and compare after every event. `stability` and
`difficulty` may differ by one part in 10⁹ (`|a − b| ≤ 1e-9 · |a|`),
because processors round the last decimals differently. All the rest must
be equal, `due` to the second. Count in 64-bit floats; 32 bits are not
enough. Never round `stability` or `difficulty` between events.

`vectors/headings.json`: headings and names in capitals, and how they are
spelled.

`vectors/hyphenation.json`: where Nynorsk words can be split, with
examples. A new word goes in `words`; `go test ./internal/hyphen` reads
the file.

`vectors/inflection.json`: which table and which form a reader gets, and
our defaults. `go test ./internal/inflection` reads the file.

## Hyphenation

`vectors/hyphenation.json` is the rules for `nn`. The patterns are TeX's
for Norwegian; keep `notice` with them. Only `para` and `note` blocks in
the language of the book are split. The runs of a block are read as one
text, so a word can go on from one run to the next, and a break is a place
in that text. It is never written into the text.

A word is letters only. Leave it whole if

- it has fewer than `shortest` letters, a letter that is not in
  `letters`, or a capital after the first letter;
- the character beside it is a digit, a combining mark, a soft hyphen or
  one of `/ \ @ _`;
- the character beside it is `.` or `:` with a letter or a digit behind.

The parts of `Nord-Noreg` are two words. Then, in lower case:

1. A word in `exceptions` is split at its hyphens and nowhere else.
2. Any other word is split by `patterns`: put `.` at both ends, lay every
   pattern that fits over it, and keep the highest digit in each place.
   An odd digit is a break.
3. Drop the breaks on both sides of a piece with one letter, or with none
   of `vowels`.
4. Find the longest entry in `words` that the word starts with. Add its
   hyphens, and drop the breaks from step 3 that are one letter away.
5. Keep a break with at least `before` letters ahead of it and `after`
   letters behind it. In the last word of a block, `last` letters.

In `examples`, `|` is a break.
