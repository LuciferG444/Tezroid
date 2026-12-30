package web

import (
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var (
	strongTag = regexp.MustCompile(`</?strong>`)
	strongRun = regexp.MustCompile(`(?s)<strong>(.*?)</strong>`)
	headRun   = regexp.MustCompile(`(?s)<h3>(.*?)</h3>\n`)
	lightText = regexp.MustCompile(`(?i)font-weight\s*:\s*(normal|[1-4]00)`)
	heavyText = regexp.MustCompile(`(?i)font-weight\s*:\s*(bold|[6-9]00)`)
	slantText = regexp.MustCompile(`(?i)font-style\s*:\s*italic`)
)

func size(s string) int { return len([]rune(plain(s))) }

// unbold takes out bold that says nothing: a chapter that is nearly all bold,
// often because a tag was never closed, or written as headings only.
func unbold(s string) string {
	n, l := 0, 0
	for _, m := range headRun.FindAllStringSubmatch(s, -1) {
		n++
		l += size(m[1])
	}
	if n >= 4 && l/n >= 40 && l*10 > size(s)*6 {
		s = headRun.ReplaceAllString(s, "<p>$1</p>\n")
	}
	bold := 0
	for _, m := range strongRun.FindAllStringSubmatch(s, -1) {
		bold += size(m[1])
	}
	if all := size(headRun.ReplaceAllString(s, "")); all >= 200 && bold*10 > all*6 {
		s = strongTag.ReplaceAllString(s, "")
	}
	return s
}

// inlineOf is the tag that stands for the look of an inline element, or "".
func inlineOf(n *html.Node) string {
	t, style := inline[n.Data], attr(n, "style")
	switch {
	case t == "strong" && lightText.MatchString(style): // copied from Google Docs
		return ""
	case t == "" && (n.Data == "span" || n.Data == "font") && heavyText.MatchString(style):
		return "strong"
	case t == "" && (n.Data == "span" || n.Data == "font") && slantText.MatchString(style):
		return "em"
	}
	return t
}

/* ---------- pasted chapters ---------- */

var chapterLine = regexp.MustCompile(`(?i)^\W*(chapter|chap|ch|episode|ep)\b[\s.:#№_-]*[0-9ivxlc]+(\.[0-9]+)?\b|^\s*第\s*[0-9零〇一二三四五六七八九十百千万两]+\s*[章回节話话]|^\s*(अध्याय|глава)\s*[0-9०-९]+`)

// Paste makes a chapter from what a person copied: the page's own markup when
// there is some, else plain text with a paragraph on every line. The title is
// the first line, if that names a chapter. Pictures do not come along.
func Paste(markup, text string) (title, body string) {
	if strings.TrimSpace(tags.ReplaceAllString(markup, "")) != "" {
		if doc, err := html.Parse(strings.NewReader(markup)); err == nil {
			w := &writer{pics: map[string]string{}, seq: map[string]string{}, total: len(text) + len(markup)}
			walk(doc, func(n *html.Node) bool {
				if n.Data == "body" && n.Type == html.ElementNode {
					for c := n.FirstChild; c != nil; c = c.NextSibling {
						w.write(c, "p", true, false)
					}
					return false
				}
				return true
			})
			w.flush("p")
			body = unbold(w.b.String())
		}
	}
	if body == "" {
		var b strings.Builder
		for _, l := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029' }) {
			if l = squash(l); l != "" {
				b.WriteString("<p>" + html.EscapeString(xmlText(l)) + "</p>\n")
			}
		}
		body = b.String()
	}
	if m := firstLine.FindStringSubmatch(body); m != nil {
		if t := plain(m[2]); len([]rune(t)) <= 140 && chapterLine.MatchString(t) {
			title, body = t, body[len(m[0]):]
			if m := firstLine.FindStringSubmatch(body); m != nil && same(plain(m[2]), title) {
				body = body[len(m[0]):]
			}
		}
	}
	return
}
