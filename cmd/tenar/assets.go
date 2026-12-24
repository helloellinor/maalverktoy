package main

// Stilark, skript, skrifter og bilete. Adressa hev eit merke som skifter
// naar innhaldet gjer det («stil.css?v=1f0c…»), so nettlesaren kann
// gøyma fili for godt og aldri treng spyrja etter henne att.

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
)

const assetPath = "/statisk/"

type asset struct {
	raw, zipped []byte // zipped er nil naar det ikkje løner seg
	kind        string
	version     string
}

var reCSSURL = regexp.MustCompile(`url\("([\w.-]+)"\)`)

// assets er alt under statisk/, etter namnet paa fili. Stilarki viser
// til skriftene og bileti med merket deira.
var assets = sync.OnceValue(func() map[string]*asset {
	all := map[string]*asset{}
	files, err := fs.ReadDir(statisk, "statisk")
	if err != nil {
		log.Fatal(err)
	}
	add := func(name string, raw []byte) {
		sum := sha256.Sum256(raw)
		a := &asset{raw: raw, version: hex.EncodeToString(sum[:5]),
			kind: assetKind(name)}
		if z := gzipped(raw); len(z) < len(raw)*9/10 {
			a.zipped = z
		}
		all[name] = a
	}
	sheets := map[string][]byte{}
	for _, f := range files {
		raw, err := statisk.ReadFile("statisk/" + f.Name())
		if err != nil {
			log.Fatal(err)
		}
		if path.Ext(f.Name()) == ".css" {
			sheets[f.Name()] = raw
			continue
		}
		add(f.Name(), raw)
	}
	for name, raw := range sheets {
		add(name, reCSSURL.ReplaceAllFunc(raw, func(m []byte) []byte {
			file := string(reCSSURL.FindSubmatch(m)[1])
			a := all[file]
			if a == nil {
				log.Fatalf("%s: %s finst ikkje", name, file)
			}
			return []byte(`url("` + file + "?v=" + a.version + `")`)
		}))
	}
	return all
})

func assetKind(name string) string {
	switch ext := path.Ext(name); ext {
	case ".woff2":
		return "font/woff2"
	case ".webmanifest":
		return "application/manifest+json"
	case ".ico":
		return "image/x-icon"
	case ".js":
		return "text/javascript; charset=utf-8"
	default:
		return mime.TypeByExtension(ext)
	}
}

func gzipped(raw []byte) []byte {
	var out bytes.Buffer
	z, _ := gzip.NewWriterLevel(&out, gzip.BestCompression)
	z.Write(raw)
	z.Close()
	return out.Bytes()
}

// versioned set merket paa adressa til ei fil under statisk/.
func versioned(p string) string {
	if name, ok := strings.CutPrefix(p, assetPath); ok {
		if a := assets()[name]; a != nil {
			return p + "?v=" + a.version
		}
	}
	return p
}

func serveAsset(w http.ResponseWriter, r *http.Request) {
	a := assets()[strings.TrimPrefix(r.URL.Path, assetPath)]
	if a == nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", a.kind)
	h.Set("Cache-Control", "no-cache")
	if r.URL.Query().Get("v") == a.version {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	raw, tag := a.raw, a.version
	if a.zipped != nil {
		h.Set("Vary", "Accept-Encoding")
		if acceptsGzip(r) {
			h.Set("Content-Encoding", "gzip")
			raw, tag = a.zipped, tag+"-gz"
		}
	}
	h.Set("ETag", `"`+tag+`"`)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(raw))
}

func acceptsGzip(r *http.Request) bool {
	for _, v := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		name, q, _ := strings.Cut(strings.TrimSpace(v), ";")
		if name == "gzip" {
			q = strings.ReplaceAll(q, " ", "")
			return q != "q=0" && !strings.HasPrefix(q, "q=0.0")
		}
	}
	return false
}
