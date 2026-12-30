package web

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Link is one chapter in a site's list.
type Link struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Novel is what a novel's page says about it.
type Novel struct {
	URL, Title, Author, About, Cover string
	Lang                             string
	// Walk is set when the site shows no full list. Chapters then holds only the
	// first one, and each chapter leads to the next.
	Walk     bool
	Chapters []Link
}

const maxChapters = 20000

var (
	chapterText = regexp.MustCompile(`(?i)^\W*((vol(ume|\.)?|book|arc|part|season)\s*[\divxlc]+\W+.{0,40}?)?(chapter|chap|ch|episode|ep|part|section|interlude|prologue|epilogue|side story|extra|afterword)\b|^\W*(\[?\d{1,5}\]?)([\s.:)\-–—]|$)|第\s*[\d零〇一二三四五六七八九十百千万两]+\s*[章回节節卷話话部]|제?\s*\d+\s*[화장]|अध्याय|глава`)
	chapterURL  = regexp.MustCompile(`(?i)(chapter|chap|episode|/ep|/ch|/c)[-_/]?\d+`)
	number      = regexp.MustCompile(`\d+(\.\d+)?`)
	indexText   = regexp.MustCompile(`(?i)^\W*(table of contents|contents|toc|(chapter |fiction |novel |story )?index|all chapters|chapter list|list of chapters|(view|show|see|browse) (all|full)( chapters| list)?|full list|full.page index|threadmarks|(list of |all )?(\d+ )?chapters( \(?\d+\)?)?|back to (the )?(novel|book|story|fiction)|目录|目錄|目次|章节目录|全部章节)\W*$`)
	firstText   = regexp.MustCompile(`(?i)^\W*((start|begin) reading|read (now|first|novel|online|from the (start|beginning))|(read )?(the )?first( chapter)?|read (the )?(chapter|ch\.?) ?1|chapter 1|ch\. ?1|开始阅读|第一章)\W*$`)
	nextText    = regexp.MustCompile(`(?i)^[\s<«‹→>»›\[(]*(next( (chapter|part|episode|chap|ch|post|page))?|下一[章页頁话話回]|次へ|次の話|次話|다음\s?화?|अगला( अध्याय)?|следующая( глава)?)[\s>»›→\])\.:]*$`)
	nextList    = regexp.MustCompile(`(?i)^\W*(next( page)?|older( posts)?|下一页|下一頁|次へ|次のページ)\W*$|^\s*[>›»]\s*$`)
	small       = regexp.MustCompile(`(?i)\b(date|time|ago|views?|badge|new|count|released?)\b`)
	junkClass   = regexp.MustCompile(`(?i)\b(comments?|respond|share|sharing|sharedaddy|social|adverts?|ads?|adsbygoogle|related|recommend\w*|sidebar|breadcrumbs?|pagination|pager|widget|popup|modal|cookie|rating|tags?|jp-relatedposts|wp-block-buttons|post-navigation|nav-links|author-box|disqus\w*)\b`)
)

func attr(n *html.Node, k string) string {
	for _, a := range n.Attr {
		if a.Key == k {
			return a.Val
		}
	}
	return ""
}

func names(n *html.Node) string { return attr(n, "class") + " " + attr(n, "id") }

func walk(n *html.Node, f func(*html.Node) bool) {
	if !f(n) {
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, f)
	}
}

func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

func unseen(n *html.Node) bool {
	switch n.Data {
	case "script", "style", "noscript", "template", "iframe", "svg", "button", "select", "input", "textarea":
		return n.Type == html.ElementNode
	}
	for _, a := range n.Attr {
		if a.Key == "hidden" || a.Key == "style" && strings.Contains(strings.ReplaceAll(strings.ToLower(a.Val), " ", ""), "display:none") {
			return true
		}
	}
	return false
}

