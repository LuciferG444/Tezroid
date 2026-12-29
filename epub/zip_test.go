package epub

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"

	"tezreader/rules"
)

func inner(t *testing.T, title string) string {
	d, _ := os.ReadFile(build(t, map[string]string{
		"META-INF/container.xml": strings.ReplaceAll(cont, "OEBPS/", ""),
		"c.opf":                  `<package><metadata><title>` + title + `</title></metadata><manifest><item id="a" href="a.html" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="a"/></spine></package>`,
		"a.html":                 `<p>` + title + ` text</p>`,
	}))
	return string(d)
}

func open(t *testing.T, p string) *Book {
	t.Helper()
	b, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	return b
}

func TestZipWithBooks(t *testing.T) {
	one := open(t, build(t, map[string]string{"x/n.epub": inner(t, "One"), "__MACOSX/x/._n.epub": "junk", "read me.txt": "hi"}))
	if one.Title != "One" || !strings.HasSuffix(one.Path, "|x/n.epub") {
		t.Fatal(one.Title, one.Path)
	}
	if again := open(t, one.Path); again.ID != one.ID {
		t.Fatal("reopening gave another identity")
	}
	p := build(t, map[string]string{"Novel 10.epub": inner(t, "Ten"), "Novel 2.epub": inner(t, "Two")})
	_, err := Open(p)
	var m *Many
	if !errors.As(err, &m) || strings.Join(m.Names, ",") != "Novel 2.epub,Novel 10.epub" {
		t.Fatal(err, m)
	}
	if b := open(t, p+"|Novel 10.epub"); b.Title != "Ten" {
		t.Fatal(b.Title)
	}
	if _, err := Open(p + "|gone.epub"); err == nil {
		t.Fatal("opened a missing book")
	}
}

func TestZippedFolder(t *testing.T) {
	b := open(t, build(t, map[string]string{
		"My Book/META-INF/container.xml": strings.ReplaceAll(cont, "OEBPS/", ""),
		"My Book/c.opf":                  `<package><metadata><title>F</title></metadata><manifest><item id="a" href="a.html" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="a"/></spine></package>`,
		"My Book/a.html":                 `<p>x</p>`, "other.txt": "no",
	}))
	out := filepath.Join(t.TempDir(), "o.epub")
	if err := b.Export(out, func(int) map[int]Edit { return nil }, rules.New(nil), func(s string, _ int) string { return s }, "", nil, nil); err != nil {
		t.Fatal(err)
	}
	o := open(t, out)
	if o.Title != "F" || !o.Has("a.html") || o.Has("other.txt") {
		t.Fatal(o.Title)
	}
}

func TestLooseChapters(t *testing.T) {
	gbk, _ := simplifiedchinese.GBK.NewEncoder().String("第一章 开始\n\n萧炎笑了。")
	p := build(t, map[string]string{
		"n/Chapter 10.txt":   "Ten <b> & more\r\n\r\nSecond line",
		"n/Chapter 2.txt":    gbk,
		"n/Chapter 3#a.html": `<p>Three<br>x<img src="i/p 1.png"></p>`,
		"n/i/p 1.png":        "png",
	})
	b := open(t, p)
	if len(b.Spine) != 3 || b.TOC[0].Title != "Chapter 2" || b.TOC[1].Title != "Chapter 3#a" || b.TOC[2].Title != "Chapter 10" || b.Title != "b" {
		t.Fatalf("%q %+v", b.Title, b.TOC)
	}
	a, _ := b.Paragraphs(0)
	c, _ := b.Paragraphs(2)
	if strings.Join(a, "|") != "第一章 开始|萧炎笑了。" || strings.Join(c, "|") != "Ten <b> & more|Second line" {
		t.Fatal(a, c)
	}
	if h, _, _ := b.View(1, nil, rules.New(nil)); !strings.Contains(h, "/n/i/p%201.png") || !b.Has("n/i/p 1.png") {
		t.Fatal(h)
	}
	if open(t, p).ID != b.ID {
		t.Fatal("identity is not stable")
	}
	out := filepath.Join(t.TempDir(), "o.epub")
	if err := b.Export(out, func(int) map[int]Edit { return nil }, rules.New(nil), func(s string, _ int) string { return s }, "", nil, nil); err != nil {
		t.Fatal(err)
	}
	o := open(t, out)
	if o.Title != "b" || len(o.Spine) != 3 {
		t.Fatal(o.Title)
	}
	for _, s := range o.Spine {
		d, _ := o.Read(s.Path)
		wellFormed(t, string(d))
	}
	if dst := os.Getenv("LOOSE_OUT"); dst != "" {
		d, _ := os.ReadFile(out)
		os.WriteFile(dst, d, 0o600)
	}
}

func TestWholeNovelInOneText(t *testing.T) {
	var s strings.Builder
	for i := range 40 {
		s.WriteString("Chapter " + string(rune('1'+i%9)) + ": Start\n")
		s.WriteString(strings.Repeat("Some words here in a line of the story, part of the plan.\n", 90))
	}
	b := open(t, build(t, map[string]string{"novel.txt": s.String()}))
	if len(b.Spine) != 40 || b.TOC[2].Title != "Chapter 3: Start" {
		t.Fatal(len(b.Spine), b.TOC[:3])
	}
}

func TestZipWithoutNovel(t *testing.T) {
	if _, err := Open(build(t, map[string]string{"a.exe": "x"})); err == nil || !strings.Contains(err.Error(), "no novel") {
		t.Fatal(err)
	}
}
