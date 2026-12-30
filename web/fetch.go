// Package web reads a novel from its page on a website: the list of chapters,
// and then the text of each one. It only uses pages that anyone can open, asks
// for one page at a time, and stops where a site asks it to.
package web

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const agent = "Mozilla/5.0 (compatible; TezReader; personal novel reader)"

const (
	maxPage  = 12 << 20
	maxImage = 15 << 20
)

// Errors that mean more than "it did not work this time".
var (
	ErrGone   = errors.New("this page no longer exists on the site")
	ErrLocked = errors.New("the next chapter is locked on the site. It is added once the site opens it for everyone")
	ErrNoText = errors.New("no chapter text was found on this page")
)

// Refused is a site that does not let the app read it.
type Refused struct{ Msg string }

func (r *Refused) Error() string { return r.Msg }

// Client fetches pages at a gentle pace.
type Client struct {
	HTTP  *http.Client
	Gap   time.Duration // between two requests to one site
	Local bool          // allow addresses on this computer, for tests

	mu    sync.Mutex
	sites map[string]*site
}

type site struct {
	mu    sync.Mutex // one request at a time
	next  time.Time
	gap   time.Duration
	rules []robot
	asked bool
}

func New() *Client {
	jar, _ := cookiejar.New(nil)
	c := &Client{Gap: 1200 * time.Millisecond}
	c.HTTP = &http.Client{Timeout: 45 * time.Second, Jar: jar, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 8 {
			return errors.New("the site keeps sending the app from page to page")
		}
		return c.allowed(r.URL)
	}}
	return c
}

// Parse checks a link that someone typed or pasted.
func (c *Client) Parse(s string) (*url.URL, error) {
	s = strings.TrimSpace(s)
	if s != "" && !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || !strings.Contains(u.Host, ".") && !c.Local {
		return nil, errors.New("this does not look like a link. Copy the address of the novel's page from your browser")
	}
	u.Fragment = ""
	return u, c.allowed(u)
}

func (c *Client) allowed(u *url.URL) error {
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("only links that start with http or https work")
	}
	if c.Local {
		return nil
	}
	h := strings.ToLower(u.Hostname())
	ip := net.ParseIP(h)
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") || ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()) {
		return errors.New("this address is not a website")
	}
	return nil
}

type page struct {
	URL  *url.URL
	Type string
	Body []byte
}

