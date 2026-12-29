package write

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Pic is a picture used in a novel.
type Pic struct{ File, Caption string }

// Heading is what readers see above a chapter.
func Heading(c Chapter, i int) string {
	if c.Title != "" {
		return c.Title
	}
	return fmt.Sprintf("Chapter %d", i+1)
}

const bookCSS = `body{margin:5%;line-height:1.5}h1,h2{text-align:center;line-height:1.25}h1{margin:2em 0 1.5em}
p{margin:0;text-indent:1.3em}h1+p,h2+p,hr+p,figure+p,blockquote+p{text-indent:0}p.center{text-align:center;text-indent:0}
hr{border:0;text-align:center;margin:1.4em 0}hr::before{content:"* * *"}figure{margin:1.2em 0;text-align:center}figure img{max-width:100%}
figcaption{font-size:.85em}.notes{margin-top:2.5em;font-size:.9em}.notes p{text-indent:0;margin:.5em 0}.title{text-align:center;margin-top:30%}.title p{text-indent:0}
nav ol{list-style:none;margin:0;padding:0}nav li{margin:.7em 0}nav a{color:inherit;text-decoration:none}`

// Export writes the novel as an EPUB. pic finds a picture by its id.
func (d *Desk) Export(id, dst string, pic func(string) (Pic, bool)) (err error) {
	n, err := d.Get(id)
	if err != nil {
		return err
	}
	type file struct {
		name, title string
		body        string
	}
	var files []file
	pics := map[string]Pic{}
	var order []string
	use := func(id string) (Pic, bool) {
		p, ok := pic(id)
		if ok && pics[id].File == "" {
			pics[id] = p
			order = append(order, id)
		}
		return p, ok
	}
	i := 0
	for _, c := range n.Chapters {
		if c.Deleted {
			continue
		}
		src, err := d.Text(id, c.ID)
		if err != nil {
			return err
		}
		h := Heading(c, i)
		i++
		if len(Blocks(src)) == 0 && !strings.Contains(src, "<figure") {
			continue
		}
		body, err := chapterBody(src, use)
		if err != nil {
			return err
		}
		files = append(files, file{fmt.Sprintf("chapter%d.xhtml", i), h, "<h1>" + html.EscapeString(h) + "</h1>\n" + body})
	}
	if len(files) == 0 {
		return errors.New("write something first. Every chapter is still empty")
	}
	e := html.EscapeString
	author := n.Author
	title := `<div class="title"><h1>` + e(n.Title) + `</h1>`
	if author != "" {
		title += `<p class="center">` + e(author) + `</p>`
	}
	title += `</div>`
	if p, ok := use(n.Cover); ok && n.Cover != "" && p.File != "" {
		title = `<figure><img src="pictures/` + n.Cover + `.jpg" alt="Cover"/></figure>` + title
	}
	files = append([]file{{"title.xhtml", n.Title, title}}, files...)

	tmp, err := os.CreateTemp(filepath.Dir(dst), ".tez-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		tmp.Close()
		if err != nil {
			os.Remove(tmp.Name())
		}
	}()
	zw := zip.NewWriter(tmp)
	put := func(name string, method uint16, data string) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err == nil {
			_, err = io.WriteString(w, data)
		}
		return err
	}
	var man, spine, nav, ncx strings.Builder
	for i, f := range files {
		fmt.Fprintf(&man, `<item id="c%d" href="%s" media-type="application/xhtml+xml"/>`+"\n", i, f.name)
		fmt.Fprintf(&spine, `<itemref idref="c%d"/>`, i)
		if i == 0 && len(files) > 2 {
			spine.WriteString(`<itemref idref="nav"/>`) // the contents page, after the title
		}
		if i > 0 {
			fmt.Fprintf(&nav, `<li><a href="%s">%s</a></li>`+"\n", f.name, e(f.title))
			fmt.Fprintf(&ncx, `<navPoint id="n%d" playOrder="%d"><navLabel><text>%s</text></navLabel><content src="%s"/></navPoint>`+"\n", i, i, e(f.title), f.name)
		}
	}
	meta := ""
	for _, p := range order {
		extra := ""
		if p == n.Cover {
			extra = ` properties="cover-image"`
			meta = `<meta name="cover" content="p-` + p + `"/>`
		}
		fmt.Fprintf(&man, `<item id="p-%s" href="pictures/%s.jpg" media-type="image/jpeg"%s/>`+"\n", p, p, extra)
	}
	creator := ""
	if author != "" {
		creator = "<dc:creator>" + e(author) + "</dc:creator>"
	}
	about := ""
	if n.About != "" {
		about = "<dc:description>" + e(n.About) + "</dc:description>"
	}
	const head = `<?xml version="1.0" encoding="utf-8"?>` + "\n"
	page := func(title, body string) string {
		return head + `<!DOCTYPE html>` + "\n" + `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>` + e(title) + `</title><link rel="stylesheet" type="text/css" href="book.css"/></head><body>` + body + `</body></html>`
	}
	uid := "urn:tezreader:" + n.ID
	parts := []struct {
		name   string
		method uint16
		data   string
	}{
		{"mimetype", zip.Store, "application/epub+zip"},
		{"META-INF/container.xml", zip.Deflate, head + `<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/book.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`},
		{"OEBPS/book.opf", zip.Deflate, head + `<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="uid">` + uid + `</dc:identifier><dc:title>` + e(n.Title) + `</dc:title>` + creator + about + `<dc:language>` + language(files[1].body) + `</dc:language><meta property="dcterms:modified">` + d.now().UTC().Format(time.RFC3339) + `</meta>` + meta + `</metadata><manifest>` + "\n" + `<item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/><item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/><item id="css" href="book.css" media-type="text/css"/>` + "\n" + man.String() + `</manifest><spine toc="ncx">` + spine.String() + `</spine></package>`},
		{"OEBPS/nav.xhtml", zip.Deflate, page(n.Title, `<nav epub:type="toc"><h1>Contents</h1><ol>`+nav.String()+`</ol></nav>`)},
		{"OEBPS/toc.ncx", zip.Deflate, head + `<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1"><head><meta name="dtb:uid" content="` + uid + `"/></head><docTitle><text>` + e(n.Title) + `</text></docTitle><navMap>` + ncx.String() + `</navMap></ncx>`},
		{"OEBPS/book.css", zip.Deflate, bookCSS},
	}
	for _, p := range parts {
		if err = put(p.name, p.method, p.data); err != nil {
			return err
		}
	}
	for _, f := range files {
		if err = put("OEBPS/"+f.name, zip.Deflate, page(f.title, f.body)); err != nil {
			return err
		}
	}
	for _, id := range order {
		b, e := os.ReadFile(pics[id].File)
		if e != nil {
			return e
		}
		if err = put("OEBPS/pictures/"+id+".jpg", zip.Store, string(b)); err != nil {
			return err
		}
	}
	if err = zw.Close(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}

