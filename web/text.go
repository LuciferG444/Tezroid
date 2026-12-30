package web

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// Text is one chapter: clean XHTML for the inside of a body.
type Text struct {
	Title    string
	HTML     string
	Pictures map[string]string // name used in HTML -> address
	Next     string            // the chapter after this one, if the page links to it
	Lang     string
}

var block = map[string]bool{"p": true, "div": true, "section": true, "article": true, "main": true, "blockquote": true, "ul": true, "ol": true, "li": true, "table": true, "tbody": true, "thead": true, "tr": true, "td": true, "th": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "hr": true, "pre": true, "figure": true, "figcaption": true, "dl": true, "dt": true, "dd": true, "center": true, "body": true, "header": true, "footer": true, "aside": true, "nav": true}

var (
	bodyClass = regexp.MustCompile(`(?i)\b(chapter|chr|novel|entry|post|reading|reader|read|text|story|article|content)[-_]?(content|body|text|inner|inside|container|c|area)\b|\buserstuff\b|honbun|js-novel-text|\bchapterText\b`)
	lockText  = regexp.MustCompile(`(?i)(log|sign) ?in to (read|continue|view|unlock)|unlock (this|the|next)|(this|the) chapter is (locked|for)|locked chapter|(members|patrons|subscribers|premium)[ -]only|buy (this|the) chapter|advanced? chapter|(coins|points|karma) (to|needed)|subscribe to (read|continue)|password[- ]protected|enter your password`)
	onlyNav   = regexp.MustCompile(`(?i)^\W*((prev(ious)?|next|last|first)( chapter| page)?|table of contents|index|toc|contents|home|share|tweet|上一[章页]|下一[章页]|目录|前へ|次へ|目次|\W)*\W*$`)
	partURL   = regexp.MustCompile(`^(.*?)(?:[_/-](\d{1,2}))?(\.html?|/)?$`)
)

type found struct {
	node *html.Node
	size int
	all  string // the visible text around it, for spotting a locked chapter
}

func junkNode(n *html.Node, total int) bool {
	if n.Type != html.ElementNode {
		return false
	}
	switch n.Data {
	case "nav", "footer", "aside", "form", "button":
		return true
	case "body", "html", "main", "article":
		return false
	}
	c := names(n)
	for _, w := range strings.Fields(c) {
		if remarks.MatchString(w) {
			return !holdsText(n)
		}
	}
	return c != " " && junkClass.MatchString(strings.ReplaceAll(c, "_", "-")) && !bodyClass.MatchString(c) && len(text(n, nil))*5 < total*2
}

// Readers' comments are often longer than the chapter.
var remarks = regexp.MustCompile(`(?i)^(comments?|respond|disqus_thread|comments?[-_](list|section|area|respond|container|wrapper))$`)

func holdsText(n *html.Node) (yes bool) {
	walk(n, func(x *html.Node) bool {
		yes = yes || x != n && x.Type == html.ElementNode && bodyClass.MatchString(names(x)) && !strings.Contains(strings.ToLower(names(x)), "comment")
		return !yes
	})
	return
}

