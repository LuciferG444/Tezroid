package epub

import (
	"bytes"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"tezreader/rules"
)

// Edit is a stored replacement for one paragraph.
type Edit struct {
	Text string `json:"t"`
	Src  string `json:"s"`           // "ai" or "manual"
	Sig  string `json:"g,omitempty"` // which AI task produced it
	Tr   bool   `json:"r,omitempty"` // made from a translation
	At   int64  `json:"a"`           // unix ms; rules before this are already in Text
	Fmt  bool   `json:"f,omitempty"` // Text says all about bold and italic
}

// ApplyRules replaces words inside a block even when formatting tags split them.
func ApplyRules(n *html.Node, m *rules.Matcher) int {
	if m.Empty() {
		return 0
	}
	var nodes []*html.Node
	var all []rune
	var start []int
	Walk(n, func(x *html.Node) bool {
		if x.Type == html.TextNode {
			nodes = append(nodes, x)
			start = append(start, len(all))
			all = append(all, []rune(x.Data)...)
		} else if x.Data == "br" {
			all = append(all, '\n')
		}
		return x.Data != "script" && x.Data != "style"
	})
	ms := m.Find(all)
	if len(ms) == 0 {
		return 0
	}
	for i, x := range nodes {
		s, e := start[i], start[i]+len([]rune(x.Data))
		var b strings.Builder
		p := s
		for _, h := range ms {
			if h.End <= s || h.Start >= e {
				continue
			}
			if h.Start >= s {
				b.WriteString(string(all[p:h.Start]))
				b.WriteString(string(h.Repl))
			}
			p = min(h.End, e)
		}
		b.WriteString(string(all[p:e]))
		x.Data = b.String()
	}
	return len(ms)
}

// Overlay puts stored edits and word rules into a parsed chapter. It returns
// the paragraphs that a rule emptied.
func Overlay(blocks []*html.Node, edits map[int]Edit, m *rules.Matcher) (gone []*html.Node) {
	since := map[int64]*rules.Matcher{}
	for i, n := range blocks {
		mm := m
		if m.Wipes(Text(n)) {
			// The translation of a removed line goes as well.
			ApplyRules(n, m)
			if !hasImage(n) {
				gone = append(gone, n)
			}
			continue
		}
		if e, ok := edits[i]; ok {
			SetInline(n, e.Text)
			if since[e.At] == nil {
				since[e.At] = m.Since(e.At)
			}
			mm = since[e.At]
		}
		if ApplyRules(n, mm) > 0 && !hasText(n) && !hasImage(n) {
			gone = append(gone, n)
		}
	}
	return
}

func hasImage(n *html.Node) bool {
	found := false
	Walk(n, func(x *html.Node) bool {
		found = found || x.Data == "img" || x.Data == "svg"
		return !found
	})
	return found
}

var drop = map[string]bool{"script": true, "style": true, "link": true, "meta": true, "iframe": true, "frame": true, "object": true, "embed": true, "form": true, "input": true, "button": true, "textarea": true, "select": true, "audio": true, "video": true, "base": true, "title": true, "template": true, "noscript": true}

// View renders a chapter for the reading pane. Everything that could run or
// reach the network is removed.
func (b *Book) View(ch int, edits map[int]Edit, m *rules.Matcher) (string, int, error) {
	data, err := b.Read(b.Spine[ch].Path)
	if err != nil {
		return "", 0, err
	}
	doc, err := ParseHTML(data)
	if err != nil {
		return "", 0, err
	}
	blocks := Blocks(doc)
	gone := Overlay(blocks, edits, m)
	num := make(map[*html.Node]int, len(blocks))
	for i, n := range blocks {
		num[n] = i
	}
	base := b.Spine[ch].Path
	css := b.styles()
	body := Body(doc)
	if body == nil {
		return "", 0, nil
	}
	b.soften(body, blocks, edits)
	var fix func(n *html.Node)
	fix = func(n *html.Node) {
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type == html.CommentNode || c.Type == html.ElementNode && drop[c.Data] {
				n.RemoveChild(c)
			} else if c.Type == html.ElementNode {
				if c.Data == "svg" {
					if src := svgImage(c); src != "" {
						img := element("img")
						SetAttr(img, "src", src)
						n.InsertBefore(img, c)
						b.attrs(img, base, css)
					}
					n.RemoveChild(c)
				} else {
					fix(c)
					b.attrs(c, base, css)
					if i, ok := num[c]; ok {
						SetAttr(c, "data-b", strconv.Itoa(i))
						if e, ok := edits[i]; ok {
							SetAttr(c, "data-s", e.Src)
						}
					}
				}
			}
			c = next
		}
	}
	fix(body)
	for _, n := range gone {
		SetAttr(n, "hidden", "")
	}
	var out bytes.Buffer
	for c := body.FirstChild; c != nil; c = c.NextSibling {
		if err := html.Render(&out, c); err != nil {
			return "", 0, err
		}
	}
	return out.String(), len(blocks), nil
}

