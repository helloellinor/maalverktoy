# The reader's shared format, v1

Two readers follow this: tenar (Go, web) and the one on the phone
(Kotlin). When they disagree, this file and `vectors/` decide. All JSON
is UTF-8; a field that is missing is empty, zero or false. Fields a
reader does not know are kept and passed on.

## Books

    GET /api/v1/library        [{id, kind, title, author, lang, year,
                                 rev, bytes}]
    GET /api/v1/books/{id}.zip ETag = rev
        book.json              the book, with parts:[{id, title}]
        parts/a1.json          {id, title, blocks:[…]}
        lookup.jsonl           the words looked up so far
    GET /api/v1/books/{id}/img/{src}  a picture in an article

A book is parts, a part is blocks, a block is runs. One model for plays,
the grammar, the reader's own books and saved web articles. An article
has one part; those in the archive are left out of the library.

| Field | On | Meaning |
|---|---|---|
| `kind` | book | `play`, `grammar`, `book`, `article` |
| `source` | book | where the text is from; an article's web address |
| `extent` | article | `opening`: only the start is here; `unsure`: maybe |
| `lang` | book, block | `da` `nn` `nb` `non`; on a block when it differs |
| `lang` | article | any language: `en`, `sv` |
| `hyph` | book | the hyphenation pattern: `da`, `nn`, `nb` |
| `cast` | play | `{id, name, desc, speeches, words}` |
| `id` | block | `a3.b17`; see below |
| `kind` | block | one of the kinds below |
| `level` | heading | 1 is the highest; 4 in a poem is the stanza number |
| `n` | block | the number as printed: `§ 112`, `a)`, `•`; a speech's place |
| `who`, `speaker` | speech | ids from `cast`; the name as printed |
| `pair` | block | the stanza this belongs to in a bilingual poem |
| `start` | verse | the first line of a stanza |
| `quote` | block | indented |
| `runs` | block | `{t, dir, em, b, sc, sup, sub, href}`, or `{page: 84}` |
| `rows` | table | rows of cells, `{span, runs}` |
| `picture` | figure | `{src, alt, width, height}`; may be missing |

The kinds of blocks are `heading`, `speech`, `direction`, `para`,
`verse`, `speaker`, `remark`, `table`, `figure` and `break`. The runs of
a figure are its caption. `{page: 84}` is where a printed page begins.

Text is NFC, with white space collapsed as a browser does it. `\n` in a
run is a line break. **Offsets count UTF-16 units** in the runs of a
block joined together; page marks have no length.

**Block ids never change.** When a book is read in again, blocks that are
the same keep their id, so does one whose text was corrected in place,
and a number is never given twice. The part in an id is where the block
was first seen; ask the book where it is now. Parts are only numbered:
their ids may move.

### Lookups

    {"dict":"ibsen", "form":"iaften", "hit":"aften",
     "entries":[{src, lemma, class, gender, senses[], origin[], lines[]}],
     "chain":[{lang, word, sense}]}
    {"dict":"ibsen", "form":"xyz", "miss":true}

`form` is the word as it stands, with ſ as s, and a capital first letter
made small when the rest is small. A word with no line has not been
looked up. `dict` is `non` for blocks in Old Norse, and the language
itself (`en`) for articles that are neither Norwegian nor Danish.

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
| `mark.set`, `mark.delete`, `note.set` | reserved; stored and passed on |

`place`: `block` is the first one in view, `frac` how far into the part
(0–1), `n` the number the book counts by there. The last one counts.

## Cards

- `word:<book>:<form>`, the form in lower case: which word is missing.
  One card per form and book; the first sentence stays.
- `line:<book>:<block>`: who says this. `answer` is the name as in `cast`.
- Three kinds for Old Norse. `kind` is the first word of the id, `form`
  is in lower case in it, and a word in `text` is in lower case too.
  - `sound:<book>:<text>:<n>`: which sound `form` has in the word `text`,
    where it begins at offset `n`. `answer` is the sound in IPA.
  - `rhyme:<book>:<block>:<form>`: which word in `text` shares the stave
    rhyme with `form`. `block` is the stanza, `answer` in lower case.
  - `aloud:<book>:<form>`: say the word, look, and judge yourself.
    `answer` is `yes`; the other choice is `no`, and `ms` is left out.
  A reader that cannot ask one of these keeps the card and passes it
  over.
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

What is done offline goes to `POST /api/v1/log` like everything else.

## Vectors

`vectors/log.json`: logs, and the state after every event. Made by
`go test ./internal/drill -run Vectors -update`.