func (c *Client) site(host string) *site {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sites == nil {
		c.sites = map[string]*site{}
	}
	s := c.sites[host]
	if s == nil {
		s = &site{gap: c.Gap}
		c.sites[host] = s
	}
	return s
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (c *Client) get(ctx context.Context, u *url.URL, from string, limit int64) (*page, error) {
	return c.send(ctx, u, from, limit, nil)
}

// send fetches one address, waiting its turn. It tries again when the site is
// busy or the connection fails. With a form it is a POST.
func (c *Client) send(ctx context.Context, u *url.URL, from string, limit int64, form url.Values) (*page, error) {
	if err := c.allowed(u); err != nil {
		return nil, err
	}
	s := c.site(u.Host)
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.asked {
		r := *u
		r.Path, r.RawPath, r.RawQuery = "/robots.txt", "", ""
		p, _, err := c.once(ctx, &r, "", 1<<20, nil)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		s.asked = true
		if err == nil && !strings.Contains(p.Type, "html") {
			var gap time.Duration
			s.rules, gap = robots(p.Body)
			s.gap = max(s.gap, min(gap, 30*time.Second))
		}
		s.next = time.Now().Add(s.gap)
	}
	if !permitted(s.rules, u) {
		return nil, &Refused{u.Hostname() + " asks apps not to fetch this page, so Tez Reader leaves it alone"}
	}
	for try := 0; ; try++ {
		if err := sleep(ctx, time.Until(s.next)); err != nil {
			return nil, err
		}
		p, wait, err := c.once(ctx, u, from, limit, form)
		s.next = time.Now().Add(s.gap)
		if err == nil || wait < 0 || ctx.Err() != nil || try == 4 {
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			return p, err
		}
		if wait == 0 {
			wait = time.Duration(2<<try) * c.Gap
		} else if s.gap < 5*time.Second {
			s.gap = s.gap * 3 / 2 // it asked for a slower pace
		}
		s.next = time.Now().Add(wait)
	}
}

const never = -1

// once makes one request. wait says when to try again; never means not at all.
func (c *Client) once(ctx context.Context, u *url.URL, from string, limit int64, form url.Values) (p *page, wait time.Duration, err error) {
	method, body0 := "GET", io.Reader(nil)
	if form != nil {
		method, body0 = "POST", strings.NewReader(form.Encode())
	}
	r, err := http.NewRequestWithContext(ctx, method, u.String(), body0)
	if err != nil {
		return nil, never, err
	}
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	r.Header.Set("User-Agent", agent)
	r.Header.Set("Accept", "text/html,application/xhtml+xml,image/*;q=0.9,*/*;q=0.5")
	r.Header.Set("Accept-Language", "en,*;q=0.5")
	if from != "" {
		r.Header.Set("Referer", from)
	}
	res, err := c.HTTP.Do(r)
	if err != nil {
		var dns *net.DNSError
		if errors.As(err, &dns) && dns.IsNotFound {
			return nil, never, fmt.Errorf("%s was not found. Check the link and your internet connection", u.Hostname())
		}
		return nil, 0, fmt.Errorf("%s could not be reached. Check your internet connection", u.Hostname())
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, 0, fmt.Errorf("the connection to %s broke off", u.Hostname())
	}
	if int64(len(body)) > limit {
		return nil, never, errors.New("this page is too large")
	}
	host := u.Hostname()
	head := body[:min(len(body), 4096)]
	if res.Header.Get("Cf-Mitigated") != "" || challenge.Match(head) {
		return nil, never, &Refused{host + " checks that a person is reading, so apps cannot fetch novels from it. If you can save the chapters in your browser, put them in a ZIP and open that here"}
	}
	switch code := res.StatusCode; {
	case code == 200:
		return &page{res.Request.URL, strings.ToLower(res.Header.Get("Content-Type")), body}, 0, nil
	case code == 404 || code == 410:
		return nil, never, ErrGone
	case code == 401 || code == 402:
		return nil, never, ErrLocked
	case code == 403 || code == 406 || code == 451:
		return nil, never, &Refused{host + " does not let apps read this page"}
	case code == 429 || code == 503:
		w := time.Duration(0)
		if n, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && n > 0 {
			w = time.Duration(n) * time.Second
		} else if code == 429 {
			w = 20 * time.Second
		}
		if w > 3*time.Minute {
			w = never
		}
		return nil, w, fmt.Errorf("%s is busy and asks to wait. Try again later", host)
	case code >= 500:
		return nil, 0, fmt.Errorf("%s has a problem right now (error %d). Try again later", host, code)
	default:
		return nil, never, fmt.Errorf("%s answered with error %d", host, code)
	}
}

var challenge = regexp.MustCompile(`(?i)<title>\s*(just a moment|attention required|verify you are human|checking your browser|security check|are you a robot|access denied)`)

// doc fetches a page. Some sites send the reader on from inside the page.
func (c *Client) doc(ctx context.Context, u *url.URL, from string) (*html.Node, *url.URL, error) {
	d, at, err := c.doc1(ctx, u, from)
	if err != nil {
		return nil, nil, err
	}
	if to := refresh(d, at); to != nil {
		if d2, at2, err := c.doc1(ctx, to, at.String()); err == nil {
			return d2, at2, nil
		}
	}
	return d, at, nil
}

var refreshTo = regexp.MustCompile(`(?i)^\s*[0-3]\s*;\s*url\s*=\s*['"]?([^'"]+)`)

func refresh(doc *html.Node, at *url.URL) (to *url.URL) {
	walk(doc, func(n *html.Node) bool {
		if n.Data == "meta" && strings.EqualFold(attr(n, "http-equiv"), "refresh") {
			if m := refreshTo.FindStringSubmatch(attr(n, "content")); m != nil {
				if u, err := at.Parse(strings.TrimSpace(m[1])); err == nil && u.String() != at.String() {
					to = u
				}
			}
		}
		return to == nil
	})
	return
}

func (c *Client) doc1(ctx context.Context, u *url.URL, from string) (*html.Node, *url.URL, error) {
	p, err := c.get(ctx, u, from, maxPage)
	if err != nil {
		return nil, nil, err
	}
	if p.Type != "" && !strings.Contains(p.Type, "html") && !strings.Contains(p.Type, "xml") {
		return nil, nil, errors.New("this link is a file, not the page of a novel. Download it in your browser and open it here")
	}
	r, err := charset.NewReader(bytes.NewReader(p.Body), p.Type)
	if err != nil {
		return nil, nil, err
	}
	d, err := html.Parse(r)
	if err != nil {
		return nil, nil, err
	}
	unhide(d)
	at := *p.URL
	at.Fragment = ""
	return d, &at, nil
}

// Image fetches a picture. The type is empty if it is not one.
func (c *Client) Image(ctx context.Context, link, from string) ([]byte, string, error) {
	u, err := url.Parse(link)
	if err != nil {
		return nil, "", err
	}
	p, err := c.get(ctx, u, from, maxImage)
	if err != nil {
		return nil, "", err
	}
	t := http.DetectContentType(p.Body)
	if _, ok := imageExt[t]; !ok {
		return nil, "", errors.New("not a picture")
	}
	return p.Body, t, nil
}

var imageExt = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp"}

/* ---------- what a site asks of apps ---------- */

type robot struct {
	re    *regexp.Regexp
	n     int
	allow bool
}

func robots(data []byte) ([]robot, time.Duration) {
	type group struct {
		rules []robot
		gap   time.Duration
	}
	groups := map[string]*group{}
	var cur []*group
	open := false // still naming agents
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		l, _, _ := strings.Cut(sc.Text(), "#")
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		k, v = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(k, "\ufeff"))), strings.TrimSpace(v)
		if k == "user-agent" {
			if !open {
				cur = nil
			}
			open = true
			v = strings.ToLower(v)
			if groups[v] == nil {
				groups[v] = &group{}
			}
			cur = append(cur, groups[v])
			continue
		}
		open = false
		switch k {
		case "allow", "disallow":
			if v == "" {
				continue
			}
			p := strings.ReplaceAll(regexp.QuoteMeta(strings.TrimSuffix(v, "$")), `\*`, ".*")
			if strings.HasSuffix(v, "$") {
				p += "$"
			}
			re, err := regexp.Compile("^" + p)
			if err != nil {
				continue
			}
			for _, g := range cur {
				g.rules = append(g.rules, robot{re, len(v), k == "allow"})
			}
		case "crawl-delay":
			if n, err := strconv.ParseFloat(v, 64); err == nil && n > 0 && n < 3600 {
				for _, g := range cur {
					g.gap = time.Duration(n * float64(time.Second))
				}
			}
		}
	}
	for _, name := range []string{"tezreader", "*"} {
		if g := groups[name]; g != nil {
			return g.rules, g.gap
		}
	}
	return nil, 0
}

func permitted(rules []robot, u *url.URL) bool {
	best, ok := -1, true
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	if u.RawQuery != "" {
		p += "?" + u.RawQuery
	}
	for _, r := range rules {
		if r.re.MatchString(p) && (r.n > best || r.n == best && r.allow) {
			best, ok = r.n, r.allow
		}
	}
	return ok
}
