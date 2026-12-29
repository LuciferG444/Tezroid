package epub

import (
	"bytes"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var (
	// XHTML allows <a id="x"/>, which an HTML parser reads as an unclosed tag.
	selfClosed = regexp.MustCompile(`<([a-zA-Z][a-zA-Z0-9]*)((?:\s+[^\s=<>/]+(?:\s*=\s*(?:"[^"]*"|'[^']*'))?)*)\s*/>`)
	xmlDecl    = regexp.MustCompile(`^\s*<\?xml[^>]*\?>`)
	void       = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true,
		// SVG shapes keep their self-closing form.
		"image": true, "path": true, "rect": true, "circle": true, "line": true, "use": true, "polygon": true, "polyline": true, "ellipse": true, "stop": true}
	blockTags  = map[string]bool{"address": true, "article": true, "aside": true, "blockquote": true, "body": true, "center": true, "dd": true, "div": true, "dl": true, "dt": true, "fieldset": true, "figcaption": true, "figure": true, "footer": true, "form": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "header": true, "hr": true, "li": true, "main": true, "nav": true, "ol": true, "p": true, "pre": true, "section": true, "table": true, "tbody": true, "td": true, "tfoot": true, "th": true, "thead": true, "tr": true, "ul": true, "caption": true}
	splittable = map[string]bool{"address": true, "article": true, "aside": true, "blockquote": true, "body": true, "center": true, "dd": true, "div": true, "figure": true, "footer": true, "header": true, "li": true, "main": true, "section": true, "td": true, "th": true}
)

func ParseHTML(data []byte) (*html.Node, error) {
	data = xmlDecl.ReplaceAll(toUTF8(data), nil)
	data = selfClosed.ReplaceAllFunc(data, func(m []byte) []byte {
		s := selfClosed.FindSubmatch(m)
		if void[strings.ToLower(string(s[1]))] {
			return m
		}
		return bytes.Join([][]byte{[]byte("<"), s[1], s[2], []byte("></"), s[1], []byte(">")}, nil)
	})
	return html.Parse(bytes.NewReader(data))
}

func Walk(n *html.Node, f func(*html.Node) bool) {
	if !f(n) {
		return
	}
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		Walk(c, f)
		c = next
	}
}

func Attr(n *html.Node, k string) string {
	for _, a := range n.Attr {
		if a.Key == k {
			return a.Val
		}
	}
	return ""
}

func SetAttr(n *html.Node, k, v string) {
	for i := range n.Attr {
		if n.Attr[i].Key == k {
			n.Attr[i].Val = v
			return
		}
	}
	n.Attr = append(n.Attr, html.Attribute{Key: k, Val: v})
}

func Text(n *html.Node) string {
	var b strings.Builder
	Walk(n, func(x *html.Node) bool {
		if x.Type == html.TextNode {
			b.WriteString(x.Data)
		} else if x.Data == "br" {
			b.WriteByte(' ')
		}
		return x.Data != "script" && x.Data != "style" && x.Data != "rt"
	})
	return b.String()
}

func Body(doc *html.Node) *html.Node {
	var b *html.Node
	Walk(doc, func(x *html.Node) bool {
		if b == nil && x.Type == html.ElementNode && x.Data == "body" {
			b = x
		}
		return b == nil
	})
	return b
}

func isBlock(n *html.Node) bool { return n.Type == html.ElementNode && blockTags[n.Data] }

func hasBlock(n *html.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if isBlock(c) || hasBlock(c) {
			return true
		}
	}
	return false
}

func blank(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) && r != '\u00a0' && r != '\u200b' && r != '\ufeff' {
			return false
		}
	}
	return true
}

func hasText(n *html.Node) bool { return !blank(Text(n)) }

func element(tag string) *html.Node {
	return &html.Node{Type: html.ElementNode, Data: tag, DataAtom: atom.Lookup([]byte(tag))}
}

// Blocks returns the paragraphs of a chapter in reading order. A paragraph's
// position in this list is its permanent address: edits and translations are
// stored against it, so the algorithm must stay deterministic.
//
// Web-novel EPUBs often put a whole chapter in one element separated by <br>.
// Those are first split into real paragraphs.
func Blocks(doc *html.Node) []*html.Node {
	body := Body(doc)
	if body == nil {
		return nil
	}
	split(body)
	var out []*html.Node
	// Inside a table of contents only links and labels may hold text, so those
	// are its paragraphs; its list structure must not change.
	nav := 0
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type != html.ElementNode || n.Data == "script" || n.Data == "style" || n.Data == "svg" {
			return
		}
		if n.Data == "nav" {
			nav++
			defer func() { nav-- }()
		} else if nav > 0 {
			switch n.Data {
			case "a", "span", "h1", "h2", "h3", "h4", "h5", "h6":
				if hasText(n) {
					out = append(out, n)
				}
				return
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				visit(c)
			}
			return
		}
		if isBlock(n) && n.Data != "nav" && !hasBlock(n) {
			if hasText(n) {
				out = append(out, n)
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(body)
	return out
}

func directBr(n *html.Node) (count int) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Data == "br" && c.Type == html.ElementNode {
			count++
		}
	}
	return
}