func text(n *html.Node, skip func(*html.Node) bool) string {
	var b strings.Builder
	walk(n, func(x *html.Node) bool {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		}
		if x.Type != html.ElementNode {
			return true
		}
		if unseen(x) || skip != nil && x != n && skip(x) {
			return false
		}
		if block[x.Data] || x.Data == "br" {
			b.WriteByte(' ')
		}
		return true
	})
	return squash(b.String())
}

func label(a *html.Node) string {
	t := text(a, func(x *html.Node) bool { return x.Data == "time" || small.MatchString(attr(x, "class")) })
	if t == "" {
		t = squash(attr(a, "title"))
	}
	return t
}

func bare(h string) string { return strings.TrimPrefix(strings.ToLower(h), "www.") }

var chapterMark = regexp.MustCompile(`^post-\d+$`)

// link resolves an address on the same site.
func link(base *url.URL, href string) *url.URL {
	href = strings.TrimSpace(href)
	if href == "" || href[0] == '#' || strings.HasPrefix(strings.ToLower(href), "javascript:") {
		return nil
	}
	u, err := base.Parse(href)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || bare(u.Host) != bare(base.Host) && !sameOwner(u.Hostname(), base.Hostname()) {
		return nil
	}
	if !chapterMark.MatchString(u.Fragment) { // in a thread, chapters share a page
		u.Fragment = ""
	}
	return u
}

type anchor struct {
	node *html.Node
	url  *url.URL
	text string
	rel  string
	menu bool // in the site's own menus
}

// base is where links on a page start from.
func base(doc *html.Node, u *url.URL) *url.URL {
	walk(doc, func(n *html.Node) bool {
		if n.Data == "base" && attr(n, "href") != "" {
			if b, err := u.Parse(attr(n, "href")); err == nil {
				u = b
			}
			return false
		}
		return n.Data != "body"
	})
	return u
}

func anchors(doc *html.Node, u *url.URL) (out []anchor) {
	b := base(doc, u)
	var rec func(n *html.Node, menu bool)
	rec = func(n *html.Node, menu bool) {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "style", "noscript", "template":
				return
			case "nav", "header", "footer", "aside":
				menu = true
			case "option": // a box to jump to a chapter
				if v := attr(n, "value"); strings.Contains(v, "/") {
					if x := link(b, v); x != nil {
						out = append(out, anchor{n, x, label(n), "", menu})
					}
				}
			case "a", "link":
				rel := " " + strings.ToLower(attr(n, "rel")) + " "
				if n.Data == "link" && !strings.Contains(rel, " next ") {
					return
				}
				if x := link(b, attr(n, "href")); x != nil {
					out = append(out, anchor{n, x, label(n), rel, menu})
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			rec(c, menu)
		}
	}
	rec(doc, false)
	return
}

var stateClass = regexp.MustCompile(`\d|^(active|odd|even|first|last|visited|read|unread|new|free|locked|current|clearfix|row|col)$`)

var postClass = regexp.MustCompile(`(^|\s)(entry-content|post-content|post-body|post_content|userstuff)(\s|$)`)

// place names the list an anchor stands in, so that rows of one list agree.
func place(a *html.Node) string {
	for p := a.Parent; p != nil; p = p.Parent {
		// In a post, the list can be spread over many boxes.
		if postClass.MatchString(names(p)) && p.Data != "body" {
			return "post"
		}
	}
	var b strings.Builder
	n := 0
	for p := a.Parent; p != nil && n < 4; p = p.Parent {
		switch p.Data {
		case "ul", "ol", "table", "div", "section", "article", "main", "dl", "select":
			b.WriteString(p.Data)
			for _, c := range strings.Fields(attr(p, "class")) {
				if !stateClass.MatchString(strings.ToLower(c)) {
					b.WriteString("." + c)
				}
			}
			b.WriteByte('<')
			n++
		}
	}
	return b.String()
}

// shape is an address with the parts that differ from chapter to chapter left out.
func shape(u *url.URL) string {
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i, s := range p {
		if strings.ContainsAny(s, "0123456789") {
			p[i] = "#"
		} else if i == len(p)-1 {
			p[i] = "*"
		}
	}
	return strings.Join(p, "/")
}

