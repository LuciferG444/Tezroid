package web

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/publicsuffix"
)

/* Many novel sites run on the same few programs, and some of those load their
   list of chapters after the page. What follows asks for it in the way the page
   itself does. It is only used where the plain page is not enough. */

func (c *Client) json(ctx context.Context, link, from string, v any) error {
	u, err := url.Parse(link)
	if err != nil {
		return err
	}
	p, err := c.get(ctx, u, from, maxPage)
	if err != nil {
		return err
	}
	return json.Unmarshal(p.Body, v)
}

func fragment(s string) string {
	d, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return s
	}
	return text(d, nil)
}

var (
	categoryPath = regexp.MustCompile(`/category/(?:[^/]+/)*?([^/]+?)(?:/page/\d+)?/?$`)
	labelPath    = regexp.MustCompile(`^/search/label/([^/]+)/?$`)
)

// feed reads the lists that two large blog services offer to apps: the posts of
// a WordPress category, and those of a Blogger label. It returns nil for others.
func (c *Client) feed(ctx context.Context, u *url.URL, seen func(int)) (*Novel, error) {
	if m := labelPath.FindStringSubmatch(u.Path); m != nil {
		return c.blogger(ctx, u, m[1], seen)
	}
	m := categoryPath.FindStringSubmatch(u.Path)
	if m == nil {
		return nil, nil
	}
	api := u.Scheme + "://" + u.Host + "/wp-json/wp/v2"
	if strings.HasSuffix(u.Host, ".wordpress.com") {
		api = "https://public-api.wordpress.com/wp/v2/sites/" + u.Host
	}
	var cat []struct {
		ID                int
		Name, Description string
	}
	if err := c.json(ctx, api+"/categories?slug="+url.QueryEscape(m[1])+"&_fields=id,name,description", "", &cat); err != nil || len(cat) == 0 {
		return nil, ctx.Err() // not WordPress, or closed to apps: the page may still do
	}
	n := &Novel{URL: u.String(), Title: fragment(cat[0].Name), About: fragment(cat[0].Description)}
	for page := 1; page < 200; page++ {
		var posts []struct {
			Link    string
			Title   struct{ Rendered string }
			Content struct{ Protected bool }
		}
		err := c.json(ctx, fmt.Sprintf("%s/posts?categories=%d&per_page=100&page=%d&orderby=date&order=asc&_fields=link,title,content.protected", api, cat[0].ID, page), "", &posts)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			if page == 1 {
				return nil, nil
			}
			var no *Refused
			if errors.As(err, &no) || strings.Contains(err.Error(), "error 400") { // past the last page
				break
			}
			return nil, err
		}
		for _, p := range posts {
			if !p.Content.Protected {
				n.Chapters = append(n.Chapters, Link{fragment(p.Title.Rendered), p.Link})
			}
		}
		if seen != nil {
			seen(len(n.Chapters))
		}
		if len(posts) < 100 {
			break
		}
	}
	if len(n.Chapters) == 0 {
		return nil, nil
	}
	return n, nil
}

func (c *Client) blogger(ctx context.Context, u *url.URL, label string, seen func(int)) (*Novel, error) {
	n := &Novel{URL: u.String(), Title: label}
	for from := 1; len(n.Chapters) < maxChapters; {
		var f struct {
			Feed struct {
				Entry []struct {
					Title struct {
						T string `json:"$t"`
					}
					Link []struct{ Rel, Href string }
				}
			}
		}
		if err := c.json(ctx, fmt.Sprintf("%s://%s/feeds/posts/summary/-/%s?alt=json&max-results=100&start-index=%d", u.Scheme, u.Host, url.PathEscape(label), from), "", &f); err != nil {
			if from == 1 {
				return nil, ctx.Err()
			}
			return nil, err
		}
		for _, e := range f.Feed.Entry {
			for _, l := range e.Link {
				if l.Rel == "alternate" {
					n.Chapters = append(n.Chapters, Link{squash(e.Title.T), l.Href})
				}
			}
		}
		if seen != nil {
			seen(len(n.Chapters))
		}
		if len(f.Feed.Entry) == 0 {
			break
		}
		from += len(f.Feed.Entry)
	}
	if len(n.Chapters) == 0 {
		return nil, nil
	}
	slices.Reverse(n.Chapters) // a feed starts with the newest
	inOrder(n.Chapters)
	return n, nil
}

