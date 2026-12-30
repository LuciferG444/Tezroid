package epub

import (
	"bytes"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"

	"tezreader/pdf"
)

// Refined holds what the reader changed about a book itself. Nil means "as in
// the file".
type Refined struct {
	Title  *string `json:"title,omitempty"`
	Author *string `json:"author,omitempty"`
	About  *string `json:"about,omitempty"`
	TOC    []TOC   `json:"toc,omitempty"`
	Cover  bool    `json:"cover,omitempty"` // a picture of the reader's own
	Bold   string  `json:"bold,omitempty"`  // see BoldOff
}

func (r Refined) Empty() bool {
	return r.Title == nil && r.Author == nil && r.About == nil && len(r.TOC) == 0 && !r.Cover && r.Bold == ""
}

// Meta is what the file itself says.
type Meta struct {
	Title  string `json:"title"`
	Author string `json:"author"`
	About  string `json:"about"`
	TOC    []TOC  `json:"toc"`
}

// Refine puts the reader's changes over what the file says.
func (b *Book) Refine(r Refined) {
	b.File = Meta{b.Title, b.Author, b.About, b.TOC}
	b.Own = r
	if r.Title != nil {
		b.Title = *r.Title
	}
	if r.Author != nil {
		b.Author = *r.Author
	}
	if r.About != nil {
		b.About = *r.About
	}
	if len(r.TOC) > 0 {
		b.TOC = nil
		for _, t := range r.TOC {
			if t.Ch >= 0 && t.Ch < len(b.Spine) {
				b.TOC = append(b.TOC, t)
			}
		}
	}
}

var hasMarkup = regexp.MustCompile(`(?i)</?[a-z][^<>]*>|&(#\w+|[a-z]\w+);`)

