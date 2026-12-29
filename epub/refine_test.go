package epub

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tezreader/rules"
)

func bare(t *testing.T, version, extra string, bodies ...string) *Book {
	t.Helper()
	files := map[string]string{"META-INF/container.xml": cont}
	man, spine := extra, ""
	for i, x := range bodies {
		n := fmt.Sprintf("p%03d.xhtml", i)
		files["OEBPS/"+n] = `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Book</title></head><body>` + x + `</body></html>`
		man += `<opf:item id="i` + n + `" href="` + n + `" media-type="application/xhtml+xml"/>`
		spine += `<opf:itemref idref="i` + n + `"/>`
	}
	files["OEBPS/c.opf"] = `<?xml version="1.0"?><opf:package version="` + version + `" xmlns:opf="http://www.idpf.org/2007/opf"><opf:metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title id="t">Book</dc:title><dc:creator>A</dc:creator><dc:creator>B</dc:creator><dc:description>&lt;p&gt;One &amp;amp; two.&lt;/p&gt;&lt;p&gt;Three&lt;/p&gt;</dc:description></opf:metadata><opf:manifest>` + man + `</opf:manifest><opf:spine>` + spine + `</opf:spine></opf:package>`
	b, err := Open(build(t, files))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	return b
}

func list(toc []TOC) string {
	var s []string
	for _, t := range toc {
		s = append(s, fmt.Sprintf("%d:%d:%d %s", t.Level, t.Ch, t.Block, t.Title))
	}
	return strings.Join(s, "|")
}

func TestFindChapters(t *testing.T) {
	p := "<p>He walked on for a long time and said nothing.</p>"
	for name, c := range map[string]struct {
		in   []string
		want string
	}{
		"one file": {[]string{"<p>By me</p>" + p + p + "<p>Chapter 1</p><p>The Fall</p>" + p + "<p>Chapter 2: Rise</p>" + p + "<p>Chapter 3 was the best part of the book, he thought.</p>" + p + "<p><b>Chapter 3</b></p>" + p},
			"0:0:0 Beginning|0:0:3 Chapter 1: The Fall|0:0:6 Chapter 2: Rise|0:0:10 Chapter 3"},
		"contents page": {[]string{"<p>Chapter 1</p><p>Chapter 2</p><p>Chapter 3</p><p>Chapter 4</p>", "<h1>Book</h1><h2>Chapter 1</h2><p>Chapter 1</p>" + p, "<h1>Book</h1><h2>Chapter 2</h2>" + p, p + p, "<h1>Book</h1><h2>Side story</h2>" + p, "<h1>Book</h1><h2>Chapter 3</h2>" + p},
			"0:0:0 Beginning|0:1:1 Chapter 1|0:2:1 Chapter 2|0:4:1 Side story|0:5:1 Chapter 3"},
		"volumes":  {[]string{"<h1>Volume 1</h1><h2>Chapter 1</h2>" + p + "<h2>Chapter 2</h2>" + p, "<h1>Volume 2</h1><h2>Chapter 1</h2>" + p}, "0:0:0 Volume 1|1:0:1 Chapter 1|1:0:3 Chapter 2|0:1:0 Volume 2|1:1:1 Chapter 1"},
		"headings": {[]string{"<h2>Dawn</h2>" + p, "<h2>Noon</h2>" + p + "<h3>Later</h3>" + p}, "0:0:0 Dawn|0:1:0 Noon|1:1:2 Later"},
		"nothing":  {[]string{p + p, "<p>The lake</p>" + p}, "0:0:0 Section 1|0:1:0 The lake"},
		"chinese":  {[]string{"<p>第一章 开始</p><p>他走了。</p><p>第二章 结束</p><p>他来了。</p>"}, "0:0:0 第一章 开始|0:0:2 第二章 结束"},
	} {
		b := bare(t, "2.0", "", c.in...)
		if !b.NoTOC || b.About != "One & two.\nThree" {
			t.Error(name, b.NoTOC, b.About)
		}
		if got := list(b.FindChapters()); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
}

func TestExportRefined(t *testing.T) {
	jpg := filepath.Join(t.TempDir(), "c.jpg")
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 6)), nil)
	_ = os.WriteFile(jpg, buf.Bytes(), 0o600)
	title, author, about := "New & <b>", "C", "Line one\nLine two"
	toc := []TOC{{Title: "Part <1>", Ch: 0}, {Title: "One", Ch: 0, Block: 2, Level: 1}, {Title: "Two", Ch: 1, Level: 1}, {Title: "End", Ch: 1, Block: 1}}
	for _, v := range []string{"2.0", "3.0"} {
		b := bare(t, v, "", "<p>a</p><p>Read it on site.com</p><p>c</p>", "<p>d</p><p>e</p>")
		o := &Outline{Refined: Refined{Title: &title, Author: &author, About: &about, TOC: toc, Cover: true}, Cover: jpg}
		dst := filepath.Join(t.TempDir(), "o.epub")
		m := rules.New([]rules.Rule{{ID: "1", Find: "read it on", Cut: true, Line: true}})
		if err := b.Export(dst, func(int) map[int]Edit { return nil }, m, func(s string, _ int) string { return s }, "", nil, o); err != nil {
			t.Fatal(err)
		}
		// Twice, as an exported book may be refined again.
		for range 2 {
			x, err := Open(dst)
			if err != nil {
				t.Fatal(err)
			}
			opf, _ := x.Read("OEBPS/c.opf")
			wellFormed(t, string(opf))
			ch, _ := x.Read("OEBPS/p000.xhtml")
			wellFormed(t, string(ch))
			if strings.Contains(string(ch), "site.com") || x.Title != title || x.Author != "C" || x.About != "Line one\nLine two" && x.About != "Line one Line two" || x.Type(x.Cover) != "image/jpeg" || !x.Has(x.Cover) {
				t.Errorf("%s: %q %q %q %q\n%s", v, x.Title, x.Author, x.About, x.Cover, ch)
			}
			var s []string
			for _, e := range x.TOC {
				s = append(s, fmt.Sprint(e.Level, e.Title, e.Ch, e.Frag))
			}
			if g := strings.Join(s, "|"); g != "0Part <1>0|1One0tez-ch-2|1Two1|0End1tez-ch-1" {
				t.Error(v, g)
			}
			next := filepath.Join(t.TempDir(), "p.epub")
			o2 := &Outline{Refined: Refined{TOC: x.TOC}}
			if err := x.Export(next, func(int) map[int]Edit { return nil }, rules.New(nil), func(s string, _ int) string { return s }, "", nil, o2); err != nil {
				t.Fatal(err)
			}
			x.Close()
			dst = next
		}
	}
}
