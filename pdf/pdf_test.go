package pdf

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

func TestConvert(t *testing.T) {
	data, err := os.ReadFile("testdata/novel.pdf")
	if err != nil {
		t.Fatal(err)
	}
	CacheDir = t.TempDir()
	e, err := Convert(data, "file")
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(e), int64(len(e)))
	if err != nil {
		t.Fatal(err)
	}
	get := func(n string) string {
		f, err := z.Open(n)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(f)
		return string(b)
	}
	if o := get("book.opf"); !strings.Contains(o, "Small Novel") || !strings.Contains(o, IDPrefix+ID(data)) || strings.Count(o, "<itemref") != 3 {
		t.Fatal(o)
	}
	c := get("c0002.xhtml")
	for _, w := range []string{
		"<h2>Chapter 2</h2>",
		"<p>Part 2.11 starts here with Lin Feng, who walked a long way under the mountain and thought about the well-known elder until the night had ended and all of the lamps were out.</p>\n<p>“Go,” she said.</p>\n<p>He went.</p>",
	} {
		if !strings.Contains(c, w) {
			t.Errorf("missing %q", w)
		}
	}
	if n := strings.Count(c, "<p>"); n != 14 || strings.Contains(c, "SMALL NOVEL") {
		t.Errorf("%d paragraphs\n%s", n, c)
	}
}
