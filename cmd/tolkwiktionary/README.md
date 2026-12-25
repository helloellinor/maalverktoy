# tolkwiktionary

Makes the files `slaaupp` reads Old Norse and Nynorsk from the English
Wiktionary in.

```sh
go run ./cmd/tolkwiktionary
```

The first run downloads two extracts from
[kaikki.org](https://kaikki.org/dictionary/) (39 MB Old Norse, 67 MB
Nynorsk). Delete `non.jsonl` and `nn.jsonl` to fetch newer ones. Then it
takes a few seconds to write 11,403 Old Norse and 63,406 Nynorsk articles
to `bøker/nedlasta/wiktionary/`: `wiktionary-tolka.ndjson` (19 MB) and
its index, `.idx` (1.5 MB). `slaaupp` needs both, and finds them by
walking up from where it is, or from
`SLAAUPP_WIKTIONARY=…/wiktionary-tolka.ndjson`. They are read from disk for
each lookup, so they take no memory. The folder is kept out of git.

## What asks the website, and what does not

| Lookup | With the files |
|---|---|
| The Old Norse root: gloss, gender, case table, its own origin | disk |
| The Old Norse column | disk; the website only for a word the files lack |
| `-utan-nett` | disk, Old Norse and Nynorsk |
| Wiktionary refuses or is slow | disk, marked as late |
| An ordinary lookup | disk first for the two languages; the website for Danish, Swedish and Icelandic, and for words the files lack |
| `/kjede?ord=…&maal=nynorsk,norrønt` | disk, when the first language with an origin is one of the two; otherwise the website, and the disk marked `late` if that refuses |
| `/kjede` without `maal`, and `/wiktionary` | the website |

## What differs from the website

- The words an etymology only mentions (`{{m|…}}`) are not in the extract.
- Case tables are better: singular and plural of pronouns and adjectives
  stand in a column each.
