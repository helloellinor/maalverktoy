package article

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	_ "golang.org/x/image/webp"
	"golang.org/x/net/html/charset"
)

const (
	fetchTimeout = 25 * time.Second
	maxPage      = 12 << 20
	maxPicture   = 15 << 20
	maxPictures  = 60
	// Plain and true. With "Mozilla/5.0 (compatible; …)" in front,
	// Cloudflare took it for a false browser and refused (Gossamer).
	agent = "reading-list/1.0"
)

var errPrivate = errors.New("address is not on the open web")

// The addresses come from whoever saves an article, and the pages they
// lead to can point anywhere. The server stands on a private network,
// so it only goes to addresses on the open web. This is checked when
// it connects: after the name is looked up, and for every redirect.
var closedNets = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // Tailscale
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
}

func onOpenWeb(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	for _, n := range closedNets {
		if n.Contains(a) {
			return false
		}
	}
	return true
}

func openWebOnly(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if !onOpenWeb(ap.Addr()) || ap.Port() != 80 && ap.Port() != 443 {
		return errPrivate
	}
	return nil
}

func newClient() *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second, Control: openWebOnly}
	return &http.Client{
		Timeout: fetchTimeout,
		Transport: &http.Transport{ // no proxy: it would dial for us
			DialContext:         d.DialContext,
			TLSHandshakeTimeout: 10 * time.Second,
			MaxIdleConnsPerHost: 4,
			IdleConnTimeout:     30 * time.Second,
			ForceAttemptHTTP2:   true,
		},
	}
}

// get fetches at most limit bytes; more than that is an error. It also
// gives the address it ended at.
func (s *Store) get(ctx context.Context, addr, accept string,
	limit int64) ([]byte, string, *url.URL, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, "", nil, err
	}
	r.Header.Set("User-Agent", agent)
	r.Header.Set("Accept", accept)
	res, err := s.client.Do(r)
	if err != nil {
		return nil, "", nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", nil, fmt.Errorf("answered %s", res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = errors.New("too large")
	}
	return data, res.Header.Get("Content-Type"), res.Request.URL, err
}

// fetchPage gives the page as UTF-8, and where it was in the end.
func (s *Store) fetchPage(ctx context.Context, u *url.URL) (string,
	*url.URL, error) {
	data, kind, at, err := s.get(ctx, u.String(),
		"text/html,application/xhtml+xml", maxPage)
	if err != nil {
		return "", nil, err
	}
	r, err := charset.NewReader(bytes.NewReader(data), kind)
	if err != nil {
		return "", nil, err
	}
	page, err := io.ReadAll(r)
	return string(page), at, err
}

// picture is a picture as it came, with its size.
type picture struct {
	data          []byte
	ext           string
	width, height int
}

// pictureTypes are the formats that are kept. SVG is not: it can hold
// scripts.
var pictureTypes = map[string]string{"jpeg": ".jpg", "png": ".png",
	"gif": ".gif", "webp": ".webp"}

func (s *Store) fetchPicture(ctx context.Context,
	addr string) (picture, error) {
	data, _, _, err := s.get(ctx, addr,
		"image/jpeg,image/png,image/webp;q=0.8,image/gif;q=0.8",
		maxPicture)
	if err != nil {
		return picture{}, err
	}
	c, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return picture{}, err
	}
	return picture{data, pictureTypes[format], c.Width, c.Height}, nil
}

// ---- The feed --------------------------------------------------------

// feedDay looks the article up in the paper's feed and gives the day it
// says it was published, or "".
func (s *Store) feedDay(ctx context.Context, feed string,
	page *url.URL) string {
	data, _, _, err := s.get(ctx, feed,
		"application/atom+xml,application/rss+xml,*/*;q=0.5", maxPage)
	if err != nil {
		return ""
	}
	return dayInFeed(data, page)
}

func dayInFeed(data []byte, page *url.URL) string {
	var f struct {
		Entries []struct { // Atom
			Links []struct {
				Href string `xml:"href,attr"`
			} `xml:"link"`
			Published string `xml:"published"`
		} `xml:"entry"`
		Items []struct { // RSS
			Link string `xml:"link"`
			Date string `xml:"pubDate"`
		} `xml:"channel>item"`
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	d.CharsetReader = charset.NewReaderLabel
	if d.Decode(&f) != nil {
		return ""
	}
	for _, e := range f.Entries {
		for _, l := range e.Links {
			if sameAddress(l.Href, page) {
				return day(e.Published)
			}
		}
	}
	for _, i := range f.Items {
		if !sameAddress(i.Link, page) {
			continue
		}
		for _, form := range []string{time.RFC1123Z, time.RFC1123} {
			t, err := time.Parse(form, strings.TrimSpace(i.Date))
			if err == nil {
				return t.Format("2006-01-02")
			}
		}
	}
	return ""
}

func sameAddress(raw string, page *url.URL) bool {
	u, err := CleanURL(raw)
	return err == nil && addressKey(u) == addressKey(page)
}

// addressKey is the same for http and https, with and without www and a
// slash at the end.
func addressKey(u *url.URL) string {
	key := strings.TrimPrefix(u.Host, "www.") +
		strings.TrimSuffix(u.EscapedPath(), "/")
	if u.RawQuery != "" {
		key += "?" + u.RawQuery
	}
	return key
}
