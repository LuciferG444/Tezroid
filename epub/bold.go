package epub

import (
	"bytes"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"tezreader/pdf"
)

/* Bold text that means nothing. Some sites and converters make a whole chapter
   bold, often by a tag that was never closed. */

// What Refined.Bold can say. Empty: a chapter that is nearly all bold is shown
// normally, and other bold stays.
const (
	BoldOff  = "off"  // no bold in the text, only in headings
	BoldKeep = "keep" // as the file has it
)

const plainAttr = "data-plain"

func isHeading(n *html.Node) bool {
	return n.Type == html.ElementNode && len(n.Data) == 2 && n.Data[0] == 'h' && n.Data[1] >= '1' && n.Data[1] <= '6'
}

func heavyStyle(s string) bool {
	m := boldRE.FindString(strings.ToLower(s))
	return m != ""
}

func boldBy(n *html.Node, css map[string]string) (tag, style bool) {
	tag = n.Data == "b" || n.Data == "strong"
	for _, a := range n.Attr {
		switch a.Key {
		case "style":
			style = style || heavyStyle(a.Val)
		case "class":
			for _, c := range strings.Fields(a.Val) {
				style = style || heavyStyle(css[c])
			}
		}
	}
	return
}

func letterCount(s string) (n int) {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) {
			n++
		}
	}
	return
}

// mayBold is a quick look at whether soften could have something to do.
func (b *Book) mayBold(raw []byte) bool {
	low := bytes.ToLower(raw)
	for _, s := range []string{"<b>", "<b ", "<strong", "font-weight", "<h"} {
		if bytes.Contains(low, []byte(s)) {
			return true
		}
	}
	for _, s := range b.styles() {
		if heavyStyle(s) {
			return true
		}
	}
	return false
}

// soften takes bold out of a page where it is not wanted. Paragraphs that the
// reader formatted by hand show exactly what their tags say.
func (b *Book) soften(body *html.Node, blocks []*html.Node, edits map[int]Edit) (changed bool) {
	css := b.styles()
	own := map[*html.Node]bool{}
	for i, n := range blocks {
		if edits[i].Fmt {
			own[n], changed = true, true
			setPlain(n, "bi")
		}
	}
	if b.Own.Bold == BoldKeep || body == nil {
		return
	}
	all, bold, heads, nHeads := 0, 0, 0, 0
	var count func(n *html.Node, in, head bool)
	count = func(n *html.Node, in, head bool) {
		if own[n] {
			return
		}
		if n.Type == html.TextNode {
			k := letterCount(n.Data)
			if head {
				heads += k
			} else if all += k; in {
				bold += k
			}
			return
		}
		if n.Type == html.ElementNode {
			t, s := boldBy(n, css)
			in = in || t || s
			if isHeading(n) {
				head = true
				nHeads++
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			count(c, in, head)
		}
	}
	count(body, false, false)
	// Every paragraph written as a heading.
	flat := nHeads >= 4 && heads*10 > (all+heads)*6 && heads/nHeads >= 40
	if !flat && b.Own.Bold != BoldOff && (all < 200 || bold*10 <= all*6) {
		return
	}
	keep := map[*html.Node]bool{} // the name of a chapter may be bold
	for i, n := range blocks {
		if t := Squash(Text(n)); len([]rune(t)) <= 110 && (pdf.Chapter.MatchString(t) || flat && i == 0 && len([]rune(t)) <= 50) {
			keep[n] = true
		}
	}
	var strip func(n *html.Node)
	strip = func(n *html.Node) {
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type != html.ElementNode || own[c] || keep[c] || isHeading(c) && !flat {
				c = next
				continue
			}
			if isHeading(c) {
				c.Data, c.DataAtom = "p", atom.P
				changed = true
			}
			strip(c)
			t, s := boldBy(c, css)
			switch {
			case t && Attr(c, "id") == "" && !s:
				for c.FirstChild != nil {
					k := c.FirstChild
					c.RemoveChild(k)
					n.InsertBefore(k, c)
				}
				n.RemoveChild(c)
				changed = true
			case t || s:
				if t {
					c.Data, c.DataAtom = "span", atom.Span
				}
				setPlain(c, "b")
				changed = true
			}
			c = next
		}
	}
	strip(body)
	return
}

// setPlain marks a node whose own bold, or bold and italic, must not show.
func setPlain(n *html.Node, what string) {
	at := n.Attr[:0:0]
	for _, a := range n.Attr {
		if a.Key != plainAttr {
			at = append(at, a)
		}
	}
	n.Attr = append(at, html.Attribute{Key: plainAttr, Val: what}) // last, so that it wins
}

func plainStyle(what string) string {
	if what == "bi" {
		return "font-weight:normal;font-style:normal;"
	}
	return "font-weight:normal;"
}

// writePlain puts the marks into style attributes, for a file.
func writePlain(doc *html.Node) {
	Walk(doc, func(n *html.Node) bool {
		if what := Attr(n, plainAttr); what != "" {
			at, style := n.Attr[:0:0], ""
			for _, a := range n.Attr {
				switch a.Key {
				case plainAttr:
				case "style":
					style = strings.TrimRight(strings.TrimSpace(a.Val), ";") + ";"
				default:
					at = append(at, a)
				}
			}
			n.Attr = append(at, html.Attribute{Key: "style", Val: strings.TrimPrefix(style, ";") + plainStyle(what)})
		}
		return true
	})
}
