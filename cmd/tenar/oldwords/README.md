# The words in «Gamle ord»

`words.json` has 646 short, old Nynorsk words, in the order they come up.
`word` and `id` name a word for good: readers' drawers are kept by
`word:id` (`oldwords.go`), so neither may change, and a word that goes out
of the list stays in the drawers it is in.

Sources:

- **Ivar Aasen, *Norsk Ordbog* (1873):** the words, what they mean and the
  Old Norse beside them. `id` is the article's number in the file
  `cmd/tolkaasen` makes. The meanings are written in English after Aasen.
- **Norsk Ordbank:** the forms, as they are spelled in Nynorsk today.
- **Nynorskordboka** (University of Bergen and the Language Council of
  Norway): the eight words with `"source":"nynorskordboka"`. `id` is the
  article's number there.

`"compared":true` means that the source only compares the word with the Old
Norse one: where it comes from is not certain.
