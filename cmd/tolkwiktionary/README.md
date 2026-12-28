# tolkwiktionary

Makes the files `slaaupp` reads Old Norse, Nynorsk, Danish, Swedish,
Icelandic and Dutch from the English Wiktionary in.

```sh
go run ./cmd/tolkwiktionary
go run ./cmd/tolkwiktionary -berre nl       # Dutch only; or norden
```

The first run downloads five extracts from
[kaikki.org](https://kaikki.org/dictionary/), 638 MB: `sv.jsonl` (360 MB),
`da.jsonl` (99), `is.jsonl` (72), `nn.jsonl` (67) and `non.jsonl` (39).
Then it takes about ten seconds to write 472,721 articles to
`bøker/nedlasta/wiktionary/`: `wiktionary-tolka.ndjson` (106 MB) and its
index, `.idx` (11 MB). Delete the `.jsonl` files afterwards: `slaaupp`
does not read them, and the next run fetches them again.

Dutch is a file of its own beside it: `nl.jsonl` (257 MB) gives 146,790
articles in `wiktionary-nl.ndjson` (58 MB) and its index (3 MB). It holds
what the others don't: every gender of a noun, which decides between «de»
and «het», and its plural and diminutive. `slaaupp` finds it in the same
folder as `wiktionary-tolka.ndjson`, and asks the website without it.

`slaaupp` needs both files, and finds them by walking up from where it is,
or from `SLAAUPP_WIKTIONARY=…/wiktionary-tolka.ndjson`. They are read from
disk for each lookup, so they take no memory. The folder is kept out of git.
A file from before, with Old Norse and Nynorsk only, works as it did.

## What asks the website, and what does not

| Lookup | With the files |
|---|---|
| A word the files have in any of the five Nordic languages | disk; that it is Dutch too does not count |
| A word they lack | the website |
| The Old Norse root and column | disk; the website for the column when the files lack the word |
| `-utan-nett` | disk |
| `/kjede?ord=…&maal=dansk,bokmål,…` | disk, when the first origin is there; otherwise the website, once per word, and the disk marked `late` if that refuses |
| The same with `X-Prefetch: 1` | as above, but a word the files have without that origin waits, marked `late`, until someone touches it |
| `/kjede` without `maal` | the website |
| `/wiktionary?word=…&lang=sv` | disk, when it has the word in that language |
| The same with `lang=nl` | disk, with `article`, `gender`, `key` and `table` (the inflection) and `chain` |
| `/kjede` with `maal=nederlandsk` | disk, also when it only has the parts of the word |
| `/wiktionary` without `lang`, or for English, German, French … | the website |

A page saved from the website before is still used, for the languages the
files lack: Bokmål, Faroese, Old Swedish and the others.

## What differs from the website

- The words an etymology only mentions (`{{m|…}}`) are not in the extract.
- Case tables are better: singular and plural of pronouns and adjectives
  stand in a column each.
- Icelandic verbs have the infinitive, the past and the supine. The extract
  has lost what the other cells of their tables mean.
- Some words are missing: the Danish `i` is there only as the letter `I`.
- The extract is from 30 October 2026. Pages improved later are older here.