// loaded asks for a list of chapters that the page fetches after it has opened.
func (c *Client) loaded(ctx context.Context, doc *html.Node, at0 *url.URL, seen func(int)) []Link {
	manga, novel := "", ""
	walk(doc, func(n *html.Node) bool {
		if n.Type == html.ElementNode {
			if attr(n, "id") == "manga-chapters-holder" {
				manga = cmp.Or(attr(n, "data-id"), "0")
			}
			if v := attr(n, "data-novel-id"); v != "" && novel == "" {
				novel = v
			}
		}
		return true
	})
	list := func(p *page, err error) []Link {
		if err != nil {
			return nil
		}
		d, err := html.Parse(bytes.NewReader(p.Body))
		if err != nil {
			return nil
		}
		l := chapters(d, at0, "").links
		inOrder(l)
		return l
	}
	at := func(ref string) *url.URL { u, _ := at0.Parse(ref); u.Fragment = ""; return u }
	if manga != "" {
		u := at(strings.TrimSuffix(at0.Path, "/") + "/ajax/chapters/")
		if l := list(c.send(ctx, u, at0.String(), maxPage, url.Values{})); len(l) > 0 {
			return l
		}
		return list(c.send(ctx, at("/wp-admin/admin-ajax.php"), at0.String(), maxPage, url.Values{"action": {"manga_get_chapters"}, "manga": {manga}}))
	}
	if novel == "" {
		return nil
	}
	id := url.QueryEscape(novel)
	for _, ref := range []string{"/ajax/chapter-archive?novelId=", "/ajax-chapter-option?novelId="} {
		if l := list(c.get(ctx, at(ref+id), at0.String(), maxPage)); len(l) > 0 {
			return l
		}
	}
	var all []Link
	for k, total := 1, 1; k <= total && k < 500; k++ {
		var v struct {
			HTML      string
			TotalPage int
		}
		if c.json(ctx, at(fmt.Sprintf("/ajax-chapter-list?novelId=%s&page=%d", id, k)).String(), at0.String(), &v) != nil {
			if k == 1 {
				return nil
			}
			break
		}
		total = v.TotalPage
		d, err := html.Parse(strings.NewReader(v.HTML))
		if err != nil {
			break
		}
		all = append(all, chapters(d, at0, "").links...)
		if seen != nil {
			seen(len(all))
		}
	}
	inOrder(all)
	return all
}

/* ---------- pages chosen from a box ---------- */

var rangeText = regexp.MustCompile(`(?i)^\W*(page\W*\d+|((chapters?|ch|c)\W*)?\d+\s*(-|–|~|to)\s*((chapters?|ch|c)\W*)?\d+)\W*$`)

// boxPages are the pages of a list that is moved through with a drop-down box.
func boxPages(doc *html.Node, page *url.URL) (out []*url.URL) {
	walk(doc, func(n *html.Node) bool {
		if n.Data != "select" || n.Type != html.ElementNode || len(out) > 0 {
			return len(out) == 0
		}
		var l []*url.URL
		all := 0
		walk(n, func(o *html.Node) bool {
			if o.Data == "option" && o.Type == html.ElementNode {
				all++
				v := strings.TrimSpace(attr(o, "value"))
				if v == "" || !rangeText.MatchString(text(o, nil)) {
					return false
				}
				var u *url.URL
				if _, err := strconv.Atoi(v); err == nil {
					x := *page
					q := x.Query()
					q.Set("page", v)
					x.RawQuery = q.Encode()
					u = &x
				} else {
					u = link(page, v)
				}
				if u != nil {
					l = append(l, u)
				}
			}
			return true
		})
		if len(l) > 1 && len(l) == all {
			out = l
		}
		return false
	})
	return
}

/* ---------- lists in volumes, and on other sites ---------- */

var volumeText = regexp.MustCompile(`(?i)^\W*((volume|vol|book|arc|tome|part|season)\.?\s*[\divxlc]+\b.{0,80}|第\s*[\d零〇一二三四五六七八九十百]+\s*[卷部].*|(chapters?|ch\.?)\s*\d+\s*(-|–|~|to)\s*(chapters?|ch\.?)?\s*\d+)\W*$`)

// volumes finds links that lead to the lists of one volume each.
func volumes(doc *html.Node, page *url.URL) (out []*url.URL) {
	seen := map[string]bool{}
	for _, a := range anchors(doc, page) {
		if a.node.Data == "a" && !a.menu && a.url.Path != page.Path && volumeText.MatchString(a.text) && !seen[a.url.String()] {
			seen[a.url.String()] = true
			out = append(out, a.url)
		}
	}
	return
}

// Each name under these is a site of someone else.
var shared = map[string]bool{"wordpress.com": true, "blogspot.com": true, "tumblr.com": true, "fandom.com": true, "weebly.com": true, "wixsite.com": true, "substack.com": true}

