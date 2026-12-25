# tolkislex

Makes the files the `islex` source of `slaaupp` reads, so it no longer asks
islex.arnastofnun.is.

```sh
go run ./cmd/tolkislex
```

The first run downloads
[ISLEX, edition 2026-02](https://repository.clarin.is/repository/xmlui/handle/20.500.12537/376)
(11.7 MB, CC BY-SA 4.0, Þórdís Úlfarsdóttir and Halldóra Jónsdóttir, the
Árni Magnússon Institute for Icelandic Studies). Then it takes about seven
seconds to write 54,393 articles to `bøker/nedlasta/islex/`:

| File | Size | |
|---|---|---|
| `islex-tolka.ndjson` | 27 MB | one article per line |
| `islex-tolka.ndjson.idx` | 11 MB | language, form, places in the first file |

`slaaupp` needs both. It finds them by walking up from where it is, or from
`SLAAUPP_ISLEX=…/islex-tolka.ndjson`. Without them it asks the website as
before. It reads them from disk for each lookup, so they take no memory.

The folder is kept out of git. `-inn` and `-ut` choose other files.

## What is kept

- Meanings, equivalents, examples and field labels.
- `bruk`: how many examples and fixed phrases the entry has. slaaupp puts
  the everyday word first with it: `hest` is *hestur* before *drösull*.
- Fixed phrases themselves are left out: their translations are not what
  the headword is called. 2,000 or so entries hold only phrases, and have
  no meanings here.
