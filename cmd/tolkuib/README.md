# tolkuib

Makes the dictionary files the phone reads, from Nynorskordboka and
Bokmålsordboka as the [University of Bergen](https://ord.uib.no/) publishes
them.

```sh
go run ./cmd/tolkuib
```

It downloads `article.json.gz` and `concepts.json` for each language, 38 MB
in all, and only when the server has newer ones; the articles are made anew
each night. Then it takes a minute or so on heim to write:

| File | Articles | Size |
|---|---|---|
| `ordbok-nn.db` | 100,685 | 26 MB |
| `ordbok-nb.db` | 94,101 | 27 MB |

They go to `bøker/nedlasta/uib/`, which is kept out of git, or to `-mappa`.
`-maal nn` makes one of them, and `-utan-nett` uses the downloads that are
there. With fewer than 60,000 articles nothing is written, and the old file
stays. The same articles give the same bytes.

## The file

SQLite, written by `internal/ordstore`, which other languages can use too.

| Table | |
|---|---|
| `article (id, lemma, data)` | `data` is JSON (`uib.Article`), as zlib with a preset dictionary |
| `form (key, kind, id)` | every form of every word, and the articles it finds |
| `meta (name, value)` | `format`, `dictionary` (for zlib), `lang`, `source`, `date`, `inflection` |

`kind` is 0 for a headword, 1 for an inflected form and 2 for a fixed phrase
inside an article. A form finds **all** the articles that have it: in Bokmål
*meg* is a pronoun and a verb, and the reader is the one to choose.

`key` is the form in lower case, NFC, and nothing else. Accents count, so
*òg* does not find *og*. Old and foreign spellings are not in the file:
`slaaupp` knows those, and is asked when a word has no exact hit.

## What is kept

- `lemmas`, every way to write the word, in UiB's order. The first is the
  one on the card, and all of them find the article.
- Meanings with examples, fixed phrases, origin, pronunciation, and every
  inflected form with UiB's tags.
- `short`, the endings beside the word: *-a, -er, -ene*. The rules are the
  library's own (`internal/endings`). Other ways to inflect it come after a
  slash, *gjest -en, -er/-ar, -ene/-ane*, when there are at most two in each
  place and 40 characters in all. Otherwise only the first table is there.
- `tables[].marks`: what sets a table apart from the others of the same
  `lemma`, such as `["er","norse"]`. SPEC.md, Inflection, says how to choose
  one. A table without the field has nothing that sets it apart.
- `default`, on a table and on a form: the one for a reader who has not
  chosen. It is there where there are several to choose among. Which Bokmål
  words have `-a` comes from Nynorskordboka: when the downloads are new,
  `go run ./internal/inflection/make` makes that list again. The library has
  the same list, so build and swap both from one commit.
- `tables[].short`: the endings of that table alone, when the article has
  more than one table. Otherwise `short` of the article is the one.
- `tables[].forms[].mark`: `inf-a` or `inf-e`, where a Nynorsk table has
  several forms with the tags `Inf` or `Imp`. SPEC.md says which one to
  show.
- `inflection` in `meta` is `{"default":[marks],"rows":[…]}`, as in the
  library's `GET /api/v1/inflection`, for a phone that has never asked it.
- Abbreviations are spelled out: *t.d.* is *til dømes*.
- Forms that are no longer allowed find the article, and are not in its tables.
- Classes and genders have slaaupp's names. A word that is masculine or
  feminine is *samkjøn*, as there.
- Lists of compounds are left out.
- About 800 articles in each say nothing but how the word is inflected; that
  is all UiB has.