func sameOwner(a, b string) bool {
	x, err1 := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(a))
	y, err2 := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(b))
	return err1 == nil && err2 == nil && x == y && !shared[x]
}

// elsewhere is a list whose chapters stand on other sites, as on pages of
// translators who moved.
func elsewhere(doc *html.Node, page *url.URL) (out []Link) {
	seen := map[string]bool{}
	b := base(doc, page)
	walk(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode || n.Data != "a" {
			return n.Data != "nav" && n.Data != "header" && n.Data != "footer" && n.Data != "aside"
		}
		u, err := b.Parse(strings.TrimSpace(attr(n, "href")))
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || bare(u.Host) == bare(page.Host) {
			return false
		}
		u.Fragment = ""
		if t := label(n); chapterText.MatchString(t) && !seen[u.String()] {
			seen[u.String()] = true
			out = append(out, Link{t, u.String()})
		}
		return false
	})
	if len(out) < 3 {
		return nil
	}
	inOrder(out)
	return
}

/* ---------- addresses that count ---------- */

var lastNumber = regexp.MustCompile(`^(.*?(?:chapter|chap|episode|ch|ep|c)?[-_/]?)(\d+)(/|\.html?|\.php)?$`)

// counted reads an address in which only the number of the chapter differs.
func counted(l Link) (before, after string, n int, ok bool) {
	u, err := url.Parse(l.URL)
	if err != nil || u.RawQuery != "" || u.Fragment != "" {
		return
	}
	m := lastNumber.FindStringSubmatch(l.URL)
	if m == nil {
		return
	}
	n, err = strconv.Atoi(m[2])
	if err != nil || m[2] != strconv.Itoa(n) {
		return
	}
	if f, has := num(Link{Title: l.Title}); has && l.Title != "" && f != float64(n) {
		return
	}
	return m[1], m[3], n, true
}

// Count is the address of another chapter, where addresses count up. next is
// the chapter after l, and shows that they do.
func Count(l Link, next string, to int) string {
	a, b, n, ok := counted(l)
	if !ok || next != a+strconv.Itoa(n+1)+b {
		return ""
	}
	return a + strconv.Itoa(to) + b
}

// fill completes a list that shows only some chapters, such as the first and the
// newest ones, when their addresses count up. Two of the missing pages are
// opened first to see that they are what they should be.
func (c *Client) fill(ctx context.Context, list []Link, from string) []Link {
	type key struct{ a, b string }
	have := map[key]map[int]Link{}
	var top key
	for _, l := range list {
		if a, b, n, ok := counted(l); ok {
			k := key{a, b}
			if have[k] == nil {
				have[k] = map[int]Link{}
			}
			have[k][n] = l
			if len(have[k]) > len(have[top]) {
				top = k
			}
		}
	}
	l := have[top]
	if len(l) < 2 || len(l)*10 < len(list)*8 {
		return list
	}
	last := 0
	for n := range l {
		last = max(last, n)
	}
	var gone []int
	for n := 1; n <= last && last <= maxChapters; n++ {
		if _, ok := l[n]; !ok {
			gone = append(gone, n)
		}
	}
	if len(gone) < 4 {
		return list // a site can leave out a number
	}
	at := func(n int) string { return top.a + strconv.Itoa(n) + top.b }
	for _, n := range []int{gone[0], gone[len(gone)/2]} {
		u, err := url.Parse(at(n))
		if err != nil {
			return list
		}
		d, real, err := c.doc(ctx, u, from)
		if err != nil || real.Path != u.Path {
			return list
		}
		if f, ok := num(Link{Title: heading(d)}); !ok || f != float64(n) || extract(d, real).size < 200 {
			return list
		}
	}
	out := make([]Link, 0, last)
	for n := 1; n <= last; n++ {
		x, ok := l[n]
		if !ok {
			x = Link{fmt.Sprintf("Chapter %d", n), at(n)}
		}
		out = append(out, x)
	}
	return out
}

/* ---------- what a page hides, and what it holds as data ---------- */

var (
	hideRule  = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	hideStyle = regexp.MustCompile(`(?i)display\s*:\s*none|speak\s*:\s*never`)
	oneClass  = regexp.MustCompile(`^(?:p|span|div)?\.([\w-]+)$`)
)

