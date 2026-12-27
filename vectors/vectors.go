// Package vectors holds the files the web reader and the phone reader
// share, byte for byte.
package vectors

import _ "embed"

// Hyphenation is the rules for Nynorsk; see SPEC.md.
//
//go:embed hyphenation.json
var Hyphenation []byte

// Inflection is how to choose among the ways to inflect a word.
//
//go:embed inflection.json
var Inflection []byte