func svgImage(n *html.Node) (src string) {
	Walk(n, func(x *html.Node) bool {
		if x.Data == "image" && src == "" {
			src = Attr(x, "href")
		}
		return true
	})
	return
}

var alignRE = regexp.MustCompile(`(?i)text-align\s*:\s*(center|right)`)

func (b *Book) attrs(n *html.Node, base string, css map[string]string) {
	old := n.Attr
	n.Attr = nil
	style := ""
	for _, a := range old {
		switch a.Key {
		case "id":
			SetAttr(n, "id", "x-"+a.Val)
		case "colspan", "rowspan", "alt", "dir", "lang", "start", "value":
			SetAttr(n, a.Key, a.Val)
		case "align":
			if a.Val == "center" || a.Val == "right" {
				style += "text-align:" + a.Val + ";"
			}
		case "style":
			if m := alignRE.FindStringSubmatch(a.Val); m != nil {
				style += "text-align:" + strings.ToLower(m[1]) + ";"
			}
		case "class":
			for _, c := range strings.Fields(a.Val) {
				style += css[c]
			}
		case plainAttr:
			style += plainStyle(a.Val)
		case "src":
			if n.Data == "img" && !strings.Contains(a.Val, ":") {
				p := (&url.URL{Path: "/res/" + b.ID + "/" + b.Resolve(base, a.Val)}).String()
				SetAttr(n, "src", p)
				SetAttr(n, "loading", "lazy")
			}
		case "href":
			if n.Data != "a" {
				continue
			}
			low := strings.ToLower(a.Val)
			if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
				SetAttr(n, "data-ext", a.Val)
				SetAttr(n, "href", "#")
			} else if !strings.Contains(strings.SplitN(a.Val, "/", 2)[0], ":") {
				if ch, ok := b.Chapter(b.Resolve(base, a.Val)); ok {
					SetAttr(n, "data-ch", strconv.Itoa(ch))
					if i := strings.IndexByte(a.Val, '#'); i >= 0 {
						SetAttr(n, "data-frag", a.Val[i+1:])
					}
					SetAttr(n, "href", "#")
				}
			}
		}
	}
	if style != "" {
		SetAttr(n, "style", style)
	}
}

var (
	cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	cssRule    = regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	cssClass   = regexp.MustCompile(`^[a-zA-Z0-9]*\.([\w-]+)$`)
	boldRE     = regexp.MustCompile(`font-weight\s*:\s*(?:bold|[6-9]00)`)
	cssKeep    = regexp.MustCompile(`(?i)(?:^|[;\s])(text-align\s*:\s*(?:center|right)|font-style\s*:\s*italic|font-weight\s*:\s*(?:bold|[6-9]00))`)
)

// styles keeps only meaning-bearing styles from the book's CSS (centred, italic
// and bold classes). Layout is the reader's job, which keeps every book fast.
func (b *Book) styles() map[string]string {
	b.cssOnce.Do(func() {
		b.css = map[string]string{}
		for p, t := range b.types {
			if t != "text/css" {
				continue
			}
			data, err := b.Read(p)
			if err != nil || len(data) > 1<<20 {
				continue
			}
			for _, r := range cssRule.FindAllSubmatch(cssComment.ReplaceAll(data, nil), -1) {
				keep := ""
				for _, k := range cssKeep.FindAllSubmatch(r[2], -1) {
					keep += string(k[1]) + ";"
				}
				if keep == "" {
					continue
				}
				for _, sel := range strings.Split(string(r[1]), ",") {
					if m := cssClass.FindStringSubmatch(strings.TrimSpace(sel)); m != nil {
						b.css[m[1]] = keep
					}
				}
			}
		}
	})
	return b.css
}

// Paragraphs returns the stored-format text of every paragraph of a chapter.
func (b *Book) Paragraphs(ch int) ([]string, error) {
	data, err := b.Read(b.Spine[ch].Path)
	if err != nil {
		return nil, err
	}
	doc, err := ParseHTML(data)
	if err != nil {
		return nil, err
	}
	bl := Blocks(doc)
	out := make([]string, len(bl))
	for i, n := range bl {
		out[i] = ToInline(n)
	}
	return out, nil
}

// SafeImage reports whether a resource may be served to the reading pane.
func SafeImage(p string) (string, bool) {
	t, ok := map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml", ".bmp": "image/bmp", ".avif": "image/avif"}[strings.ToLower(path.Ext(p))]
	return t, ok
}