// language is a plain guess from the script, enough for e-readers to pick fonts.
func language(s string) string {
	n := map[string]int{}
	for _, r := range s {
		switch {
		case r >= 0x0900 && r <= 0x097F:
			n["hi"]++
		case r >= 0x3040 && r <= 0x30FF:
			n["ja"] += 3
		case r >= 0x4E00 && r <= 0x9FFF:
			n["zh"]++
		case r >= 0xAC00 && r <= 0xD7AF:
			n["ko"]++
		case r >= 'a' && r <= 'z':
			n["en"]++
		}
	}
	best := "en"
	for _, l := range []string{"hi", "ja", "zh", "ko"} {
		if n[l]*2 > n[best] {
			best = l
		}
	}
	return best
}

func chapterBody(src string, use func(string) (Pic, bool)) (string, error) {
	ctx := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(src), ctx)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	var notes []string
	var out func(n *html.Node)
	out = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(html.EscapeString(n.Data))
			return
		}
		if n.Type != html.ElementNode {
			return
		}
		switch n.Data {
		case "br", "hr":
			b.WriteString("<" + n.Data + "/>")
			return
		case "sup":
			notes = append(notes, attr(n, "data-fn"))
			k := len(notes)
			fmt.Fprintf(&b, `<sup><a epub:type="noteref" id="r%d" href="#f%d">%d</a></sup>`, k, k, k)
			return
		case "figure":
			id := attr(n, "data-pic")
			if p, ok := use(id); ok {
				b.WriteString(`<figure><img src="pictures/` + id + `.jpg" alt="` + html.EscapeString(p.Caption) + `"/>`)
				if p.Caption != "" {
					b.WriteString("<figcaption>" + html.EscapeString(p.Caption) + "</figcaption>")
				}
				b.WriteString("</figure>\n")
			}
			return
		}
		b.WriteString("<" + n.Data)
		if c := attr(n, "class"); c != "" {
			b.WriteString(` class="` + html.EscapeString(c) + `"`)
		}
		b.WriteString(">")
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			out(c)
		}
		b.WriteString("</" + n.Data + ">")
		if n.Data == "p" || n.Data == "h2" {
			b.WriteString("\n")
		}
	}
	for _, n := range nodes {
		// Loose words between paragraphs still need a paragraph.
		loose := n.Type == html.TextNode && strings.TrimSpace(n.Data) != "" || n.Type == html.ElementNode && strings.Contains(" b i u s strong em sup ", " "+n.Data+" ")
		if loose {
			b.WriteString("<p>")
		}
		out(n)
		if loose {
			b.WriteString("</p>\n")
		}
	}
	if len(notes) > 0 {
		b.WriteString(`<div class="notes">`)
		for i, t := range notes {
			fmt.Fprintf(&b, `<p id="f%d" epub:type="footnote"><a href="#r%d">%d.</a> %s</p>`+"\n", i+1, i+1, i+1, html.EscapeString(t))
		}
		b.WriteString("</div>")
	}
	return b.String(), nil
}
