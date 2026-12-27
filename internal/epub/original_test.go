package epub

import "testing"

func TestOriginalTitle(t *testing.T) {
	for in, want := range map[string]string{
		"© Kari 2015\nOriginaltittel: The Long Road\nISBN 1":               "The Long Road",
		"Originalens tittel The art of rowing\n© Kari":                     "The art of rowing",
		"Originalets titel: Havet\nCopyright © 2013":                       "Havet",
		"Translation of: Elgen.\neISBN 978":                                "Elgen",
		"Copyright 1997\nOriginally published in Norwegian as Kjærleik\nx": "Kjærleik",
		"First published as “Bryggeriet”\n© 2009":                          "Bryggeriet",
		"Original title: Vatn © Kari 1990":                                 "Vatn",
		"First published as a paperback in 1972\nISBN 4":                   "",
		"First published in 1996 by Testforlaget\n© Kari":                  "",
		"the originally titled book\n© Kari":                               "",
		"Originaltittel: Uten rettar":                                      "",
	} {
		if got := originalIn(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
