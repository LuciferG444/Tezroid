package web

import (
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestBoldThatSaysNothing(t *testing.T) {
	line := "The lamp went out and the room was dark for a long while. "
	u, _ := url.Parse("https://a.example/c/1")
	for _, c := range []struct {
		name, body string
		keep, head bool
	}{
		{"unclosed tag", `<b>Chapter 1` + strings.Repeat(`<p>`+line+`</p>`, 9), false, false},
		{"wrapped", `<strong>` + strings.Repeat(line+`<br><br>`, 9) + `</strong>`, false, false},
		{"all headings", strings.Repeat(`<h4>`+line+`</h4>`, 9), false, false},
		{"span style", strings.Repeat(`<p><span style="font-weight: 700">`+line+`</span></p>`, 9), false, false},
		{"a few words", `<h2>A part</h2>` + strings.Repeat(`<p>`+line+`<b>Level up!</b></p>`, 9), true, true},
	} {
		doc, _ := html.Parse(strings.NewReader(`<div class="chapter-content">` + c.body + `</div>`))
		s, _ := clean(extract(doc, u), u, "")
		if strings.Contains(s, "<strong>") != c.keep || strings.Contains(s, "<h3>") != c.head || strings.Count(s, "The lamp") != 9 {
			t.Errorf("%s: %s", c.name, s)
		}
	}
}

func TestPaste(t *testing.T) {
	for _, c := range []struct{ name, html, text, title, body string }{
		{"plain", "", "Chapter 4: The Lamp\r\n\r\nOne & two.\n\n\tThree <Skill>.\n", "Chapter 4: The Lamp", "<p>One &amp; two.</p>\n<p>Three &lt;Skill&gt;.</p>\n"},
		{"no title", "", "It rained.\nIt stopped.", "", "<p>It rained.</p>\n<p>It stopped.</p>\n"},
		{"markup", `<meta charset="utf-8"><h1>Chapter 5</h1><script>x()</script><p onclick="y()">He said <i>no</i>.<img src="https://a/b.png"></p><p>Go<b>!</b></p>`, "x", "Chapter 5", "<p>He said <em>no</em>.</p>\n<p>Go<strong>!</strong></p>\n"},
		{"google docs", `<b style="font-weight:normal" id="docs"><p>One</p><p><span style="font-weight:700">Two</span> three</p></b>`, "x", "", "<p>One</p>\n<p><strong>Two</strong> three</p>\n"},
		{"empty", "<meta>", "  ", "", ""},
	} {
		if title, body := Paste(c.html, c.text); title != c.title || body != c.body {
			t.Errorf("%s: %q %q", c.name, title, body)
		}
	}
}