// PlainText turns a description, which may hold HTML, into plain paragraphs.
func PlainText(s string) string {
	if hasMarkup.MatchString(s) {
		doc, err := ParseHTML([]byte(s))
		if err != nil {
			return ""
		}
		var o strings.Builder
		var walk func(n *html.Node)
		walk = func(n *html.Node) {
			switch {
			case n.Type == html.TextNode:
				o.WriteString(strings.ReplaceAll(n.Data, "\n", " "))
			case n.Data == "br":
				o.WriteByte('\n')
			case n.Data == "script" || n.Data == "style":
				return
			}
			if isBlock(n) {
				o.WriteByte('\n')
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
			if isBlock(n) {
				o.WriteByte('\n')
			}
		}
		walk(doc)
		s = o.String()
	}
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = Squash(l); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

/* ---------- finding chapters ---------- */

var (
	bareNum   = regexp.MustCompile(`(?i)^\s*((chapter|volume|book|part|episode|act)\s+[\w-]+|第\s*\S+\s*[章回节卷話话])\s*[:.\-–—]?\s*$`)
	volume    = regexp.MustCompile(`(?i)^\s*((volume|book|part|act)\s+[\w-]+|第\s*\S+\s*卷)`)
	unfinish  = regexp.MustCompile(`[.!?…。！？,;"”’」』]\s*$`)
	headClass = regexp.MustCompile(`(?i)chap|title|head`)
)

type mark struct {
	TOC
	tag int  // 1 to 6 for a heading element
	num bool // it reads like "Chapter 12"
}

type scanned struct {
	marks  []mark
	title  string // of the page, from its head
	first  string // its first line, if that can be a title
	paras  int
	images bool
}

// JoinTitle puts a chapter number and the name on the next line together.
func JoinTitle(a, b string) string { return strings.TrimRight(a, " :.-–—") + ": " + b }

func (b *Book) scan(ch int) (s scanned) {
	data, err := b.Read(b.Spine[ch].Path)
	if err != nil {
		return
	}
	doc, err := ParseHTML(data)
	if err != nil {
		return
	}
	return scanDoc(doc, ch)
}

func scanDoc(doc *html.Node, ch int) (s scanned) {
	Walk(doc, func(n *html.Node) bool {
		if n.Data == "title" && s.title == "" {
			s.title = Squash(Text(n))
		}
		s.images = s.images || n.Data == "img" || n.Data == "image"
		return true
	})
	bl := Blocks(doc)
	s.paras = len(bl)
	text := make([]string, len(bl))
	tag := make([]int, len(bl))
	strong := make([]bool, len(bl))
	for i, n := range bl {
		if text[i] = Squash(Text(n)); len(text[i]) > 500 {
			text[i] = text[i][:500] // too long for a title anyway
			continue
		}
		for p := n; p != nil && p.Data != "body"; p = p.Parent {
			if len(p.Data) == 2 && p.Data[0] == 'h' && p.Data[1] >= '1' && p.Data[1] <= '6' {
				tag[i] = int(p.Data[1] - '0')
				break
			}
		}
		strong[i] = headClass.MatchString(Attr(n, "class")) || allBold(n)
	}
	isNum := func(i int) bool {
		t := text[i]
		return len([]rune(t)) <= 110 && pdf.Chapter.MatchString(t) && (tag[i] > 0 || !unfinish.MatchString(t) && (strong[i] || len([]rune(t)) <= 80))
	}
	num := make([]bool, len(bl))
	for i := range bl {
		num[i] = isNum(i)
	}
	// Four or more in a row are a contents page, not chapters.
	for i := 0; i < len(bl); {
		k, n := i, 0
		for k < len(bl) && (num[k] || text[k] == "") {
			if num[k] && (k == i || !strings.EqualFold(text[k], text[k-1])) {
				n++
			}
			k++
		}
		if n >= 4 {
			for x := i; x < k; x++ {
				num[x], tag[x], strong[x] = false, 0, false
			}
		}
		i = max(k, i+1)
	}
	for i := 0; i < len(bl); i++ {
		t := text[i]
		if t == "" || !num[i] && (tag[i] == 0 || tag[i] > 3 || len([]rune(t)) > 160) {
			continue
		}
		m := mark{TOC{Title: t, Ch: ch, Block: i}, tag[i], num[i]}
		// The same line again, as a heading and as text.
		if k := len(s.marks) - 1; k >= 0 && i-s.marks[k].Block <= 4 && strings.EqualFold(t, s.marks[k].Title) {
			continue
		}
		if bareNum.MatchString(t) {
			for k := i + 1; k < len(bl) && k <= i+2; k++ {
				if x := text[k]; x != "" {
					l := len([]rune(x))
					if !num[k] && l <= 90 && (tag[k] > 0 || !unfinish.MatchString(x) && (strong[k] || l <= 50 && title(x))) {
						m.Title = JoinTitle(t, x)
						i = k
					}
					break
				}
			}
		}
		s.marks = append(s.marks, m)
	}
	for i := range bl {
		if t := text[i]; t != "" {
			if len([]rune(t)) <= 80 && (strong[i] || !unfinish.MatchString(t)) {
				s.first = t
			}
			break
		}
	}
	return
}

// title reports whether most words of a short line start with a capital.
func title(s string) bool {
	up, all := 0, 0
	for _, w := range strings.Fields(s) {
		r := []rune(w)[0]
		if !unicode.IsLetter(r) || len([]rune(w)) < 4 && all > 0 {
			continue
		}
		if all++; !unicode.IsLower(r) {
			up++
		}
	}
	return all > 0 && up*3 >= all*2
}

func allBold(n *html.Node) bool {
	bold, other := false, false
	var walk func(*html.Node, bool)
	walk = func(x *html.Node, in bool) {
		in = in || x.Data == "b" || x.Data == "strong"
		if x.Type == html.TextNode && !blank(x.Data) {
			bold, other = bold || in, other || !in
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c, in)
		}
	}
	walk(n, false)
	return bold && !other
}

// FindChapters works out a table of contents from the text.
func (b *Book) FindChapters() []TOC {
	docs := make([]scanned, len(b.Spine))
	each(len(docs), func(i int) { docs[i] = b.scan(i) })

	nums, byTag, texts, titles := 0, map[int]int{}, map[string]int{}, map[string]int{}
	for _, d := range docs {
		titles[d.title]++
		for _, m := range d.marks {
			if m.num {
				nums++
			} else {
				texts[m.Title]++
			}
		}
	}
	// A line that stands in many files is the name of the book.
	often := func(t string) bool { return texts[t] > 2 && texts[t]*5 > len(docs) }
	for _, d := range docs {
		for _, m := range d.marks {
			if !m.num && !often(m.Title) {
				byTag[m.tag]++
			}
		}
	}
	top := 0
	for t := 1; t <= 3 && top == 0; t++ {
		if byTag[t] >= 2 {
			top = t
		}
	}
	var out []mark
	for i, d := range docs {
		n := len(out)
		has := slices.ContainsFunc(d.marks, func(m mark) bool { return m.num })
		for _, m := range d.marks {
			switch {
			case m.num:
			case often(m.Title):
				continue
			case nums >= 2:
				// Named chapters among numbered ones, such as a side story.
				if has || m.Block > 2 || m.tag > 2 {
					continue
				}
			case top == 0 || m.tag > top+1:
				continue
			}
			out = append(out, m)
		}
		if len(out) > n || nums >= 2 || top > 0 && byTag[top]*3 > len(docs) || d.paras == 0 {
			continue
		}
		t := d.first
		if d.title != "" && titles[d.title] == 1 && !strings.EqualFold(d.title, b.Title) {
			t = d.title
		}
		if t == "" {
			t = "Section " + strconv.Itoa(i+1)
		}
		out = append(out, mark{TOC: TOC{Title: t, Ch: i}})
	}
	// Running heads repeat the title of a chapter in each of its files.
	out = slices.CompactFunc(out, func(a, b mark) bool { return strings.EqualFold(a.Title, b.Title) })
	vols, chs := 0, 0
	for _, m := range out {
		if volume.MatchString(m.Title) {
			vols++
		} else if m.num {
			chs++
		}
	}
	toc := []TOC{}
	before := 0
	if len(out) > 0 {
		for i := 0; i < out[0].Ch; i++ {
			before += docs[i].paras
		}
		before += out[0].Block
	}
	if before >= 3 || len(out) == 0 {
		toc = append(toc, TOC{Title: "Beginning"})
	}
	in := false
	for _, m := range out {
		if vols > 0 && chs > vols {
			if volume.MatchString(m.Title) {
				in = true
			} else if in {
				m.Level = 1
			}
		} else if nums < 2 && top > 0 && m.tag > top {
			m.Level = 1
		}
		toc = append(toc, m.TOC)
	}
	return toc
}

// Pictures lists pictures from the start of the book, one of which may do as
// a cover.
func (b *Book) Pictures() []string {
	out := []string{}
	for i := 0; i < len(b.Spine) && i < 8 && len(out) < 8; i++ {
		data, err := b.Read(b.Spine[i].Path)
		if err != nil {
			continue
		}
		doc, err := ParseHTML(data)
		if err != nil {
			continue
		}
		Walk(doc, func(n *html.Node) bool {
			src := ""
			switch n.Data {
			case "img":
				src = Attr(n, "src")
			case "image":
				src = Attr(n, "href")
			}
			if src != "" && !strings.Contains(src, ":") && len(out) < 8 {
				p := b.Resolve(b.Spine[i].Path, src)
				if t, ok := SafeImage(p); ok && t != "image/svg+xml" && b.Has(p) && !slices.Contains(out, p) {
					out = append(out, p)
				}
			}
			return true
		})
	}
	return out
}

/* ---------- writing it into a new EPUB ---------- */

// Outline is what an exported book says about itself.
type Outline struct {
	Refined
	Cover string // a JPEG file, or ""
}

const (
	coverName = "tez-cover.jpg"
	ncxName   = "tez-toc.ncx"
	navName   = "tez-nav.xhtml"
	anchorID  = "tez-ch-"
)

func (b *Book) beside(name string) string { return path.Join(path.Dir(b.OPF), name) }

// anchors puts a link target at every chapter that starts inside a file.
func (o *Outline) anchors(ch int, blocks []*html.Node) {
	if o == nil {
		return
	}
	for _, t := range o.TOC {
		if t.Ch == ch && t.Block > 0 && t.Block < len(blocks) {
			a := element("a")
			SetAttr(a, "id", anchorID+strconv.Itoa(t.Block))
			if t.Block > 4 || slices.ContainsFunc(o.TOC, func(x TOC) bool { return x.Ch == ch && x.Block < t.Block }) {
				s := strings.TrimRight(strings.TrimSpace(Attr(blocks[t.Block], "style")), ";")
				if s != "" {
					s += ";"
				}
				SetAttr(blocks[t.Block], "style", s+"page-break-before:always;break-before:page") // as in the app
			}
			blocks[t.Block].InsertBefore(a, blocks[t.Block].FirstChild)
		}
	}
}

func (o *Outline) starts(ch int) bool {
	return o != nil && slices.ContainsFunc(o.TOC, func(t TOC) bool { return t.Ch == ch && t.Block > 0 })
}

func (b *Book) href(from string, t TOC) string {
	h := relative(path.Dir(from), b.Spine[t.Ch].Path)
	if t.Block > 0 {
		return h + "#" + anchorID + strconv.Itoa(t.Block)
	}
	if t.Frag != "" {
		return h + "#" + t.Frag
	}
	return h
}

func (b *Book) navList(from string, toc []TOC) string {
	// Entries are grouped by hand: an <ol> opens under its parent when needed.
	var o strings.Builder
	var write func(i, level int) int
	write = func(i, level int) int {
		o.WriteString("<ol>")
		for i < len(toc) && toc[i].Level >= level {
			o.WriteString(`<li><a href="` + escape(b.href(from, toc[i])) + `">` + escape(toc[i].Title) + `</a>`)
			at := toc[i].Level
			if i++; i < len(toc) && toc[i].Level > at {
				i = write(i, toc[i].Level)
			}
			o.WriteString("</li>\n")
		}
		o.WriteString("</ol>")
		return i
	}
	if len(toc) > 0 {
		for i := 0; i < len(toc); {
			i = write(i, 0)
		}
	}
	return o.String()
}

func (b *Book) newNCX(o *Outline, from, title string) []byte {
	var s strings.Builder
	s.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1"><head><meta name="dtb:uid" content="` + escape(b.uid) + `"/><meta name="dtb:depth" content="1"/><meta name="dtb:totalPageCount" content="0"/><meta name="dtb:maxPageNumber" content="0"/></head><docTitle><text>` + escape(title) + `</text></docTitle><navMap>` + "\n")
	n := 0
	var write func(i, level int) int
	write = func(i, level int) int {
		for i < len(o.TOC) && o.TOC[i].Level >= level {
			n++
			t := o.TOC[i]
			s.WriteString(`<navPoint id="p` + strconv.Itoa(n) + `" playOrder="` + strconv.Itoa(n) + `"><navLabel><text>` + escape(t.Title) + `</text></navLabel><content src="` + escape(b.href(from, t)) + `"/>`)
			if i++; i < len(o.TOC) && o.TOC[i].Level > t.Level {
				i = write(i, o.TOC[i].Level)
			}
			s.WriteString("</navPoint>\n")
		}
		return i
	}
	for i := 0; i < len(o.TOC); {
		i = write(i, 0)
	}
	s.WriteString("</navMap></ncx>")
	return []byte(s.String())
}

func (b *Book) newNav(o *Outline, from string) []byte {
	return []byte(`<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>Contents</title></head><body><nav epub:type="toc"><h1>Contents</h1>` + b.navList(from, o.TOC) + `</nav></body></html>`)
}

// replaceNav puts the new list into the book's own contents page.
func (b *Book) replaceNav(nav *html.Node, o *Outline) error {
	l, err := html.ParseFragment(strings.NewReader(b.navList(b.NavPath, o.TOC)), element("nav"))
	if err != nil {
		return err
	}
	for c := nav.FirstChild; c != nil; {
		x := c.NextSibling
		if c.Data == "ol" || c.Data == "ul" {
			nav.RemoveChild(c)
		}
		c = x
	}
	for _, n := range l {
		nav.AppendChild(n)
	}
	return nil
}

var (
	metaEnd    = regexp.MustCompile(`</(?:[A-Za-z][\w.-]*:)?metadata\s*>`)
	opfVersion = regexp.MustCompile(`<(?:[A-Za-z][\w.-]*:)?package\b[^>]*\bversion\s*=\s*["']3`)
	spineTag   = regexp.MustCompile(`<(?:[A-Za-z][\w.-]*:)?spine\b`)
	coverProp  = regexp.MustCompile(`(\bproperties\s*=\s*["'][^"']*?)\s*\bcover-image\b`)
	coverMeta  = regexp.MustCompile(`<(?:[A-Za-z][\w.-]*:)?meta\b[^>]*\bname\s*=\s*["']cover["'][^>]*?(?:/>|>\s*</(?:[A-Za-z][\w.-]*:)?meta\s*>)`)
)

func setMeta(opf []byte, name, val string) []byte {
	re := regexp.MustCompile(`(?s)<((?:[A-Za-z][\w.-]*:)?` + name + `)\b([^>]*?)(?:/>|>.*?</(?:[A-Za-z][\w.-]*:)?` + name + `\s*>)`)
	end := metaEnd.FindIndex(opf)
	if end == nil {
		return opf
	}
	head, rest := opf[:end[0]], opf[end[0]:]
	done := false
	head = re.ReplaceAllFunc(head, func(m []byte) []byte {
		if done {
			return nil // further authors, as the new value names them all
		}
		done = true
		p := re.FindSubmatch(m)
		return []byte("<" + string(p[1]) + string(p[2]) + ">" + escape(val) + "</" + string(p[1]) + ">")
	})
	if !done {
		head = append(bytes.Clone(head), []byte(`<dc:`+name+` xmlns:dc="http://purl.org/dc/elements/1.1/">`+escape(val)+`</dc:`+name+">\n")...)
	}
	return append(bytes.Clone(head), rest...)
}

func insertAt(d []byte, at int, s string) []byte {
	return slices.Concat(d[:at], []byte(s), d[at:])
}

// refineOPF writes the outline into the package file. It also says which
// contents files must be added to the book.
func (b *Book) refineOPF(d []byte, o *Outline) (out []byte, addNav, addNCX bool) {
	if o.Title != nil {
		d = setMeta(d, "title", *o.Title)
	}
	if o.Author != nil {
		d = setMeta(d, "creator", *o.Author)
	}
	if o.About != nil {
		d = setMeta(d, "description", *o.About)
	}
	three := opfVersion.Match(d)
	items := ""
	if o.Cover != "" {
		d = coverMeta.ReplaceAll(coverProp.ReplaceAll(d, []byte("$1")), nil)
		p := ""
		if three {
			p = ` properties="cover-image"`
		}
		items += `<item id="tez-cover" href="` + coverName + `" media-type="image/jpeg"` + p + "/>\n"
		if m := metaEnd.FindIndex(d); m != nil {
			d = insertAt(d, m[0], `<`+prefix(d, m[0])+`meta name="cover" content="tez-cover"/>`+"\n")
		}
	}
	if len(o.TOC) > 0 {
		if addNav = three && b.NavPath == ""; addNav {
			items += `<item id="tez-nav" href="` + navName + `" media-type="application/xhtml+xml" properties="nav"/>` + "\n"
		}
		if addNCX = !three && b.NCXPath == ""; addNCX {
			items += `<item id="tez-ncx" href="` + ncxName + `" media-type="application/x-dtbncx+xml"/>` + "\n"
			if m := spineTag.FindIndex(d); m != nil {
				d = insertAt(d, m[1], ` toc="tez-ncx"`)
			}
		}
	}
	if m := manifestEnd.FindIndex(d); m != nil && items != "" {
		d = insertAt(d, m[0], strings.ReplaceAll(items, "<item", "<"+prefix(d, m[0])+"item"))
	}
	return d, addNav, addNCX
}

// prefix is the namespace prefix of the closing tag at i, such as "opf:".
func prefix(d []byte, i int) string {
	t := string(d[i+2 : min(len(d), i+60)])
	if k := strings.IndexAny(t, ":>"); k >= 0 && t[k] == ':' {
		return t[:k+1]
	}
	return ""
}
