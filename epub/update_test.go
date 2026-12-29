package epub

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func prose(n int) string {
	s := ""
	for i := range 6 {
		s += fmt.Sprintf("<p>Line %d of part %d. Mira walked along the old harbour wall, counting the lamps in the fog.</p>", i, n)
	}
	return s
}

type upart struct{ title, body string }

// made builds an EPUB with a table of contents, or without one.
func made(t testing.TB, name string, toc, three bool, parts ...upart) *Book {
	t.Helper()
	items, refs, nav := "", "", ""
	files := map[string]string{"META-INF/container.xml": cont, "OEBPS/s.css": "p{margin:0}", "OEBPS/pic.png": "png"}
	for i, p := range parts {
		items += fmt.Sprintf(`<item id="c%d" href="t/%d.xhtml" media-type="application/xhtml+xml"/>`, i, i)
		refs += fmt.Sprintf(`<itemref idref="c%d"/>`, i)
		if p.title != "" {
			nav += fmt.Sprintf(`<li><a href="t/%d.xhtml">%s</a></li>`, i, p.title)
		}
		files[fmt.Sprintf("OEBPS/t/%d.xhtml", i)] = `<html xmlns="http://www.w3.org/1999/xhtml"><head><title/><link rel="stylesheet" href="../s.css"/></head><body>` + p.body + `</body></html>`
	}
	v := "2.0"
	if three {
		v = "3.0"
	}
	if toc {
		items += `<item id="nav" href="nav.xhtml" properties="nav" media-type="application/xhtml+xml"/>`
		files["OEBPS/nav.xhtml"] = `<html xmlns:epub="http://www.idpf.org/2007/ops"><body><nav epub:type="toc"><ol>` + nav + `</ol></nav></body></html>`
	}
	files["OEBPS/c.opf"] = `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="` + v + `"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>` + name + `</dc:title></metadata><manifest>` + items + `</manifest><spine>` + refs + `</spine></package>`
	b, err := Open(build(t, files))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	return b
}

func chapters(from, to int, title string) (l []upart) {
	for i := from; i <= to; i++ {
		tt := fmt.Sprintf(title, i)
		l = append(l, upart{tt, "<h2>" + tt + "</h2>" + prose(i)})
	}
	return
}

func states(c Compared) string {
	s := ""
	for _, f := range c.List {
		s += string(f.State[0])
	}
	return s
}

func TestCompare(t *testing.T) {
	old := made(t, "Harbour", true, true, chapters(1, 5, "Chapter %d")...)
	cover := upart{"Cover", "<p>Cover</p>"}
	for name, c := range map[string]struct {
		other []upart
		toc   bool
		want  string
		gap   bool
	}{
		"longer":     {append([]upart{cover}, chapters(1, 8, "Chapter %d")...), true, "ehhhhhnnn", false},
		"new only":   {chapters(6, 8, "Chapter %d"), true, "nnn", false},
		"gap":        {chapters(9, 10, "Chapter %d"), true, "nn", true},
		"other name": {chapters(1, 7, "Ch. %d - The Lamp"), true, "hhhhhnn", false},
		"no toc":     {chapters(1, 7, "Chapter %d"), false, "hhhhhnn", false},
	} {
		c2 := Compare(old.Chapters(), made(t, "Harbour", c.toc, true, c.other...).Chapters())
		if states(c2) != c.want || c2.FarFrom != c.gap {
			t.Errorf("%s: %s gap %v, want %s", name, states(c2), c2.FarFrom, c.want)
		}
		for _, f := range c2.List {
			if f.State == StateNew && f.After != 4 {
				t.Errorf("%s: %s goes after %d", name, f.Title, f.After)
			}
		}
	}
	// All chapters in one file, and one with other words.
	one := chapters(1, 7, "Chapter %d")
	one[2].body = strings.Replace(one[2].body, "Line 5", "Line five", 1)
	body := ""
	for _, p := range one {
		body += p.body
	}
	single := made(t, "Harbour", false, true, upart{"", body})
	c := Compare(old.Chapters(), single.Chapters())
	if states(c) != "hhchhnn" {
		t.Error("one file:", states(c))
	}
	a, err := single.Take(c.List[5].Unit)
	if err != nil || strings.Contains(string(a.Doc), "part 5") || !strings.Contains(string(a.Doc), "part 6") || strings.Contains(string(a.Doc), "part 7") {
		t.Error("part:", err, string(a.Doc))
	}
	// Missing in the middle.
	hole := made(t, "Harbour", true, true, append(chapters(1, 2, "Chapter %d"), chapters(5, 6, "Chapter %d")...)...)
	c = Compare(hole.Chapters(), made(t, "Harbour", true, true, chapters(1, 7, "Chapter %d")...).Chapters())
	if states(c) != "hhnnhhn" || c.List[2].After != 1 || c.List[3].After != 1 || c.List[6].After != 3 {
		t.Error("middle:", states(c), c.List)
	}
	// Numbers that start again in every volume.
	vols := func(v, n int) (l []upart) {
		for i := 1; i <= v; i++ {
			for k := 1; k <= n; k++ {
				tt := fmt.Sprintf("Volume %d Chapter %d", i, k)
				l = append(l, upart{tt, "<h2>" + tt + "</h2>" + prose(i*100+k)})
			}
		}
		return
	}
	c = Compare(made(t, "V", true, true, vols(2, 5)...).Chapters(), made(t, "V", true, true, vols(3, 5)...).Chapters())
	if states(c) != "hhhhhhhhhhnnnnn" || c.List[10].After != 9 {
		t.Error("volumes:", states(c))
	}
	// Titles without numbers.
	names := []upart{{"Fog", prose(1)}, {"Salt", prose(2)}, {"Lamps", prose(3)}, {"Rope", prose(4)}}
	c = Compare(made(t, "N", true, true, names[:2]...).Chapters(), made(t, "N", true, true, names...).Chapters())
	if states(c) != "hhnn" || c.List[3].After != 1 {
		t.Error("names:", states(c))
	}
}