func isChapter(a anchor) bool {
	return chapterText.MatchString(a.text) || chapterURL.MatchString(a.url.Path)
}

var lockClass = regexp.MustCompile(`(?i)(^|\s)(\S*[-_])?(locked|premium(-block)?|_password|_future|lock|coins?)(\s|$)`)

// barred reports whether a list marks a chapter as locked.
func barred(a *html.Node) (yes bool) {
	row := a
	for p, i := a.Parent, 0; p != nil && i < 3; p, i = p.Parent, i+1 {
		if p.Data == "li" || p.Data == "tr" {
			row = p
			break
		}
	}
	walk(row, func(n *html.Node) bool {
		if n.Type == html.TextNode {
			yes = yes || strings.Contains(n.Data, "🔒")
		} else if n.Type == html.ElementNode && lockClass.MatchString(attr(n, "class")) && !strings.Contains(attr(n, "class"), "unlock") {
			yes = true
		}
		return !yes
	})
	return
}

type group struct {
	place string
	links []Link
	score int
}

// chapters finds the list of chapters on a page. prefer is the place of the
// list on an earlier page of the same list.
func chapters(doc *html.Node, page *url.URL, prefer string) group {
	by := map[string][]anchor{}
	var order []string
	for _, a := range anchors(doc, page) {
		if a.node.Data == "link" || barred(a.node) || a.url.Path == page.Path && a.url.Fragment == "" && (a.url.RawQuery == page.RawQuery || !number.MatchString(a.url.RawQuery) || a.url.Query().Has("share")) || a.text == "" && !isChapter(a) || indexText.MatchString(a.text) || nextText.MatchString(a.text) || nextList.MatchString(a.text) || firstText.MatchString(a.text) && !number.MatchString(a.text) {
			continue
		}
		if a.menu && !isChapter(a) {
			continue
		}
		p := place(a.node)
		if by[p] == nil {
			order = append(order, p)
		}
		by[p] = append(by[p], a)
	}
	var best group
	for _, p := range order {
		l := by[p]
		shapes, top := map[string]int{}, ""
		for _, a := range l {
			s := shape(a.url)
			if shapes[s]++; shapes[s] > shapes[top] {
				top = s
			}
		}
		like := 0
		at := map[string]int{}
		var links []Link
		for _, a := range l {
			ch := isChapter(a)
			if !ch && shape(a.url) != top {
				continue
			}
			u := a.url.String()
			if i, ok := at[u]; ok { // a second link in the same row, such as its date
				if t := links[i].Title; t == "" || !chapterText.MatchString(t) && chapterText.MatchString(a.text) {
					links[i].Title = a.text
				}
				continue
			}
			at[u] = len(links)
			links = append(links, Link{a.text, u})
			if ch {
				like++
			}
		}
		n := len(links)
		// Links that do not read like chapters count only when nearly all of
		// them go to the same kind of address, and never for a few.
		if like*2 < n && (n < 4 || shapes[top]*10 < len(l)*7) {
			continue
		}
		g := group{p, links, n + 3*like}
		if prefer != "" && p == prefer {
			return g
		}
		if g.score > best.score {
			best = g
		}
	}
	return best
}

func num(l Link) (float64, bool) {
	s := l.Title
	if m := chapterNo.FindStringSubmatch(s); m != nil {
		s = m[2]
	}
	m := number.FindString(s)
	if m == "" {
		all := number.FindAllString(l.URL, -1)
		if len(all) == 0 {
			return 0, false
		}
		m = all[len(all)-1]
	}
	f, err := strconv.ParseFloat(m, 64)
	return f, err == nil
}

var chapterNo = regexp.MustCompile(`(?i)(chapter|chap|ch|episode|ep)\W*(\d+)`)

// inOrder turns a list around when the newest chapter is at the top.
func inOrder(l []Link) {
	up, down := 0, 0
	last, have := 0.0, false
	for _, x := range l {
		n, ok := num(x)
		if !ok {
			continue
		}
		if have && n > last {
			up++
		} else if have && n < last {
			down++
		}
		last, have = n, true
	}
	if down > up {
		slices.Reverse(l)
	}
}