// extract finds the part of a page that holds the most running text.
func extract(doc *html.Node, u *url.URL) found {
	score := map[*html.Node]float64{}
	total := len(text(doc, nil))
	var rec func(n, blk *html.Node, inLink bool)
	rec = func(n, blk *html.Node, inLink bool) {
		if n.Type == html.TextNode {
			l := len([]rune(strings.TrimSpace(n.Data)))
			if l < 2 || blk == nil || inLink {
				return
			}
			w := float64(l)
			hold := blk
			switch blk.Data {
			case "p", "li", "blockquote", "h1", "h2", "h3", "h4", "h5", "h6", "td", "th", "pre", "dd", "dt", "center", "figcaption":
				hold = blk.Parent
			}
			for i, f := 0, 1.0; hold != nil && i < 4; i, f, hold = i+1, f*0.55, hold.Parent {
				if hold.Data == "table" || hold.Data == "tbody" || hold.Data == "tr" || hold.Data == "ul" || hold.Data == "ol" || hold.Data == "blockquote" {
					i--
					continue
				}
				score[hold] += w * f
			}
			return
		}
		if n.Type == html.ElementNode {
			if unseen(n) || junkNode(n, total) {
				return
			}
			if block[n.Data] {
				blk = n
			}
			inLink = inLink || n.Data == "a"
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			rec(c, blk, inLink)
		}
	}
	rec(doc, nil, false)
	best, top := found{}, 0.0
	walk(doc, func(n *html.Node) bool {
		s, ok := score[n]
		if !ok || n.Data == "html" {
			return true
		}
		if bodyClass.MatchString(names(n)) {
			s *= 1.5
		}
		if s > top {
			top, best.node = s, n
		}
		return true
	})
	if best.node != nil {
		best.size = len([]rune(text(best.node, func(x *html.Node) bool { return x.Data == "a" || junkNode(x, total) })))
	}
	best.all = text(doc, func(x *html.Node) bool {
		return x.Data == "nav" || x.Data == "header" || x.Data == "footer" || x.Data == "aside"
	})
	return best
}

type writer struct {
	b     strings.Builder
	cur   strings.Builder // the paragraph being written
	open  []string        // inline tags open in it
	full  bool            // it has something to show
	links int
	chars int
	base  *url.URL
	total int
	pics  map[string]string
	seq   map[string]string
}

var inline = map[string]string{"em": "em", "i": "em", "strong": "strong", "b": "strong", "sup": "sup", "sub": "sub", "s": "s", "del": "s", "u": "u", "ruby": "ruby", "rt": "rt", "rp": "rp", "code": "code"}

func (w *writer) flush(tag string) {
	for i := len(w.open) - 1; i >= 0; i-- {
		w.cur.WriteString("</" + w.open[i] + ">")
	}
	s := w.cur.String()
	if w.full && !(w.links > 0 && w.links*10 >= w.chars*8 && onlyNav.MatchString(plain(s))) {
		w.b.WriteString("<" + tag + ">" + strings.TrimSpace(s) + "</" + tag + ">\n")
	}
	w.cur.Reset()
	w.full, w.links, w.chars = false, 0, 0
	for _, t := range w.open {
		w.cur.WriteString("<" + t + ">")
	}
}

var tags = regexp.MustCompile(`<[^>]*>`)

func plain(s string) string { return squash(html.UnescapeString(tags.ReplaceAllString(s, " "))) }

