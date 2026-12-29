package write

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"tezreader/store"
)

// allowed are the tags a chapter can hold, with the attributes each may keep.
var allowed = map[string][]string{
	"p": {"class"}, "h2": nil, "blockquote": nil, "hr": nil, "br": nil, "ul": nil, "ol": nil, "li": nil,
	"b": nil, "i": nil, "u": nil, "s": nil, "strong": nil, "em": nil,
	"sup": {"data-fn"}, "figure": {"data-pic"},
}

// Clean keeps only what a chapter can hold. Text is never dropped, except the
// contents of scripts and styles.
func Clean(src string) (string, error) {
	ctx := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(src), ctx)
	if err != nil {
		return "", err
	}
	root := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	for _, n := range nodes {
		root.AppendChild(n)
	}
	tidy(root)
	var b bytes.Buffer
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if err := html.Render(&b, c); err != nil {
			return "", err
		}
	}
	return b.String(), nil
}

func tidy(n *html.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		keep, known := allowed[c.Data]
		switch {
		case c.Type == html.TextNode:
		case c.Type != html.ElementNode, c.Data == "script", c.Data == "style", c.Data == "template":
			n.RemoveChild(c)
		case c.Data == "sup" && attr(c, "data-fn") != "", c.Data == "figure":
			c.Attr = only(c.Attr, keep)
			for c.FirstChild != nil { // drawn by the editor
				c.RemoveChild(c.FirstChild)
			}
			if c.Data == "figure" && attr(c, "data-pic") == "" {
				n.RemoveChild(c)
			}
		case known && c.Data != "sup":
			c.Attr = only(c.Attr, keep)
			tidy(c)
		default: // keep the words, drop the tag
			tidy(c)
			for x := c.FirstChild; x != nil; x = c.FirstChild {
				c.RemoveChild(x)
				n.InsertBefore(x, c)
			}
			n.RemoveChild(c)
		}
		c = next
	}
}

func attr(n *html.Node, k string) string {
	for _, a := range n.Attr {
		if a.Key == k {
			return a.Val
		}
	}
	return ""
}

func only(l []html.Attribute, keep []string) (out []html.Attribute) {
	for _, a := range l {
		for _, k := range keep {
			if a.Key == k && a.Namespace == "" && (k != "class" || a.Val == "center") {
				out = append(out, a)
			}
		}
	}
	return
}

// Blocks returns the plain text of each paragraph.
func Blocks(src string) []string {
	z := html.NewTokenizer(strings.NewReader(src))
	out := []string{}
	var b strings.Builder
	flush := func() {
		if t := clean(b.String()); t != "" {
			out = append(out, t)
		}
		b.Reset()
	}
	for {
		switch z.Next() {
		case html.ErrorToken:
			flush()
			return out
		case html.TextToken:
			b.Write([]byte(html.UnescapeString(string(z.Raw()))))
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			switch t, _ := z.TagName(); string(t) {
			case "p", "h2", "blockquote", "li", "hr", "figure", "ul", "ol":
				flush()
			case "br":
				b.WriteByte(' ')
			}
		}
	}
}

// Count counts words. Chinese, Japanese and Thai have no spaces, so there each
// character counts, as word processors do.
func Count(src string) (n int) {
	for _, t := range Blocks(src) {
		in := false
		for _, r := range t {
			switch {
			case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai):
				n++
				in = false
			case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || in && (r == '\'' || r == '’' || r == '-' || r == '.' || r == ','):
				if !in {
					n++
				}
				in = true
			default:
				in = false
			}
		}
	}
	return
}

func (d *Desk) file(dir, ch string) string { return filepath.Join(dir, "chapters", ch+".html") }

func (d *Desk) Text(id, ch string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.get(id)
	if err != nil {
		return "", err
	}
	if n.chapter(ch) == nil {
		return "", errChapter
	}
	b, err := os.ReadFile(d.file(d.dirs[id], ch))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(b), err
}