func isPager(n *html.Node) bool {
	for i := 0; n != nil && i < 5; i++ {
		if c := strings.ToLower(names(n)); strings.Contains(c, "pag") || strings.Contains(c, "nav") || n.Data == "nav" {
			return true
		}
		n = n.Parent
	}
	return false
}

// morePages finds the next page of a long list of chapters.
func morePages(doc *html.Node, page *url.URL, n int, known map[string]bool) *url.URL {
	want := strconv.Itoa(n + 1)
	var byNumber *url.URL
	for _, a := range anchors(doc, page) {
		if known[a.url.String()] || a.url.String() == page.String() || chapterText.MatchString(a.text) && a.text != want {
			continue
		}
		if strings.Contains(a.rel, " next ") || nextList.MatchString(a.text) || nextList.MatchString(attr(a.node, "aria-label")) || a.text == "" && strings.Contains(strings.ToLower(names(a.node)), "next") {
			if !chapterURL.MatchString(a.url.Path) || shape(a.url) == shape(page) {
				return a.url
			}
		}
		if byNumber == nil && a.text == want && a.node.Data == "a" && isPager(a.node) {
			byNumber = a.url
		}
	}
	return byNumber
}

// gather reads the whole list, over as many pages as it has.
func (c *Client) gather(ctx context.Context, doc *html.Node, u *url.URL, seen func(int)) ([]Link, error) {
	g := chapters(doc, u, "")
	all, known := g.links, map[string]bool{}
	for _, l := range all {
		known[l.URL] = true
	}
	been := map[string]bool{u.String(): true}
	if len(all) == 0 {
		return nil, nil
	}
	for n := 1; n < 400 && len(all) < maxChapters; n++ {
		next := morePages(doc, u, n, known)
		if next == nil || been[next.String()] {
			break
		}
		been[next.String()] = true
		if seen != nil {
			seen(len(all))
		}
		d, at, err := c.doc(ctx, next, u.String())
		if err != nil {
			return nil, err
		}
		more := chapters(d, at, g.place)
		added := false
		for _, l := range more.links {
			if !known[l.URL] {
				known[l.URL], added = true, true
				all = append(all, l)
			}
		}
		if !added {
			break
		}
		doc, u = d, at
	}
	if len(been) == 1 {
		for k, next := range boxPages(doc, u) {
			if been[next.String()] || len(all) >= maxChapters {
				continue
			}
			been[next.String()] = true
			d, at, err := c.doc(ctx, next, u.String())
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if err != nil && k == 0 {
				continue // this first page, under another address
			}
			if err != nil {
				break
			}
			for _, l := range chapters(d, at, g.place).links {
				if !known[l.URL] {
					known[l.URL] = true
					all = append(all, l)
				}
			}
			if seen != nil {
				seen(len(all))
			}
		}
	}
	inOrder(all)
	return all, nil
}

func find(l []anchor, re *regexp.Regexp) *url.URL {
	for _, a := range l {
		if re.MatchString(a.text) {
			return a.url
		}
	}
	return nil
}

// parent is the page above a chapter in the site's addresses, if the chapter
// links to it.
func parent(as []anchor, at *url.URL) (best *url.URL) {
	for _, a := range as {
		p := strings.TrimSuffix(a.url.Path, "/")
		if strings.Count(p, "/") >= 1 && strings.HasPrefix(at.Path, p+"/") && a.url.RawQuery == "" && (best == nil || len(p) > len(best.Path)) {
			best = a.url
		}
	}
	return
}

