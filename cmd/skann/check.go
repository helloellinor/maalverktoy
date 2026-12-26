package main

// The word check after assembly. It applies the hand-checked fixes,
// mends clear OCR slips, and lists the words no word list knows,
// with their pages, for a human to sort into the author's own
// spellings and OCR slips.
//
// Words count as known when they are in tesseract's word list for
// Norwegian, in -words lists, in the shelf's words.txt (real words
// found in proofreading), or, with -lookup, in Bokmålsordboka or
// Nynorskordboka (ord.uib.no; answers cached in bøker/nb/).

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

func checkBook(o nbOptions) error {
	known, err := loadKnown(o)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(o.book())
	if err != nil {
		return err
	}
	head, text := splitFront(string(raw))
	var log strings.Builder

	fixes, err := loadFixes(o.shelfFile(".fixes"))
	if err != nil {
		return err
	}
	// The rules first, so a hand fix can set a rule's slip right.
	text = standardFixes(text, o.lang, &log)
	text = applyFixes(text, fixes, &log)
	if o.lookup {
		if err := lookupUnknown(o, text, known); err != nil {
			return err
		}
	}
	text = autofix(text, known, &log)
	err = os.WriteFile(o.book(), []byte(head+text), 0o644)
	if err != nil {
		return err
	}
	report := checkReport(text, known, o.lang, log.String())
	path := o.shelfFile(".check.txt")
	fmt.Printf("wrote %s\n", path)
	return os.WriteFile(path, []byte(report), 0o644)
}

func splitFront(s string) (string, string) {
	if !strings.HasPrefix(s, "---\n") {
		return "", s
	}
	end := strings.Index(s[4:], "\n---\n")
	if end < 0 {
		return "", s
	}
	cut := 4 + end + len("\n---\n")
	return s[:cut], s[cut:]
}

// known is the set of real words, lower case.
type known map[string]bool

func (k known) has(w string) bool {
	lw := strings.ToLower(w)
	if k[lw] {
		return true
	}
	parts := strings.Split(lw, "-")
	if len(parts) < 2 {
		return false
	}
	for _, p := range parts {
		if !k[p] {
			return false
		}
	}
	return true
}

func loadKnown(o nbOptions) (known, error) {
	k := known{}
	lists := append([]string{}, o.words...)
	if tw, err := tessWords(o.work); err == nil {
		lists = append(lists, tw)
	} else {
		fmt.Printf("no tesseract word list: %v\n", err)
	}
	lists = append(lists, filepath.Join(o.shelf, "words.txt"))
	for _, path := range lists {
		err := readWords(path, k)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	cache, _ := readCache(o)
	for w, ok := range cache {
		if ok {
			k[w] = true
		}
	}
	return k, nil
}

// readWords adds the first field of every line; # starts a comment.
func readWords(path string, k known) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		t, _, _ := strings.Cut(sc.Text(), "#")
		if fs := strings.Fields(t); len(fs) > 0 {
			k[strings.ToLower(fs[0])] = true
		}
	}
	return sc.Err()
}

// tessWords writes tesseract's own Norwegian word list (220 000
// forms, Bokmål and Nynorsk) into dir once and returns its path.
func tessWords(dir string) (string, error) {
	out := filepath.Join(dir, "words-nor.txt")
	if st, err := os.Stat(out); err == nil && st.Size() > 0 {
		return out, nil
	}
	b, err := exec.Command("tesseract", "--list-langs").Output()
	if err != nil {
		return "", err
	}
	first, _, _ := strings.Cut(string(b), "\n")
	parts := strings.Split(first, "\"")
	if len(parts) < 3 {
		return "", fmt.Errorf("no tessdata folder in %q", first)
	}
	tmp, err := os.MkdirTemp("", "skann")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	stem := filepath.Join(tmp, "nor.")
	src := filepath.Join(parts[1], "nor.traineddata")
	err = exec.Command("combine_tessdata", "-u", src, stem).Run()
	if err != nil {
		return "", fmt.Errorf("combine_tessdata: %w", err)
	}
	err = exec.Command("dawg2wordlist", stem+"lstm-unicharset",
		stem+"lstm-word-dawg", out).Run()
	if err != nil {
		return "", fmt.Errorf("dawg2wordlist: %w", err)
	}
	return out, nil
}