// SetText saves a chapter. The text it replaces is kept as an older version
// every few minutes, or always when keep is set.
func (d *Desk) SetText(id, ch, src string, keep bool) (Novel, error) {
	src, err := Clean(src)
	if err != nil {
		return Novel{}, err
	}
	return d.change(id, func(dir string, n *Novel) error {
		c := n.chapter(ch)
		if c == nil {
			return errChapter
		}
		p := d.file(dir, ch)
		old, err := os.ReadFile(p)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if string(old) == src {
			return nil
		}
		if len(Blocks(string(old))) > 0 {
			if err := d.snapshot(dir, ch, old, keep); err != nil {
				return err
			}
		}
		if err := store.SaveBytes(p, []byte(src)); err != nil {
			return err
		}
		c.Words, c.Edited = Count(src), d.now().UnixMilli()
		return nil
	})
}

type Version struct {
	ID    string `json:"id"`
	At    int64  `json:"at"`
	Words int    `json:"words"`
}

func (d *Desk) versions(dir, ch string) []int64 {
	l, _ := os.ReadDir(filepath.Join(dir, "versions", ch))
	var out []int64
	for _, e := range l {
		if s, ok := strings.CutSuffix(e.Name(), ".html"); ok {
			if t, err := strconv.ParseInt(s, 10, 64); err == nil {
				out = append(out, t)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] > out[j] })
	return out
}

func (d *Desk) versionFile(dir, ch string, at int64) string {
	return filepath.Join(dir, "versions", ch, strconv.FormatInt(at, 10)+".html")
}

func (d *Desk) snapshot(dir, ch string, text []byte, always bool) error {
	l, now := d.versions(dir, ch), d.now()
	if len(l) > 0 {
		if !always && now.Sub(time.UnixMilli(l[0])) < keepEvery {
			return nil
		}
		if b, err := os.ReadFile(d.versionFile(dir, ch, l[0])); err == nil && bytes.Equal(b, text) {
			return nil
		}
	}
	if err := store.SaveBytes(d.versionFile(dir, ch, now.UnixMilli()), text); err != nil {
		return err
	}
	// Past the limit, the version closest in time to its neighbour goes first,
	// so old drafts stay available, only further apart.
	for l = d.versions(dir, ch); len(l) > keepMost; l = d.versions(dir, ch) {
		best := len(l) - 2
		for i := 5; i < len(l)-1; i++ {
			if l[i]-l[i+1] < l[best]-l[best+1] {
				best = i
			}
		}
		if err := os.Remove(d.versionFile(dir, ch, l[best])); err != nil {
			return err
		}
	}
	return nil
}

func (d *Desk) Versions(id, ch string) ([]Version, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.get(id)
	if err != nil {
		return nil, err
	}
	if n.chapter(ch) == nil {
		return nil, errChapter
	}
	out := []Version{}
	for _, at := range d.versions(d.dirs[id], ch) {
		b, _ := os.ReadFile(d.versionFile(d.dirs[id], ch, at))
		out = append(out, Version{strconv.FormatInt(at, 10), at, Count(string(b))})
	}
	return out, nil
}

func (d *Desk) Version(id, ch, v string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.get(id)
	if err != nil {
		return "", err
	}
	at, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n.chapter(ch) == nil {
		return "", errChapter
	}
	b, err := os.ReadFile(d.versionFile(d.dirs[id], ch, at))
	return string(b), err
}

// Find lists the chapters that mention any of the words.
type Hit struct {
	Ch   string `json:"ch"`
	N    int    `json:"n"`
	Text string `json:"text"`
}

func (d *Desk) Find(id string, words []string) ([]Hit, error) {
	n, err := d.Get(id)
	if err != nil {
		return nil, err
	}
	out := []Hit{}
	for _, c := range n.Chapters {
		if c.Deleted {
			continue
		}
		src, err := d.Text(id, c.ID)
		if err != nil {
			return nil, err
		}
		h := Hit{Ch: c.ID}
		for _, t := range Blocks(src) {
			low := strings.ToLower(t)
			for _, w := range words {
				if w = strings.ToLower(clean(w)); w == "" {
					continue
				}
				k := strings.Count(low, w)
				if h.N += k; k > 0 && h.Text == "" {
					i := strings.Index(low, w)
					h.Text = around(t, len([]rune(low[:i])))
				}
			}
		}
		if h.N > 0 {
			out = append(out, h)
		}
	}
	return out, nil
}

func around(t string, at int) string {
	r := []rune(t)
	a, b := max(0, at-40), min(len(r), at+80)
	if a > b {
		a = 0
	}
	return strings.TrimSpace(string(r[a:b]))
}