// write turns a node into paragraphs. tag is what the text around it becomes;
// loose text, outside a paragraph, starts a new one at every line break.
func (w *writer) write(n *html.Node, tag string, loose, inLink bool) {
	if n.Type == html.TextNode {
		t := strings.Join(strings.FieldsFunc(n.Data, func(r rune) bool { return r == '\n' || r == '\r' || r == '\t' || r == '\f' }), " ")
		if strings.TrimSpace(t) != "" {
			w.full = true
			l := len([]rune(strings.TrimSpace(t)))
			w.chars += l
			if inLink {
				w.links += l
			}
		}
		if w.full || strings.TrimSpace(t) != "" {
			w.cur.WriteString(html.EscapeString(xmlText(t)))
		}
		return
	}
	if n.Type != html.ElementNode {
		return
	}
	if unseen(n) || junkNode(n, w.total) {
		return
	}
	kids := func(tag string, loose, inLink bool) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			w.write(c, tag, loose, inLink)
		}
	}
	switch d := n.Data; {
	case d == "br":
		if loose {
			w.flush(tag)
		} else if w.full {
			w.cur.WriteString("<br/>")
		}
	case d == "hr":
		w.flush(tag)
		w.b.WriteString("<hr/>\n")
	case d == "img":
		src := source(n)
		if w.base == nil {
			return
		}
		p, err := w.base.Parse(src)
		if src == "" || err != nil || p.Scheme != "http" && p.Scheme != "https" || attr(n, "width") == "1" || strings.Contains(names(n), "emoji") || len(w.pics) >= 40 {
			return
		}
		name := w.seq[p.String()]
		if name == "" {
			name = "\x00" + string(rune('A'+len(w.pics))) + "\x00"
			w.seq[p.String()], w.pics[name] = name, p.String()
		}
		w.flush(tag)
		w.b.WriteString(name + "\n")
	case inlineOf(n) != "":
		t := inlineOf(n)
		w.cur.WriteString("<" + t + ">")
		w.open = append(w.open, t)
		kids(tag, loose, inLink)
		w.open = w.open[:len(w.open)-1]
		w.cur.WriteString("</" + t + ">")
	case d == "a":
		kids(tag, loose, true)
	case d == "table":
		w.flush(tag)
		w.table(n)
	case block[d]:
		w.flush(tag)
		t, lo := "p", true
		switch d {
		case "p":
			lo = false
		case "h1", "h2", "h3", "h4", "h5", "h6":
			t, lo = "h3", false
		}
		if d == "blockquote" {
			at := w.b.Len()
			kids("p", true, inLink)
			w.flush("p")
			if s := w.b.String(); len(s) > at {
				in := s[at:]
				w.b.Reset()
				w.b.WriteString(s[:at] + "<blockquote>\n" + in + "</blockquote>\n")
			}
			return
		}
		// Some sites put a whole chapter into one paragraph.
		if d == "p" && strings.Count(brs(n), "b") > 8 {
			lo = true
		}
		kids(t, lo, inLink)
		w.flush(t)
	default:
		kids(tag, loose, inLink)
	}
}

func brs(n *html.Node) string {
	var b strings.Builder
	walk(n, func(x *html.Node) bool {
		if x.Data == "br" && x.Type == html.ElementNode {
			b.WriteByte('b')
		}
		return true
	})
	return b.String()
}

// table keeps the boxes that game-like stories use.
func (w *writer) table(n *html.Node) {
	var o strings.Builder
	walk(n, func(x *html.Node) bool {
		if x.Data != "tr" || x.Type != html.ElementNode {
			return true
		}
		row := ""
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			if c.Data != "td" && c.Data != "th" {
				continue
			}
			cell := ""
			for _, l := range strings.Split(lines(c), "\n") {
				if l != "" {
					cell += "<p>" + html.EscapeString(xmlText(l)) + "</p>"
				}
			}
			row += "<td>" + cell + "</td>"
		}
		if strings.Contains(row, "<p>") {
			o.WriteString("<tr>" + row + "</tr>")
		}
		return false
	})
	if o.Len() > 0 {
		w.b.WriteString("<table>" + o.String() + "</table>\n")
	}
}

func xmlText(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' && r != '\n' || r == 0xfffe || r == 0xffff {
			return -1
		}
		return r
	}, s)
}

func same(a, b string) bool {
	f := func(s string) string {
		return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune(" :-–—.,|#", r) }), " ")
	}
	return a != "" && f(a) == f(b)
}

var firstLine = regexp.MustCompile(`^\s*<(p|h3)>(.*?)</(?:p|h3)>\n`)

func clean(f found, u *url.URL, title string) (string, map[string]string) {
	w := &writer{base: u, pics: map[string]string{}, seq: map[string]string{}, total: len(f.all)}
	for c := f.node.FirstChild; c != nil; c = c.NextSibling {
		w.write(c, "p", true, false)
	}
	w.flush("p")
	s := unbold(w.b.String())
	for i := 0; i < 2; i++ { // the title is shown above the text already
		if m := firstLine.FindStringSubmatch(s); m != nil && same(plain(m[2]), title) {
			s = s[len(m[0]):]
		}
	}
	return s, w.pics
}