// Look reads the page of a novel. seen hears how many chapters were found.
func (c *Client) Look(ctx context.Context, link string, seen func(int)) (*Novel, error) {
	u, err := c.Parse(link)
	if err != nil {
		return nil, err
	}
	if n, err := c.feed(ctx, u, seen); n != nil || err != nil {
		return n, err
	}
	doc, at, err := c.doc(ctx, u, "")
	if err != nil {
		return nil, err
	}
	as := anchors(doc, at)
	body, next := extract(doc, at), nextOf(doc, at)
	inChapter := body.size > 400 && chapterText.MatchString(heading(doc)) || body.size > 1500 && next != nil
	list, err := c.gather(ctx, doc, at, seen)
	if err != nil {
		return nil, err
	}
	if inChapter && next != nil && !hasLink(list, next) && !hasLink(list, at) {
		list = nil // links to something else
	}
	home, homeURL := doc, at
	better := func(l []Link) bool { return len(l) > len(list) }
	if l := c.loaded(ctx, doc, at, seen); better(l) {
		list, inChapter = l, false
	}
	// A link to a chapter, or a page that shows only the latest ones: the full
	// list is often one click away.
	tried := map[string]bool{at.String(): true}
	var ways []*url.URL
	for _, a := range as {
		if indexText.MatchString(a.text) || a.node.Data == "a" && strings.HasPrefix(a.url.Path, strings.TrimSuffix(at.Path, "/")+"/") && regexp.MustCompile(`/(chapters|toc|threadmarks|contents)/?$`).MatchString(a.url.Path) {
			ways = append(ways, a.url)
		}
	}
	if inChapter {
		if p := parent(as, at); p != nil {
			ways = append(ways, p)
		}
	}
	for _, i := range ways {
		if tried[i.String()] || len(tried) > 3 || !inChapter && len(list) >= 60 {
			continue
		}
		tried[i.String()] = true
		d, a, err := c.doc(ctx, i, at.String())
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			continue
		}
		l, err := c.gather(ctx, d, a, seen)
		if err != nil {
			return nil, err
		}
		if more := c.loaded(ctx, d, a, seen); len(more) > len(l) {
			l = more
		}
		if inChapter && len(l) < 3 && !hasLink(l, at) {
			continue
		}
		if better(l) || inChapter && len(l) > 0 {
			list = l
			if inChapter {
				home, homeURL, as = d, a, anchors(d, a)
				inChapter = false
			}
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if !inChapter && len(list) < 3 { // one list for each volume
		if vs := volumes(home, homeURL); len(vs) > 1 && len(vs) <= 100 {
			var all []Link
			for _, v := range vs {
				d, a, err := c.doc(ctx, v, homeURL.String())
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				if err != nil {
					all = nil // with a hole in it, the order would be wrong
					break
				}
				l, err := c.gather(ctx, d, a, seen)
				if err != nil {
					return nil, err
				}
				for _, x := range l {
					if !slices.ContainsFunc(all, func(o Link) bool { return o.URL == x.URL }) {
						all = append(all, x)
					}
				}
			}
			if better(all) {
				list = all
			}
		}
	}
	if !inChapter && len(list) < 3 {
		if l := elsewhere(home, homeURL); better(l) {
			list = l
		}
	}
	n := about(home, homeURL)
	n.URL = u.String()
	if inChapter {
		n.Walk, n.Chapters = true, []Link{{heading(doc), at.String()}}
		return n, nil
	}
	n.URL = homeURL.String()
	// Many pages list only some chapters, and have a button for the first.
	first := find(as, firstText)
	all := list
	if first != nil && !hasLink(list, first) {
		all = append([]Link{{"", first.String()}}, list...)
	}
	if full := c.fill(ctx, all, n.URL); len(full) > len(all) {
		n.Chapters = full
		return n, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(all) > len(list) {
		n.Walk, n.Chapters = true, all[:1]
		return n, nil
	}
	if len(list) == 0 {
		if body.size > 1500 { // the whole story stands on this page
			n.Walk, n.Chapters = true, []Link{{heading(doc), at.String()}}
			return n, nil
		}
		return nil, errors.New("no list of chapters was found on this page. Open the page that lists the chapters, or the first chapter, and copy that link")
	}
	n.Chapters = list
	return n, nil
}

func hasLink(l []Link, u *url.URL) bool {
	s := strings.TrimSuffix(u.String(), "/")
	return slices.ContainsFunc(l, func(x Link) bool { return strings.TrimSuffix(x.URL, "/") == s })
}

// Earlier reports whether a chapter stands before one that is known already.
func Earlier(list, known []Link, l Link) bool {
	seen := false
	for _, x := range list {
		if x.URL == l.URL {
			seen = true
		} else if seen && slices.ContainsFunc(known, func(k Link) bool { return k.URL == x.URL }) {
			return true
		}
	}
	return false
}

// After returns the chapters that a list has behind the ones already known.
func After(list, known []Link) ([]Link, bool) {
	have, title := map[string]bool{}, ""
	for _, k := range known {
		have[k.URL] = true
	}
	if len(known) == 0 {
		return list, true
	}
	title = strings.ToLower(squash(known[len(known)-1].Title))
	at, byTitle := -1, -1
	for i, l := range list {
		if have[l.URL] {
			at = i
		}
		if title != "" && strings.ToLower(squash(l.Title)) == title {
			byTitle = i
		}
	}
	if at < 0 { // the site changed its addresses
		if at = byTitle; at < 0 {
			return nil, false
		}
	}
	var out []Link
	for _, l := range list[at+1:] {
		if !have[l.URL] {
			out = append(out, l)
		}
	}
	return out, true
}

/* ---------- title, author, summary, cover ---------- */

func about(doc *html.Node, u *url.URL) *Novel {
	n := &Novel{}
	meta := map[string]string{}
	var h1, titleTag, prop, author, sum string
	b := base(doc, u)
	pic := ""
	walk(doc, func(x *html.Node) bool {
		if x.Type != html.ElementNode {
			return true
		}
		if unseen(x) && x.Data != "noscript" {
			return false
		}
		cls := strings.ToLower(names(x))
		switch x.Data {
		case "html":
			n.Lang, _, _ = strings.Cut(strings.ToLower(attr(x, "lang")), "-")
		case "meta":
			k := strings.ToLower(attr(x, "property") + attr(x, "name"))
			if v := squash(attr(x, "content")); v != "" && meta[k] == "" {
				meta[k] = v
			}
		case "title":
			if titleTag == "" {
				titleTag = text(x, nil)
			}
		case "h1":
			if h1 == "" {
				h1 = text(x, nil)
			}
		case "img":
			if pic == "" && (strings.Contains(cls, "cover") || strings.Contains(attr(x, "itemprop"), "image") || x.Parent != nil && strings.Contains(strings.ToLower(names(x.Parent)+names2(x.Parent.Parent)), "cover")) {
				pic = source(x)
			}
		}
		switch attr(x, "itemprop") {
		case "name":
			if x.Data[0] == 'h' && prop == "" {
				prop = text(x, nil)
			}
		case "author":
			if author == "" {
				author = text(x, nil)
			}
		case "description":
			if sum == "" {
				sum = lines(x)
			}
		}
		if author == "" && x.Data == "a" && (strings.Contains(attr(x, "rel"), "author") || authorURL.MatchString(attr(x, "href"))) {
			author = text(x, nil)
		}
		if sum == "" && sumClass.MatchString(cls) && x.Data != "body" {
			if s := lines(x); len(s) > 80 && len(s) < 12000 {
				sum = s
			}
		}
		return true
	})
	pick := func(l ...string) string {
		for _, s := range l {
			if s = squash(s); s != "" {
				return s
			}
		}
		return ""
	}
	n.Title = pick(meta["og:novel:book_name"], prop, h1, cleanTitle(meta["og:title"], meta["og:site_name"]), cleanTitle(titleTag, meta["og:site_name"]), u.Hostname())
	if len([]rune(n.Title)) > 200 {
		n.Title = string([]rune(n.Title)[:200])
	}
	n.Author = pick(meta["og:novel:author"], author, meta["books:author"], meta["book:author"], meta["author"])
	n.Author = strings.TrimSpace(byline.ReplaceAllString(n.Author, ""))
	if len([]rune(n.Author)) > 80 || strings.Contains(n.Author, "://") {
		n.Author = ""
	}
	n.About = sum
	if n.About == "" {
		n.About = pick(meta["og:description"], meta["description"])
	}
	if pic == "" {
		pic = pick(meta["og:image"], meta["twitter:image"])
	}
	if p, err := b.Parse(pic); pic != "" && err == nil {
		n.Cover = p.String()
	}
	return n
}

var (
	authorURL = regexp.MustCompile(`(?i)/(author|profile|user|users)s?/`)
	sumClass  = regexp.MustCompile(`(?i)\b(description|desc-text|synopsis|summary|summary__content|novel_ex|intro|blurb)\b`)
	byline    = regexp.MustCompile(`(?i)^(by|author|作者|作)\s*[:：]?\s*`)
)

func names2(n *html.Node) string {
	if n == nil {
		return ""
	}
	return names(n)
}

func cleanTitle(s, site string) string {
	if site != "" {
		s = strings.TrimSuffix(s, site)
	}
	for _, sep := range []string{" | ", " – ", " — ", " - ", " :: "} {
		if a, _, ok := strings.Cut(s, sep); ok && len(a) > 1 {
			s = a
		}
	}
	return strings.Trim(squash(s), " |-–—:")
}

func source(img *html.Node) string {
	for _, k := range []string{"data-src", "data-lazy-src", "data-original", "src"} {
		if v := strings.TrimSpace(attr(img, k)); v != "" && !strings.HasPrefix(v, "data:") {
			return v
		}
	}
	return ""
}

// lines is the text of a node, one paragraph a line.
func lines(n *html.Node) string {
	var b strings.Builder
	walk(n, func(x *html.Node) bool {
		if x.Type == html.TextNode {
			b.WriteString(strings.Join(strings.FieldsFunc(x.Data, func(r rune) bool { return r == '\n' || r == '\r' || r == '\t' }), " "))
			return true
		}
		if unseen(x) {
			return false
		}
		if block[x.Data] || x.Data == "br" {
			b.WriteByte('\n')
		}
		return true
	})
	var out []string
	for _, l := range strings.Split(b.String(), "\n") {
		if l = squash(l); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func heading(doc *html.Node) string {
	var first, like, tag string
	walk(doc, func(x *html.Node) bool {
		if x.Type == html.ElementNode {
			if unseen(x) {
				return false
			}
			switch x.Data {
			case "title":
				if tag == "" {
					tag = text(x, nil)
				}
			case "h1", "h2", "h3":
				t := text(x, nil)
				if t == "" || len([]rune(t)) > 200 {
					break
				}
				if like == "" && chapterText.MatchString(t) {
					like = t
				}
				if first == "" && x.Data != "h3" {
					first = t
				}
			}
		}
		return true
	})
	if like != "" {
		return like
	}
	for _, p := range regexp.MustCompile(` [|–—-] | :: `).Split(tag, -1) {
		if chapterText.MatchString(p) {
			return squash(p)
		}
	}
	if first != "" {
		return first
	}
	return cleanTitle(tag, "")
}

func nextOf(doc *html.Node, u *url.URL) *url.URL {
	var byRel, byText *url.URL
	for _, a := range anchors(doc, u) {
		if a.url.String() == u.String() || strings.HasPrefix(u.Path, strings.TrimSuffix(a.url.Path, "/")+"/") || a.url.Path == "/" || a.url.Path == "" {
			continue // the last chapter often leads back to the novel's page
		}
		if byRel == nil && strings.Contains(a.rel, " next ") {
			byRel = a.url
		}
		if byText == nil && (nextText.MatchString(a.text) || regexp.MustCompile(`(?i)\bnext[-_]?(chap(ter)?|chr)?\b`).MatchString(names(a.node)) && !indexText.MatchString(a.text)) {
			byText = a.url
		}
	}
	if byText != nil {
		return byText
	}
	return byRel
}
