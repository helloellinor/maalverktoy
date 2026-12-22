# Lesar-spec, v0

Two readers follow this file: tenar (Go, the web reader) and the reader
room in Svar (Kotlin, the phone). Where they disagree, this file is
right, and the one that differs is a bug. Test vectors in `spec/` are
run by both (`go test ./cmd/tenar`, Svar's `./gradlew testDebugUnitTest`).

v0 covers books, lookups and the reading place. §6–§8 are drafts for
v1 (cards, marks, sync); nothing implements them yet.

## 1. Text

- All text is NFC.
- An **offset** counts UTF-16 code units (what Kotlin and JS index by).
  Go converts.
- Text holds no soft hyphens and no layout. Display changes (ſ ↔ s,
  ligatures) are the reader's, never stored.

## 2. Book

A book is `book.json` plus one file per part. Model:
book → parts → blocks → paras → runs.

```
book.json  {id, kind, title, subtitle?, author?, year?, lang, hyph,
            source?, licence?, rev, parts:[{id,title}],
            cast?:[{id,name,desc?,speeches,words}]}
parts/<id>.json  {id, title, blocks:[block]}
block  {id, kind, level?, who?:[castId], speaker?, quote?, stanza?,
        paras?:[{verse?, dir?, runs:[{t, dir?, em?}]}]}
```

- `kind` of a book: `play`, `epub` (v1: `grammar`).
- `lang`: `da`, `nb`, `nn`. `hyph`: which hyphenation patterns to use
  (Ibsen 1879 is `da`).
- Block kinds: `heading` (level 1 or 2), `speech`, `direction`,
  `para`, `verse`, `break` (a scene break, no text).
- A `speech` has `speaker` as printed and `who`, ids into `cast`.
- A para with `dir` is a stage direction inside a speech, on its own
  line. A run with `dir` is a direction inside a line of speech.
- `em`: emphasis (italic in antiqua, letter-spaced in fraktur).
- `verse`: one para is one line, never re-broken.
- Runs are clean: no leading or trailing space in a para, single
  spaces between words.
- `rev`: first 12 hex digits of sha256 over the book as data. It
  changes when the text changes.
- Block ids are `<part>.b<n>`. **v0 limit:** they are positional, so a
  parser fix can move them. v1: heim keeps an id map across imports.

## 3. Lookup bundle

`lookup.jsonl`, one JSON object per line. Line 1 is a header:
`{book, rev, forms, spec}` (`forms`: distinct forms in the book).
Then one line per form that has been looked up:

```
{form, hit?, sources:[{src, title, entries?:[{lemma, class?,
  gender?, senses?, origin?}], lines?:[…]}], chain?:[{lang, word,
  sense?}]}
{form, miss:true}
```

- `hit`: the form that gave the answer, when it is not `form` itself
  (iaften → aften).
- A form with no line has not been looked up yet. `miss` means it was
  looked up and nothing was found.
- Sources come in the book's order (§5 of tenar's uppslag.go:
  `ibsen`: dansk, naob, ordbokapi …; `nn`: ordbokapi, ordbank, aasen …).

## 4. API (tenar)

```
GET /api/v1/library        {spec, books:[{id, kind, title, author?,
                            year?, lang, rev, forms, lookups}]}
GET /api/v1/books/{id}.zip book.json, parts/*.json, lookup.jsonl
                           ETag "<rev>.<lookups>", If-None-Match → 304
GET /api/v1/lookup?book=&form=   one lookup line (§3)
```

`lookups` grows while heim fills the bundle; a reader fetches the zip
again when `rev` or `lookups` changed.

## 5. Words

- A word is a match of `[\p{L}ſ]+(?:[-'’][\p{L}ſ]+)*` in a run's text.
- Its **form** (the lookup key): ſ → s; then if the first letter is
  upper case and the rest is all lower case, the first letter goes
  lower case (NORA stays NORA, Nora → nora).
- Vectors: `spec/ord.json`.

## 6. Reading place

`{book, block, offset}`: the first character on the screen, as a
block id and an offset into the block's text (paras joined with
`\n`). Never a page number: a new font or screen keeps the place.

## 7. Cards (draft, v1)

- Ids: `word:<book>:<form>`, `line:<book>:<block>`.
- Grade: wrong → Again; right after more than 10 s → Hard; else Good.
  The clock starts when the choices are drawn.
- FSRS-6 (go-fsrs v4.0.0), retention 0.9, max interval 36,500 days,
  short-term on, fuzz off. Kotlin ports it; `spec/fsrs.json` holds
  answer sequences and the card after each.
- Next card: the one overdue longest; ties by id.
- Open question for the user: is a word card per book or per place?

## 8. Sync log (draft, v1)

Append-only JSON lines, `{dev, seq, t, type, …}`; `(dev, seq)` is
unique; `t` carries the device's UTC offset. Types: `answer` (card,
choices, chose, right, ms), `card.add`, `card.remove`, `mark.set`,
`mark.delete`, `note.set`, `place`. State is the replay of the union,
sorted by `(t, dev, seq)`; marks and notes: last write per id wins.
Streaks and the daily goal are derived from `answer` events in the
device's own day.
