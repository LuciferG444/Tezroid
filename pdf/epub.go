package pdf

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"
	"unicode"
)

// IDPrefix starts the identifier of a converted book. The rest names the PDF,
// so its edits stay with it even if a later version converts it differently.
const IDPrefix = "urn:tezreader:pdf:"

// ID names a PDF by its contents.
func ID(data []byte) string {
	h := sha1.Sum(data)
	return hex.EncodeToString(h[:])[:16]
}

type section struct {
	title string
	level int
	paras []para
}

// Convert returns an EPUB. name is used when the PDF does not give its title.
func Convert(data []byte, name string) ([]byte, error) {
	d, err := read(data)
	if err != nil {
		return nil, err
	}
	ps, st := d.paragraphs()
	if len(ps) == 0 {
		return nil, errors.New("this PDF has no text or pictures that can be shown")
	}
	return pack(d, split(d, ps, st), ID(data), name)
}

func norm(s string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s))
}

// split cuts the text into chapters: at the bookmarks of the PDF, else at the
// chapter headings, else every few pages.
func split(d *doc, ps []para, st style) []section {
	start := map[int]section{} // by paragraph
	if len(d.marks) >= 2 {
		for _, m := range d.marks {
			at := -1
			for i, p := range ps {
				if p.page < m.page {
					continue
				}
				if p.page > m.page {
					if at < 0 {
						at = i
					}
					break
				}
				if at < 0 {
					at = i
				}
				if a, b := norm(p.text()), norm(m.title); a != "" && b != "" && len(a) < 200 && (strings.HasPrefix(a, b) || len(a) > 3 && strings.HasPrefix(b, a)) {
					at = i
					break
				}
			}
			if _, taken := start[at]; at >= 0 && !taken {
				start[at] = section{title: m.title, level: m.level}
			}
		}
	}
	if len(start) < 2 {
		clear(start)
		heads := map[int]string{}
		for i, p := range ps {
			if p.heading && Chapter.MatchString(p.text()) {
				heads[i] = p.text()
			}
		}
		if len(heads) < 2 {
			clear(heads)
			for i, p := range ps {
				if p.heading && (i == 0 || !ps[i-1].heading) {
					heads[i] = p.text()
				}
			}
			if len(heads) > len(d.pages) { // too many to be chapters
				clear(heads)
			}
		}
		if len(heads) >= 2 || len(d.pages) <= 25 {
			for i, t := range heads {
				start[i] = section{title: t}
			}
		} else {
			const step = 15
			next := 0
			for i, p := range ps {
				if p.page >= next {
					from := p.page / step * step
					start[i] = section{title: fmt.Sprintf("Pages %d to %d", from+1, min(from+step, len(d.pages)))}
					next = from + step
				}
			}
		}
	}
	var out []section
	for i, p := range ps {
		s, ok := start[i]
		if !ok && i == 0 {
			s, ok = section{title: "Beginning"}, true
		}
		if ok {
			out = append(out, s)
		}
		l := &out[len(out)-1]
		if ok && start[i].title != "" && p.img == nil && !p.heading && !strings.HasPrefix(s.title, "Pages ") {
			if strings.HasPrefix(norm(s.title), norm(p.text())) || strings.HasPrefix(norm(p.text()), norm(s.title)) && len(p.text()) < 120 {
				p.heading = true
			}
		}
		l.paras = append(l.paras, p)
	}
	return out
}

func inline(ss []span) string {
	var b strings.Builder
	for _, s := range ss {
		t := html.EscapeString(s.text)
		if strings.TrimSpace(t) == "" {
			b.WriteString(t)
			continue
		}
		if s.italic {
			t = "<i>" + t + "</i>"
		}
		if s.bold {
			t = "<b>" + t + "</b>"
		}
		b.WriteString(t)
	}
	t := b.String()
	for _, x := range []string{"</b><b>", "</i><i>"} {
		t = strings.ReplaceAll(t, x, "")
	}
	return t
}

