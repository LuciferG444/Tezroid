package write

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tezreader/epub"
)

func desk(t *testing.T) (*Desk, *time.Time) {
	root := t.TempDir()
	d := New(func() string { return root })
	now := time.Date(2026, 5, 1, 10, 0, 0, 0, time.Local)
	d.now = func() time.Time { return now }
	return d, &now
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		`<p style="x" onclick="y">Hi <span>there</span></p>`:                     `<p>Hi there</p>`,
		`<div><p class="MsoNormal">a</p><script>x</script></div>`:                `<p>a</p>`,
		`<p class="center">a<sup data-fn="n &amp; m">1</sup></p>`:                `<p class="center">a<sup data-fn="n &amp; m"></sup></p>`,
		`<figure data-pic="q1" contenteditable="false"><img src="x"></figure>`:   `<figure data-pic="q1"></figure>`,
		`<p>x<sup>2</sup> <a href="javascript:1">y</a><img src=x onerror=1></p>`: `<p>x2 y</p>`,
	} {
		if got, err := Clean(in); err != nil || got != want {
			t.Errorf("%s\n got %s\nwant %s %v", in, got, want, err)
		}
	}
}

func TestCount(t *testing.T) {
	if n := Count(`<p>Don’t stop, twenty-one 3.5!</p><p>one<br>two</p><p>你好吗</p>`); n != 9 {
		t.Fatal(n)
	}
}

func TestNovel(t *testing.T) {
	d, now := desk(t)
	n, err := d.Create("  My: Tale ", "Me")
	ok(t, err)
	c1 := n.Chapters[0].ID
	n, err = d.SetText(n.ID, c1, "<p>one two three</p>", false)
	ok(t, err)
	if n.Words() != 3 || n.Day.Start != 0 {
		t.Fatalf("%+v", n)
	}
	// A quick change keeps one older version, a later one adds another.
	_, err = d.SetText(n.ID, c1, "<p>one two three four</p>", false)
	ok(t, err)
	*now = now.Add(time.Minute)
	_, err = d.SetText(n.ID, c1, "<p>five</p>", false)
	ok(t, err)
	if v, _ := d.Versions(n.ID, c1); len(v) != 1 || v[0].Words != 3 {
		t.Fatalf("%+v", v)
	}
	*now = now.Add(24 * time.Hour)
	n, err = d.SetText(n.ID, c1, "<p>five six</p>", false)
	ok(t, err)
	v, _ := d.Versions(n.ID, c1)
	if len(v) != 2 || n.Day.Start != 1 || n.Words() != 2 {
		t.Fatalf("%+v %+v", v, n)
	}
	if s, _ := d.Version(n.ID, c1, v[1].ID); s != "<p>one two three</p>" {
		t.Fatal(s)
	}
	// Deleting a chapter never deletes its words, nor today's count.
	yes, no := true, false
	n, err = d.SetChapter(n.ID, c1, nil, &yes)
	ok(t, err)
	if n.Words() != 0 || n.Words()-n.Day.Start != 1 {
		t.Fatal(n.Words(), n.Day)
	}
	n, err = d.SetChapter(n.ID, c1, nil, &no)
	ok(t, err)
	n, c2, err := d.AddChapter(n.ID, c1)
	ok(t, err)
	n, err = d.Order(n.ID, []string{c2, c1})
	ok(t, err)
	if n.Chapters[0].ID != c2 {
		t.Fatal("order")
	}
	if _, err = d.Order(n.ID, []string{c2, c2}); err == nil {
		t.Fatal("a chapter could be lost")
	}
	// A folder renamed in Explorer is still found, also by a fresh start.
	dir, _ := d.Dir(n.ID)
	ok(t, os.Rename(dir, filepath.Join(filepath.Dir(dir), "Renamed")))
	if s, err := New(d.Root).Text(n.ID, c1); err != nil || s != "<p>five six</p>" {
		t.Fatal(s, err)
	}
	if s, err := d.Text(n.ID, c1); err != nil || s != "<p>five six</p>" {
		t.Fatal(s, err)
	}
	ok(t, d.Remove(n.ID))
	if len(d.List()) != 0 || !exists(filepath.Join(d.Home(), "Removed novels", "Renamed", "chapters", c1+".html")) {
		t.Fatal("not removed safely")
	}
}

func TestVersionsStayBounded(t *testing.T) {
	d, now := desk(t)
	n, err := d.Create("x", "")
	ok(t, err)
	c := n.Chapters[0].ID
	for i := range keepMost + 40 {
		*now = now.Add(time.Hour)
		_, err := d.SetText(n.ID, c, "<p>"+strings.Repeat("w ", i+1)+"</p>", false)
		ok(t, err)
	}
	v, _ := d.Versions(n.ID, c)
	if len(v) != keepMost || v[len(v)-1].Words != 1 || v[0].Words != keepMost+39 {
		t.Fatal(len(v), v[0], v[len(v)-1])
	}
}

func TestExport(t *testing.T) {
	d, _ := desk(t)
	n, err := d.Create("Tale & <more>", "A \"B\"")
	ok(t, err)
	if d.Export(n.ID, filepath.Join(t.TempDir(), "e.epub"), nil) == nil {
		t.Fatal("an empty novel was exported")
	}
	n, err = d.SetText(n.ID, n.Chapters[0].ID, `<p>He <i>left</i>.<sup data-fn="Or did he?"></sup></p><hr><figure data-pic="p1"></figure><figure data-pic="gone"></figure><p class="center">End &amp; out</p>`, false)
	ok(t, err)
	n, c2, err := d.AddChapter(n.ID, "")
	ok(t, err)
	title := "The Gate"
	_, err = d.SetChapter(n.ID, c2, &title, nil)
	ok(t, err)
	_, err = d.SetText(n.ID, c2, "loose words<p>Second.</p>", false)
	ok(t, err)
	jpg := filepath.Join(t.TempDir(), "p.jpg")
	ok(t, os.WriteFile(jpg, []byte("jpeg"), 0o600))
	out := filepath.Join(t.TempDir(), "o.epub")
	cover := "p1"
	_, err = d.SetDetails(n.ID, Details{Cover: &cover})
	ok(t, err)
	ok(t, d.Export(n.ID, out, func(id string) (Pic, bool) { return Pic{jpg, "A lake"}, id == "p1" }))
	b, err := epub.Open(out)
	ok(t, err)
	defer b.Close()
	if b.Title != "Tale & <more>" || b.Author != "A \"B\"" || len(b.Spine) != 4 || len(b.TOC) != 2 || b.TOC[1].Title != "The Gate" || b.Cover != "OEBPS/pictures/p1.jpg" {
		t.Fatalf("%q %q %d %+v %q", b.Title, b.Author, len(b.Spine), b.TOC, b.Cover)
	}
	p, err := b.Paragraphs(2) // after the title and the contents page
	ok(t, err)
	if j := strings.Join(p, "|"); !strings.Contains(j, "Chapter 1") || !strings.Contains(j, "Or did he?") || !strings.Contains(j, "A lake") || strings.Contains(j, "gone") {
		t.Fatal(j)
	}
}