func split(n *html.Node) {
	if n.Data == "nav" {
		return
	}
	var kids []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode {
			kids = append(kids, c)
		}
	}
	mixed := splittable[n.Data] && (hasBlock(n) || n.Data == "body" || directBr(n) >= 3)
	if mixed {
		wrapRuns(n)
	} else if n.Data == "p" && directBr(n) >= 4 && n.Parent != nil && !hasBlock(n) {
		wrapRuns(n)
		// Lift the new paragraphs out of the old one.
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			n.RemoveChild(c)
			if c.Type == html.ElementNode && c.Data == "p" {
				for _, a := range n.Attr {
					if a.Key != "id" {
						c.Attr = append(c.Attr, a)
					}
				}
			}
			n.Parent.InsertBefore(c, n)
			c = next
		}
		if id := Attr(n, "id"); id != "" && n.PrevSibling != nil {
			a := element("a")
			SetAttr(a, "id", id)
			n.Parent.InsertBefore(a, n)
		}
		n.Parent.RemoveChild(n)
		return
	}
	for _, c := range kids {
		split(c)
	}
}

// wrapRuns turns loose inline content of n into <p> elements, one per line.
func wrapRuns(n *html.Node) {
	var kids []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		kids = append(kids, c)
	}
	for _, c := range kids {
		n.RemoveChild(c)
	}
	var run []*html.Node
	flush := func() {
		keep := false
		for _, c := range run {
			if c.Type == html.ElementNode || !blank(c.Data) {
				keep = keep || c.Type != html.CommentNode
			}
		}
		if keep {
			p := element("p")
			for _, c := range run {
				p.AppendChild(c)
			}
			n.AppendChild(p)
		}
		run = nil
	}
	for _, c := range kids {
		switch {
		case isBlock(c) || c.Type == html.ElementNode && (hasBlock(c) || c.Data == "script" || c.Data == "style"):
			flush()
			n.AppendChild(c)
		case c.Type == html.ElementNode && c.Data == "br":
			flush()
		default:
			run = append(run, c)
		}
	}
	flush()
}

// Inline is the storage format for paragraph text: plain text in which only a
// handful of formatting tags have meaning. Anything else, such as the
// "<Skill: Fireball>" boxes in LitRPG novels, is literal text.
var inlineTag = regexp.MustCompile(`(?i)<(/?)(i|b|em|strong|sup|sub|u|s)>|<br\s*/?>`)

func ToInline(n *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(x *html.Node) {
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type == html.TextNode:
				b.WriteString(collapse(c.Data))
			case c.Type != html.ElementNode || c.Data == "script" || c.Data == "style" || c.Data == "rt" || c.Data == "rp" || c.Data == "svg":
			case c.Data == "br":
				b.WriteString("<br>")
			case inlineTag.MatchString("<" + c.Data + ">"):
				if hasText(c) {
					b.WriteString("<" + c.Data + ">")
					visit(c)
					b.WriteString("</" + c.Data + ">")
				}
			default:
				visit(c)
			}
		}
	}
	visit(n)
	return strings.TrimSpace(b.String())
}

func collapse(s string) string {
	var b strings.Builder
	sp := false
	for _, r := range s {
		if r == ' ' || r == '\n' || r == '\t' || r == '\r' {
			sp = true
			continue
		}
		if sp {
			b.WriteByte(' ')
			sp = false
		}
		b.WriteRune(r)
	}
	if sp {
		b.WriteByte(' ')
	}
	return b.String()
}

func Plain(inline string) string {
	return inlineTag.ReplaceAllStringFunc(inline, func(m string) string {
		if strings.HasPrefix(strings.ToLower(m), "<br") {
			return " "
		}
		return ""
	})
}

// SetInline replaces the text of a block, keeping its images and link targets.
func SetInline(n *html.Node, s string) {
	var keep []*html.Node
	Walk(n, func(x *html.Node) bool {
		if x == n || x.Type != html.ElementNode {
			return true
		}
		if x.Data == "img" || x.Data == "svg" {
			keep = append(keep, x)
			return false
		}
		if id := Attr(x, "id"); id != "" {
			a := element("a")
			SetAttr(a, "id", id)
			keep = append(keep, a)
		}
		return true
	})
	for n.FirstChild != nil {
		n.RemoveChild(n.FirstChild)
	}
	for _, k := range keep {
		if k.Parent != nil {
			k.Parent.RemoveChild(k)
		}
		n.AppendChild(k)
	}
	stack := []*html.Node{n}
	top := func() *html.Node { return stack[len(stack)-1] }
	text := func(t string) {
		if t != "" {
			top().AppendChild(&html.Node{Type: html.TextNode, Data: t})
		}
	}
	p := 0
	for _, m := range inlineTag.FindAllStringSubmatchIndex(s, -1) {
		text(s[p:m[0]])
		p = m[1]
		if m[4] < 0 {
			top().AppendChild(element("br"))
			continue
		}
		tag := strings.ToLower(s[m[4]:m[5]])
		if m[2] == m[3] {
			e := element(tag)
			top().AppendChild(e)
			stack = append(stack, e)
			continue
		}
		for i := len(stack) - 1; i > 0; i-- {
			if stack[i].Data == tag {
				stack = stack[:i]
				break
			}
		}
	}
	text(s[p:])
}