var badTitle = regexp.MustCompile(`(?i)^(untitled.*|microsoft word.*|.*\.(docx?|pdf|indd|rtf|odt|txt)|document[0-9]*|title|[0-9a-f-]{20,})$`)

func pack(d *doc, secs []section, id, name string) ([]byte, error) {
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestSpeed) })
	var bad error
	put := func(n string, data []byte, how uint16) {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: how})
		if err == nil {
			_, err = w.Write(data)
		}
		if bad == nil {
			bad = err
		}
	}
	e := html.EscapeString
	put("mimetype", []byte("application/epub+zip"), zip.Store)
	put("META-INF/container.xml", []byte(`<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="book.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`), zip.Deflate)
	var man, spine, nav strings.Builder
	pics := 0
	for i, s := range secs {
		var b strings.Builder
		fmt.Fprintf(&b, `<?xml version="1.0" encoding="utf-8"?><!DOCTYPE html><html xmlns="http://www.w3.org/1999/xhtml"><head><title>%s</title></head><body>`, e(s.title))
		if len(s.paras) > 0 && s.paras[0].img == nil && !s.paras[0].heading && !strings.HasPrefix(s.title, "Pages ") && s.title != "Beginning" {
			fmt.Fprintf(&b, "<h2>%s</h2>\n", e(s.title))
		}
		for _, p := range s.paras {
			switch {
			case p.img != nil:
				pics++
				n := fmt.Sprintf("images/%d.jpg", pics)
				put(n, p.img, zip.Store)
				fmt.Fprintf(&man, `<item id="p%d" href="%s" media-type="image/jpeg"/>`, pics, n)
				fmt.Fprintf(&b, "<div><img src=\"%s\" alt=\"\"/></div>\n", n)
			case p.heading:
				fmt.Fprintf(&b, "<h2>%s</h2>\n", e(p.text()))
			default:
				fmt.Fprintf(&b, "<p>%s</p>\n", inline(p.spans))
			}
		}
		b.WriteString("</body></html>")
		n := fmt.Sprintf("c%04d.xhtml", i+1)
		put(n, []byte(b.String()), zip.Deflate)
		fmt.Fprintf(&man, `<item id="c%d" href="%s" media-type="application/xhtml+xml"/>`, i, n)
		fmt.Fprintf(&spine, `<itemref idref="c%d"/>`, i)
		fmt.Fprintf(&nav, `<li><a href="%s">%s</a></li>`, n, e(s.title))
	}
	put("contents.xhtml", []byte(`<?xml version="1.0" encoding="utf-8"?><!DOCTYPE html><html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>Contents</title></head><body><nav epub:type="toc"><ol>`+nav.String()+`</ol></nav></body></html>`), zip.Deflate)
	if d.cover != nil {
		put("images/cover.jpg", d.cover, zip.Store)
		man.WriteString(`<item id="cover" href="images/cover.jpg" media-type="image/jpeg" properties="cover-image"/>`)
	}
	title := d.title
	if len([]rune(title)) < 2 || badTitle.MatchString(title) {
		title = name
	}
	scan := ""
	if n := 0; len(d.pages) > 0 {
		for _, p := range d.pages {
			if p.chars < 30 {
				n++
			}
		}
		if n*5 >= len(d.pages)*4 {
			scan = `<meta name="tez-scan" content="1"/>`
		}
	}
	put("book.opf", []byte(`<?xml version="1.0" encoding="utf-8"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="id">`+IDPrefix+id+`</dc:identifier><dc:title>`+e(title)+`</dc:title><dc:creator>`+e(d.author)+`</dc:creator><dc:language>und</dc:language><meta property="dcterms:modified">2000-01-01T00:00:00Z</meta>`+scan+`</metadata><manifest><item id="nav" href="contents.xhtml" media-type="application/xhtml+xml" properties="nav"/>`+man.String()+`</manifest><spine>`+spine.String()+`</spine></package>`), zip.Deflate)
	if err := zw.Close(); bad == nil {
		bad = err
	}
	return out.Bytes(), bad
}
