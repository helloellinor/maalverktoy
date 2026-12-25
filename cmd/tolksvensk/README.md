# tolksvensk

Makes the files `slaaupp` reads Swedish in, from three resources at
[Språkbanken Text](https://spraakbanken.gu.se/) (CC BY 4.0).

```sh
go run ./cmd/tolksvensk
```

The first run downloads 312 MB: `saldom.xml` (254 MB), `dalin.xml` (34 MB)
and `soederwall.xml` (25 MB). Delete them to fetch newer ones; slaaupp does
not read them. Then it takes about 13 seconds to write
`svensk-tolka.ndjson` (25 MB) and its index, `.idx` (26 MB), to
`bøker/nedlasta/svensk/`. `slaaupp` needs both, and finds them by walking up
from where it is, or from `SLAAUPP_SVENSK=…/svensk-tolka.ndjson`. They are
read from disk for each lookup, so they take no memory. The folder is kept
out of git.

| Part | Entries | In slaaupp |
|---|---|---|
| Dalin, *Ordbok öfver svenska språket*, 1850–53 | 62,327 | source `dalin`, resting |
| Söderwall, *Ordbok öfver svenska medeltids-språket* | 22,572 | source `soederwall`, resting |
| SALDO's morphology: base form of 865,000 forms | 119,315 | `svenska` and `dalin` find the base form themselves |

A resting source is asked only by name: `slaaupp -berre dalin qvinna`, or
`/tyding?ord=qvinna&kjelder=dalin`.

## Worth knowing

- Dalin spells as in 1850. 3,005 headwords are found under today's spelling
  too: *kvinna* gives *qvinna*, *järn* gives *jern*. The new spelling is a
  guess that counts only when SALDO has it with the same word class. A few
  are wrong (*esse* under *essä*).
- Old plural verbs (*äro*, *voro*, *gingo*) are not in SALDO.
- Söderwall's variant spellings are indexed (*hws*), bare endings (*-or*)
  are not. Quotations without quotation marks in the file are left out, and
  so are the lists of compounds.
- The scanning errors in Dalin and Söderwall are in the downloads.
