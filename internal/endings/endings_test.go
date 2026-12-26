package endings

import "testing"

// Ord med bindestrek fyre endingi hev streken sin sjølve. Ordi er dikta.
func TestHyphen(t *testing.T) {
	for _, c := range []struct {
		forms []string
		want  string
	}{
		{[]string{"SKJ", "SKJ-en", "SKJ-ar", "SKJ-ane"}, "-en, -ar, -ane"},
		{[]string{"fjee", "fjee-en", "fjee-ar", "fjee-ane"},
			"-en, -ar, -ane"},
		{[]string{"skjomre", "skjomra", "skjomrer", "skjomrene"},
			"-a, -er, -ene"},
	} {
		if got := Three("namnord", c.forms); got != c.want {
			t.Errorf("%s: %q, want %q", c.forms[0], got, c.want)
		}
	}
}