// Chapter fetches the text of one chapter. title is its name in the list.
func (c *Client) Chapter(ctx context.Context, l Link, from string) (*Text, error) {
	u, err := url.Parse(l.URL)
	if err != nil {
		return nil, err
	}
	doc, at, err := c.doc(ctx, u, from)
	if err != nil {
		return nil, err
	}
	t := &Text{Title: l.Title, Pictures: map[string]string{}}
	walk(doc, func(n *html.Node) bool {
		if n.Data == "html" && n.Type == html.ElementNode {
			t.Lang, _, _ = strings.Cut(strings.ToLower(attr(n, "lang")), "-")
		}
		return n.Type == html.DocumentNode
	})
	h := heading(doc)
	if generic := strings.ToLower(t.Title); strings.HasPrefix(generic, "chapter ") && strings.HasPrefix(strings.ToLower(h), generic) && len(h) > len(generic) && len(h) < 160 && !strings.ContainsAny(h[len(generic):len(generic)+1], "0123456789.") {
		t.Title = h // the list gave only the number
	}
	if t.Title == "" || strings.HasSuffix(t.Title, "…") || strings.HasSuffix(t.Title, "...") {
		t.Title = h
	}
	f := extract(doc, at)
	if postMark.MatchString(u.Fragment) {
		f.node = post(doc, u.Fragment)
		if f.node == nil {
			return nil, ErrGone
		}
		f.size = len([]rune(text(f.node, nil)))
	}
	if f.size < 600 && lockText.MatchString(f.all) {
		return nil, ErrLocked
	}
	if f.size < 300 {
		if d := stored(doc); d != nil {
			f.node = d
		}
	}
	if f.node == nil {
		return nil, ErrNoText
	}
	s, pics := clean(f, base(doc, at), h)
	if t.Title != h {
		if m := firstLine.FindStringSubmatch(s); m != nil && same(plain(m[2]), t.Title) {
			s = s[len(m[0]):]
		}
	}
	if len([]rune(plain(s))) < 20 && len(pics) == 0 {
		return nil, ErrNoText
	}
	add := func(s string, pics map[string]string) {
		for k, v := range pics {
			name := "\x00" + string(rune('A'+len(t.Pictures))) + "\x01"
			t.Pictures[name] = v
			s = strings.ReplaceAll(s, k, name)
		}
		t.HTML += s
	}
	add(s, pics)
	next := nextOf(doc, at)
	if postMark.MatchString(u.Fragment) {
		next = nil // that would be the next page of the thread
	}
	// A long chapter can be spread over several pages.
	for part, here := 2, at; next != nil && part <= 30 && isPart(at, next, part); part++ {
		d, a, err := c.doc(ctx, next, here.String())
		if err != nil {
			return nil, err
		}
		if f := extract(d, a); f.node != nil {
			add(clean(f, base(d, a), heading(d)))
		}
		here, next = a, nextOf(d, a)
	}
	if next != nil {
		t.Next = next.String()
	}
	return t, nil
}

// isPart reports whether next is page n of the chapter that starts at first.
func isPart(first, next *url.URL, n int) bool {
	if first.Path == next.Path {
		q, o := next.Query(), first.Query()
		for _, k := range []string{"page", "p", "pg"} {
			if q.Get(k) == itoa(n) && (o.Get(k) == "" || o.Get(k) == "1") {
				return true
			}
		}
		return false
	}
	a, b := partURL.FindStringSubmatch(first.Path), partURL.FindStringSubmatch(next.Path)
	if a == nil || b == nil || b[2] != itoa(n) || !strings.ContainsAny(b[1], "0123456789") {
		return false
	}
	// chapter-5.html, then chapter-5_2.html. "/chapter-5" to "/chapter-6" is a new chapter.
	whole := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(first.Path, "/"), ".html"), ".htm")
	return b[1] == whole
}

func itoa(n int) string {
	if n >= 10 {
		return string(rune('0'+n/10)) + string(rune('0'+n%10))
	}
	return string(rune('0' + n))
}
