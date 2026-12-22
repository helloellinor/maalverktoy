package norront

// Choice is one answer to «what sound does this letter have?».
type Choice struct {
	IPA   string
	Label string // Nynorsk, for the reader
	Right bool
}

// confused lists, for the letters that trip a Norwegian mouth, the sounds
// worth choosing between. Letters read as in Norwegian have no card.
var confused = func() map[string][]Choice {
	c := func(ipa, label string) Choice { return Choice{ipa, label, false} }
	m := map[string][]Choice{}
	for _, g := range []struct {
		keys    []string
		choices []Choice
	}{
		{[]string{"g", "-g-", "gt", "ng"}, []Choice{c("ɡ", "hard g"),
			c("ɣ", "mjuk g"), c("x", "ch i «ach»"), c("ŋɡ", "ng og så g")}},
		{[]string{"f", "-f-", "ft"}, []Choice{c("f", "f"), c("v", "v"),
			c("w", "engelsk w")}},
		{[]string{"v"}, []Choice{c("w", "engelsk w"), c("v", "v"),
			c("f", "f")}},
		{[]string{"hv"}, []Choice{c("hw", "h og så engelsk w"),
			c("kv", "kv"), c("v", "v")}},
		{[]string{"þ", "ð"}, []Choice{c("θ", "th i «thing»"),
			c("ð", "th i «this»"), c("t", "t"), c("d", "d")}},
		{[]string{"x", "z"}, []Choice{c("xs", "ch i «ach» og så s"),
			c("ts", "t og s"), c("s", "s")}},
		{[]string{"a", "á", "æ", "ǫ"}, []Choice{c("ɑ", "kort a"),
			c("ɑː", "lang a"), c("æː", "lang æ"), c("ɔ", "å i «åtte»")}},
		{[]string{"e", "é"}, []Choice{c("e", "kort e"),
			c("eː", "lang e"), c("æː", "lang æ")}},
		{[]string{"i", "í", "y", "ý"}, []Choice{c("i", "kort i"),
			c("iː", "lang i"), c("y", "kort y"), c("yː", "lang y")}},
		{[]string{"o", "ó", "u", "ú"}, []Choice{
			c("o", "kort, å i «båt»"), c("oː", "lang, å i «båt»"),
			c("u", "kort, o i «bok»"), c("uː", "lang, o i «bok»")}},
		{[]string{"ø", "ǿ"}, []Choice{c("ø", "kort ø"),
			c("øː", "lang ø"), c("æː", "lang æ")}},
		{[]string{"au", "ei", "ey"}, []Choice{c("ɑu", "a og u"),
			c("ei", "e og i"), c("ey", "e og y"), c("øː", "lang ø")}},
	} {
		for _, k := range g.keys {
			m[k] = g.choices
		}
	}
	return m
}()

// Choices gives the answers for a sound, one of them right, or nil when
// the sound is not worth asking about.
func Choices(s Sound) []Choice {
	if s.Key == doubled {
		short := entryOf[string([]rune(s.Letters)[0])].IPA
		return []Choice{{s.IPA, "lang", true}, {short, "kort", false}}
	}
	out := append([]Choice(nil), confused[s.Key]...)
	for i := range out {
		out[i].Right = out[i].IPA == s.IPA
	}
	return out
}
