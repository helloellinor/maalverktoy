package main

// The epub step: pandoc turns the finished book into an EPUB for a
// reader or a phone. Page marks become empty anchors («#s42»), so
// the text reads clean and a page can still be found. A picture
// <slug>.jpg on the shelf is the cover.

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var rePageMark = regexp.MustCompile(`\[s\. (\w+)\] ?`)

func writeEpub(o nbOptions) error {
	raw, err := os.ReadFile(o.book())
	if err != nil {
		return err
	}
	head, body := splitFront(string(raw))
	body = rePageMark.ReplaceAllString(body, "[]{#s$1}")
	tmp, err := os.MkdirTemp("", "skann")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	src := filepath.Join(tmp, o.slug+".md")
	err = os.WriteFile(src, []byte(head+body), 0o644)
	if err != nil {
		return err
	}
	out := o.shelfFile(".epub")
	args := []string{src, "-f", "markdown", "-t", "epub3",
		"--split-level=2", "-M", "lang=" + o.lang.code, "-o", out}
	if y := frontValue(head, "year"); y != "" {
		args = append(args, "-M", "date="+y)
	}
	cover := o.shelfFile(".jpg")
	if _, err := os.Stat(cover); err == nil {
		args = append(args, "--epub-cover-image="+cover)
	}
	cmd := exec.Command("pandoc", args...)
	if b, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("pandoc: %v: %s", err, b)
	}
	if err := joinPartTitles(out); err != nil {
		return err
	}
	fmt.Printf("wrote %s\n", out)
	return nil
}

var (
	// The files pandoc makes of the text, and one with only a title.
	chapterFile = regexp.MustCompile(`/(ch\d+)\.xhtml$`)
	onlyTitle   = regexp.MustCompile(
		`(?s)<body[^>]*>\s*(<section[^>]*class="level1"[^>]*>\s*` +
			`<h1[^>]*>.*?</h1>\s*</section>)\s*</body>`)
	bodyStart = regexp.MustCompile(`<body[^>]*>\n?`)
)

// joinPartTitles moves the title of a part into the file of its first
// chapter. pandoc gives every heading a file of its own, so the title
// of a part was a chapter with nothing in it.
func joinPartTitles(path string) error {
	names, files, err := readZip(path)
	if err != nil {
		return err
	}
	gone := map[string]bool{}
	var moved []string // old name, new name
	title, from := "", ""
	for _, name := range names {
		m := chapterFile.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		text := files[name]
		if title != "" {
			at := bodyStart.FindStringIndex(text)
			if at == nil {
				return fmt.Errorf("%s: no body in %s", path, name)
			}
			files[name] = text[:at[1]] + title + "\n" + text[at[1]:]
			moved = append(moved, from+".xhtml", m[1]+".xhtml")
			gone[strings.Replace(name, m[1], from, 1)] = true
			title = ""
			continue
		}
		if t := onlyTitle.FindStringSubmatch(text); t != nil {
			title, from = t[1], m[1]
		}
	}
	if len(gone) == 0 {
		return nil
	}
	links := strings.NewReplacer(moved...)
	for name, text := range files {
		switch filepath.Ext(name) {
		case ".opf":
			for i := 0; i < len(moved); i += 2 {
				id := strings.TrimSuffix(moved[i], ".xhtml") + "_xhtml"
				text = regexp.MustCompile(`\s*<item(ref)? id(ref)?="`+
					id+`"[^>]*/>`).ReplaceAllString(text, "")
			}
			files[name] = text
		case ".ncx", ".xhtml":
			files[name] = links.Replace(text)
		}
	}
	return writeZip(path, names, files, gone)
}

func readZip(path string) (names []string, files map[string]string,
	err error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, nil, err
	}
	defer z.Close()
	files = map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			return nil, nil, err
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return nil, nil, err
		}
		names = append(names, f.Name)
		files[f.Name] = string(b)
	}
	return names, files, nil
}

// writeZip writes the files in the order of names. An EPUB begins with
// the file mimetype, not packed.
func writeZip(path string, names []string, files map[string]string,
	gone map[string]bool) error {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, name := range names {
		if gone[name] {
			continue
		}
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if name == "mimetype" {
			h.Method = zip.Store
		}
		w, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(w, files[name]); err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	return writeWhole(path, b.Bytes())
}

// frontValue reads «key: value» from the metadata block.
func frontValue(head, key string) string {
	for _, l := range strings.Split(head, "\n") {
		if v, ok := strings.CutPrefix(l, key+": "); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