func TestChapterNumber(t *testing.T) {
	for s, want := range map[string]string{
		"Chapter 12: Salt": "0 12 true", "Vol. 3 Ch 4.5": "3 4.5 true", "第十二章 雾": "0 12 true", "第1203章": "0 1203 true", "第两百零五章": "0 205 true",
		"第二卷 第三章": "2 3 true", "अध्याय २५": "0 25 true", "12. Fog": "0 12 true", "Chapter XIV": "0 14 true", "Fog": "0 0 false", "Book Two": "2 0 false", "Chapter Seven": "0 7 true", "一万二千章": "0 0 false", "第一万零二十章": "0 10020 true",
	} {
		v, n, ok := ChapterNumber(s)
		if g := fmt.Sprint(v, n, ok); g != want {
			t.Errorf("%s: %s, want %s", s, g, want)
		}
	}
}

func TestGrow(t *testing.T) {
	for _, three := range []bool{true, false} {
		for _, toc := range []bool{true, false} {
			old := made(t, "Harbour", toc, three, append(chapters(1, 2, "Chapter %d"), chapters(5, 6, "Chapter %d")...)...)
			with := chapters(1, 8, "Chapter %d")
			with[2].body += `<p><a href="0.xhtml">back</a><a href="#x">note</a><img src="../pic.png"/><img src="gone.png"/><script>1</script></p>`
			other := made(t, "Harbour", true, true, with...)
			c := Compare(old.Chapters(), other.Chapters())
			var add []Insert
			for _, f := range c.List {
				if f.State == StateNew {
					a, err := other.Take(f.Unit)
					if err != nil {
						t.Fatal(err)
					}
					a.After = f.After
					add = append(add, a)
				}
			}
			dst := filepath.Join(t.TempDir(), "g.epub")
			g, err := old.Grow(dst, add, nil)
			if err != nil {
				t.Fatal(err)
			}
			n, err := Open(dst)
			if err != nil {
				t.Fatal(err)
			}
			defer n.Close()
			if n.ID != old.ID || len(n.Spine) != 8 || !reflect.DeepEqual(g.Index, []int{0, 1, 4, 5}) || !reflect.DeepEqual(g.Added, []int{2, 3, 6, 7}) {
				t.Fatal(n.ID == old.ID, len(n.Spine), g)
			}
			if len(n.TOC) != 8 {
				t.Fatal(three, toc, n.TOC)
			}
			for i, x := range n.TOC {
				if x.Title != fmt.Sprintf("Chapter %d", i+1) || x.Ch != i {
					t.Error(three, toc, i, x)
				}
				p, _ := n.Paragraphs(i)
				if !strings.Contains(strings.Join(p, " "), fmt.Sprintf("part %d.", i+1)) {
					t.Error("text of", i, p)
				}
			}
			d, _ := n.Read(n.Spine[2].Path)
			s := string(d)
			if strings.Contains(s, "script") || strings.Contains(s, "gone.png") || strings.Contains(s, "0.xhtml") || !strings.Contains(s, "pic.png") || !n.Has(n.Resolve(n.Spine[2].Path, "../pic.png")) || !n.Has(n.Resolve(n.Spine[2].Path, "../s.css")) {
				t.Error(s)
			}
			// Again, now with one put in the place of another.
			a, _ := other.Take(c.List[0].Unit)
			dst2 := filepath.Join(t.TempDir(), "h.epub")
			if _, err := n.Grow(dst2, nil, map[int]Insert{3: a}); err != nil {
				t.Fatal(err)
			}
			m, err := Open(dst2)
			if err != nil {
				t.Fatal(err)
			}
			defer m.Close()
			p, _ := m.Paragraphs(3)
			if m.ID != old.ID || len(m.Spine) != 8 || !strings.Contains(strings.Join(p, " "), "part 1.") {
				t.Error("swap", m.ID, p)
			}
		}
	}
}

// A long novel must be compared and updated in a moment.
func BenchmarkUpdate(b *testing.B) {
	old := made(b, "Long", true, true, chapters(1, 2900, "Chapter %d")...)
	other := made(b, "Long", true, true, chapters(1, 3000, "Chapter %d")...)
	for b.Loop() {
		c := Compare(old.Chapters(), other.Chapters())
		var add []Insert
		for _, f := range c.List {
			if f.State == StateNew {
				a, _ := other.Take(f.Unit)
				a.After = f.After
				add = append(add, a)
			}
		}
		if _, err := old.Grow(filepath.Join(b.TempDir(), "x.epub"), add, nil); err != nil || len(add) != 100 {
			b.Fatal(err, len(add))
		}
	}
}