// A fix is a hand-checked change: «wrong<TAB>right» on a line of
// <slug>.fixes, whole words, every place it occurs. Use a few words
// around a slip to change only that one place.
type fix struct{ wrong, right string }

func loadFixes(path string) ([]fix, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []fix
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		t := sc.Text()
		if strings.TrimSpace(t) == "" || strings.HasPrefix(t, "#") {
			continue
		}
		wrong, right, ok := strings.Cut(t, "\t")
		if !ok {
			return nil, fmt.Errorf("%s:%d: want wrong<TAB>right",
				path, n)
		}
		out = append(out, fix{wrong, right})
	}
	return out, sc.Err()
}

// wholeWord matches s with no letter just before or after it.
func wholeWord(s string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[^\p{L}])(` + regexp.QuoteMeta(s) +
		`)([^\p{L}]|$)`)
}

// replaceWord replaces whole-word s with r and counts the changes. The
// match takes the letter-less character on each side, so the search goes
// on from the end of the word itself, to catch neighbours like «og og».
func replaceWord(text, s, r string) (string, int) {
	re := wholeWord(s)
	var b strings.Builder
	n, from := 0, 0
	for from < len(text) {
		m := re.FindStringSubmatchIndex(text[from:])
		if m == nil {
			break
		}
		b.WriteString(text[from : from+m[4]])
		b.WriteString(r)
		from += m[5]
		n++
	}
	b.WriteString(text[from:])
	return b.String(), n
}

func applyFixes(text string, fixes []fix, log *strings.Builder) string {
	for _, f := range fixes {
		var n int
		text, n = replaceWord(text, f.wrong, f.right)
		if n == 0 {
			fmt.Fprintf(log, "unused fix\t%s\n", f.wrong)
			continue
		}
		fmt.Fprintf(log, "fix\t%s\t%s\t%d\n", f.wrong, f.right, n)
	}
	return text
}

var (
	// «1 morgon» is «I morgon»: a lone 1 opening a sentence or a
	// line of speech, before a word in lower case.
	reOneForI = regexp.MustCompile(
		`(^|\n|[.!?:]\s|[–—«(]\s?)1 (\p{Ll})`)
	// «à» is not Norwegian; alone it is the infinitive mark å.
	reGraveA = regexp.MustCompile(`(^|\s)à(\s)`)
)

// standardFixes applies the rules above and reAlsoOg: Vision drops
// the grave of «òg» often, and in Fuglane and Is-slottet 39 of 40
// «og» right before a stop are «òg» in print. Bokmål has no «òg», so
// a Bokmål book goes without that rule.
func standardFixes(text string, lang language,
	log *strings.Builder) string {
	type rule struct {
		name string
		re   *regexp.Regexp
		to   string
	}
	rules := []rule{
		{"1 → I opening a sentence", reOneForI, "${1}I $2"},
		{"à → å", reGraveA, "${1}å$2"},
	}
	if lang.alsoOg {
		rules = append(rules,
			rule{"og → òg before a stop", reAlsoOg, "${1}òg$3"})
	}
	for _, r := range rules {
		n := len(r.re.FindAllString(text, -1))
		text = r.re.ReplaceAllString(text, r.to)
		fmt.Fprintf(log, "rule\t%s\t%d\n", r.name, n)
	}
	n := 0
	text = wordRE.ReplaceAllStringFunc(text, func(w string) string {
		f := strayLetters.Replace(w)
		if f != w {
			n++
		}
		return f
	})
	fmt.Fprintf(log, "rule\tstray letters (ă ả ä → å …)\t%d\n", n)
	return text
}

// Letters OCR mixes up, tried on words no list knows. (Vision reads
// accents well: where it gives «óg» for «òg», Fuglane's print has
// the acute too, so ó and ò are not swapped.)
// Vision often reads f as t («tjord»).
var swaps = []struct{ from, to string }{
	{"ı", "i"}, {"I", "l"}, {"1", "I"}, {"1", "l"}, {"ie", "le"},
	{"ttt", "tt"}, {"rn", "m"}, {"li", "h"}, {"t", "f"},
	{"T", "F"}, {"i", "j"}, {"i", "l"}, {"a", "å"},
}

// strayLetters are letters Vision puts in that Norwegian print has
// not: mostly å with the ring read as some other mark.
var strayLetters = strings.NewReplacer(
	"ä", "å", "ă", "å", "ả", "å", "ắ", "å", "ằ", "å", "ạ", "å",
	"ã", "å", "Ä", "Å", "Ă", "Å", "Ả", "Å", "Ã", "Å",
	"ợ", "o", "ơ", "o", "ọ", "o", "ř", "r", "ț", "t", "ţ", "t",
	"ü", "u", "ì", "l",
)

// autofix mends a word no list knows when exactly one swap of
// look-alike letters gives a known word: «Iampa» → «lampa». A word
// the book itself has twice or more counts as known here too.
func autofix(text string, k known, log *strings.Builder) string {
	done := map[string]int{}
	to := map[string]string{}
	accents := accentMap(k)
	book := map[string]int{}
	for _, w := range wordRE.FindAllString(text, -1) {
		book[strings.ToLower(w)]++
	}
	real := func(c string) bool {
		return k.has(c) || book[strings.ToLower(c)] >= 2
	}
	text = wordRE.ReplaceAllStringFunc(text, func(w string) string {
		if k.has(w) {
			return w
		}
		if fix, ok := to[w]; ok {
			done[w]++
			return fix
		}
		found := map[string]bool{}
		if a, ok := accents[strings.ToLower(w)]; ok {
			found[sameCase(w, a)] = true
		}
		// Vision reads «!» after a word as «l»: «Neil» is «Nei!».
		if stem, ok := strings.CutSuffix(w, "l"); ok && real(stem) {
			found[stem+"!"] = true
		}
		for _, s := range swaps {
			for i := 0; i+len(s.from) <= len(w); i++ {
				if w[i:i+len(s.from)] != s.from {
					continue
				}
				c := w[:i] + s.to + w[i+len(s.from):]
				if real(c) {
					found[c] = true
				}
			}
			// The same slip twice in a word: «katte» for «kaffe».
			c := strings.ReplaceAll(w, s.from, s.to)
			if c != w && real(c) {
				found[c] = true
			}
		}
		if len(found) != 1 {
			return w
		}
		for c := range found {
			to[w] = c
		}
		done[w]++
		return to[w]
	})
	var lines []string
	for w, n := range done {
		lines = append(lines, fmt.Sprintf("auto\t%s\t%s\t%d", w,
			to[w], n))
	}
	sort.Strings(lines)
	for _, l := range lines {
		log.WriteString(l + "\n")
	}
	return text
}

// tokenRE finds page marks and words in reading order.
var tokenRE = regexp.MustCompile(`\[s\. (\w+)\]|[\p{L}]+(?:-[\p{L}]+)*`)

// seen is where a word occurs.
type seen struct {
	n     int
	pages []string
}

func (s *seen) add(page string) {
	s.n++
	if len(s.pages) == 0 || s.pages[len(s.pages)-1] != page {
		s.pages = append(s.pages, page)
	}
}

// unknownWords lists every word no list knows, with its pages.
func unknownWords(text string, k known) map[string]*seen {
	out := map[string]*seen{}
	page := "?"
	for _, m := range tokenRE.FindAllStringSubmatch(text, -1) {
		if m[1] != "" {
			page = m[1]
			continue
		}
		if k.has(m[0]) {
			continue
		}
		if out[m[0]] == nil {
			out[m[0]] = &seen{}
		}
		out[m[0]].add(page)
	}
	return out
}

// reAlsoOg is «og» right before a stop: the conjunction seldom ends
// a clause, so this is mostly «òg» (also) with its accent lost.
var reAlsoOg = regexp.MustCompile(`(^|\s)(og)([.,!?;:])`)

func checkReport(text string, k known, lang language,
	log string) string {
	unknown := unknownWords(text, k)
	words := make([]string, 0, len(unknown))
	for w := range unknown {
		words = append(words, w)
	}
	sort.Slice(words, func(i, j int) bool {
		a, b := unknown[words[i]], unknown[words[j]]
		if a.n != b.n {
			return a.n < b.n
		}
		return words[i] < words[j]
	})
	once := 0
	for _, w := range words {
		if unknown[w].n == 1 {
			once++
		}
	}
	ogPages := pagesOf(text, reAlsoOg)

	var b strings.Builder
	fmt.Fprintf(&b, "# %d words no list knows (%d seen once). "+
		"Columns: times, word, pages.\n", len(words), once)
	fmt.Fprintf(&b, "# Seen once is the likeliest OCR slip; the "+
		"author's own spellings come back many times.\n")
	for _, w := range words {
		s := unknown[w]
		fmt.Fprintf(&b, "%d\t%s\t%s\n", s.n, w,
			strings.Join(s.pages, " "))
	}
	rest := ""
	if lang.alsoOg {
		rest = " (the rest became «òg»)"
	}
	fmt.Fprintf(&b, "\n# «og» left before a stop%s: %d, pages %s\n",
		rest, len(ogPages), strings.Join(ogPages, " "))
	fmt.Fprintf(&b, "\n# Changes made\n%s", log)
	return b.String()
}

// pagesOf gives the page of every match of re.
func pagesOf(text string, re *regexp.Regexp) []string {
	var out []string
	marks := regexp.MustCompile(`\[s\. (\w+)\]`).
		FindAllStringSubmatchIndex(text, -1)
	for _, m := range re.FindAllStringIndex(text, -1) {
		page := "?"
		for _, mk := range marks {
			if mk[0] > m[0] {
				break
			}
			page = text[mk[2]:mk[3]]
		}
		out = append(out, page)
	}
	return out
}

// The ord.uib.no answers, kept so each word is asked once.
func cachePath(o nbOptions) string {
	return filepath.Join(o.work, "ord-uib.json")
}

func readCache(o nbOptions) (map[string]bool, error) {
	c := map[string]bool{}
	raw, err := os.ReadFile(cachePath(o))
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(raw, &c)
}

// lookupUnknown asks ord.uib.no about every word still unknown, both
// as written and with each accent taken away, a few a second.
func lookupUnknown(o nbOptions, text string, k known) error {
	cache, _ := readCache(o)
	var ask []string
	for w := range unknownWords(text, k) {
		lw := strings.ToLower(w)
		if _, done := cache[lw]; !done {
			ask = append(ask, lw)
		}
	}
	sort.Strings(ask)
	fmt.Printf("asking ord.uib.no about %d words\n", len(ask))
	client := &http.Client{Timeout: 30 * time.Second}
	for i, w := range ask {
		ok, err := inDictionary(client, w)
		if err != nil {
			fmt.Printf("%s: %v\n", w, err)
			continue
		}
		cache[w] = ok
		if ok {
			k[w] = true
		}
		if i%100 == 99 {
			fmt.Printf("asked %d\n", i+1)
			saveCache(o, cache)
		}
		time.Sleep(150 * time.Millisecond)
	}
	return saveCache(o, cache)
}

func saveCache(o nbOptions, c map[string]bool) error {
	raw, err := json.MarshalIndent(c, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(cachePath(o), raw, 0o644)
}

// inDictionary asks whether w is a word or a form of one in
// Bokmålsordboka or Nynorskordboka.
func inDictionary(c *http.Client, w string) (bool, error) {
	u := "https://ord.uib.no/api/articles?dict=bm,nn&scope=ei&w=" +
		url.QueryEscape(w)
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", "maalvevet-skann/1")
	resp, err := c.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var a struct {
		Meta map[string]struct {
			Total int `json:"total"`
		} `json:"meta"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&a); err != nil {
		return false, err
	}
	return a.Meta["bm"].Total+a.Meta["nn"].Total > 0, nil
}

// stripAccents takes away the accents Norwegian uses (not å, æ, ø).
func stripAccents(w string) string {
	return strings.Map(func(r rune) rune {
		switch unicode.ToLower(r) {
		case 'ò', 'ó', 'ô':
			return 'o'
		case 'é', 'è', 'ê':
			return 'e'
		case 'â', 'à', 'á':
			return 'a'
		}
		return r
	}, w)
}

// sameCase gives w the capital first letter of like, if it has one.
func sameCase(like, w string) string {
	r := []rune(w)
	if f := []rune(like); len(r) > 0 && unicode.IsUpper(f[0]) {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

// accentMap maps a word with its accent lost («ide») to the known
// word with the accent («idé»), when the bare form is no word.
func accentMap(k known) map[string]string {
	m := map[string]string{}
	for w := range k {
		bare := stripAccents(w)
		if bare != w && !k[bare] {
			m[bare] = w
		}
	}
	return m
}