// unhide takes out lines that a page's own styles hide from readers.
func unhide(doc *html.Node) {
	hidden := map[string]bool{}
	walk(doc, func(n *html.Node) bool {
		if n.Data == "style" && n.Type == html.ElementNode && n.FirstChild != nil && !strings.Contains(attr(n, "media"), "print") {
			css := n.FirstChild.Data
			if i := strings.Index(css, "@media"); i >= 0 {
				css = css[:i]
			}
			for _, m := range hideRule.FindAllStringSubmatch(css, -1) {
				if hideStyle.MatchString(m[2]) {
					for _, s := range strings.Split(m[1], ",") {
						if k := oneClass.FindStringSubmatch(strings.TrimSpace(s)); k != nil && !strings.Contains(k[1], "spoiler") {
							hidden[k[1]] = true
						}
					}
				}
			}
			return false
		}
		return true
	})
	if len(hidden) == 0 {
		return
	}
	var out []*html.Node
	walk(doc, func(n *html.Node) bool {
		if n.Type == html.ElementNode && (n.Data == "p" || n.Data == "span" || n.Data == "div") {
			for _, k := range strings.Fields(attr(n, "class")) {
				// A whole chapter can be hidden until its script has run.
				if hidden[k] && len(text(n, nil)) < 600 {
					out = append(out, n)
					return false
				}
			}
		}
		return true
	})
	for _, n := range out {
		n.Parent.RemoveChild(n)
	}
}

var (
	pushed   = regexp.MustCompile(`self\.__next_f\.push\((\[[\s\S]*\])\)`)
	textRow  = regexp.MustCompile(`(?:^|\n)[0-9a-f]+:T([0-9a-f]+),`)
	notStory = regexp.MustCompile(`(?i)description|synopsis|summary|comment|review|about|css|style|script`)
)

// stored finds the text of a chapter in the data that some pages carry for
// their scripts, when the page itself shows none.
func stored(doc *html.Node) *html.Node {
	best, size := "", 0
	try := func(s string) {
		if len(s) < 400 || strings.Count(s, "<p") < 3 && strings.Count(s, "<br") < 3 && strings.Count(s, "\n") < 3 {
			return
		}
		t := s
		if strings.Contains(s, "<") {
			t = fragment(s)
		}
		if n := len([]rune(t)); n > size && strings.Count(t, " ")*3 < n && !strings.Contains(t, "function(") && !strings.Contains(t, `{"`) {
			best, size = s, n
		}
	}
	var dig func(v any)
	dig = func(v any) {
		switch v := v.(type) {
		case string:
			try(v)
		case []any:
			for _, x := range v {
				dig(x)
			}
		case map[string]any:
			for k, x := range v {
				if !notStory.MatchString(k) {
					dig(x)
				}
			}
		}
	}
	var flight strings.Builder
	walk(doc, func(n *html.Node) bool {
		if n.Data != "script" || n.Type != html.ElementNode {
			return true
		}
		if n.FirstChild == nil {
			return false
		}
		s := n.FirstChild.Data
		var v any
		if strings.Contains(attr(n, "type"), "json") {
			if json.Unmarshal([]byte(s), &v) == nil {
				dig(v)
			}
		} else if m := pushed.FindStringSubmatch(s); m != nil {
			var row []any
			if json.Unmarshal([]byte(m[1]), &row) == nil && len(row) > 1 {
				t, _ := row[1].(string)
				flight.WriteString(t)
			}
		}
		return false
	})
	f := flight.String()
	for _, m := range textRow.FindAllStringSubmatchIndex(f, -1) {
		if n, err := strconv.ParseInt(f[m[2]:m[3]], 16, 32); err == nil && m[1]+int(n) <= len(f) {
			try(f[m[1] : m[1]+int(n)])
		}
	}
	if size < 300 {
		return nil
	}
	if !strings.Contains(best, "<p") && !strings.Contains(best, "<br") {
		best = strings.ReplaceAll(html.EscapeString(best), "\n", "<br>")
	}
	d, err := html.Parse(strings.NewReader("<div>" + best + "</div>"))
	if err != nil {
		return nil
	}
	return d
}

/* ---------- forum threads ---------- */

var postMark = regexp.MustCompile(`^post-(\d+)$`)

// post is the one message of a thread that a link points to.
func post(doc *html.Node, mark string) (out *html.Node) {
	walk(doc, func(n *html.Node) bool {
		if out == nil && n.Type == html.ElementNode && (attr(n, "data-content") == mark || attr(n, "id") == "js-"+mark) {
			walk(n, func(x *html.Node) bool {
				if out == nil && x.Type == html.ElementNode && strings.Contains(" "+attr(x, "class")+" ", " bbWrapper ") {
					out = x
				}
				return out == nil
			})
		}
		return out == nil
	})
	return
}
