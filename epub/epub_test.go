package epub

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tezreader/rules"
)

func build(t *testing.T, files map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "b.epub")
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	for n, c := range files {
		w, _ := z.Create(n)
		io.WriteString(w, c)
	}
	z.Close()
	f.Close()
	return p
}

const cont = `<container xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/c.opf"/></rootfiles></container>`

func sample(t *testing.T, body string) *Book {
	t.Helper()
	b, err := Open(build(t, map[string]string{
		"META-INF/container.xml": cont,
		"OEBPS/c.opf": `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>T &amp; T</dc:title><dc:language>zh</dc:language></metadata>
<manifest><item id="a" href="Text/one%20a.xhtml" media-type="application/xhtml+xml"/><item id="n" href="toc.ncx" media-type="application/x-dtbncx+xml"/><item id="css" href="s.css" media-type="text/css"/></manifest><spine toc="n"><itemref idref="a"/></spine></package>`,
		"OEBPS/toc.ncx":          `<ncx><navMap><navPoint><navLabel><text>Xiao Yen &amp; Co</text></navLabel><content src="Text/one%20a.xhtml#q"/></navPoint></navMap></ncx>`,
		"OEBPS/s.css":            `.mid{text-align:center;color:red}`,
		"OEBPS/Text/one a.xhtml": `<?xml version="1.0" encoding="utf-8"?><!DOCTYPE html><html xmlns="http://www.w3.org/1999/xhtml"><head><title/></head><body>` + body + `</body></html>`,
	}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	return b
}

func TestParagraphs(t *testing.T) {
	for _, c := range []struct {
		name, body string
		want       []string
	}{
		{"plain", `<h1>A</h1><p>one</p><div><p>two <i>x</i></p></div>`, []string{"A", "one", "two <i>x</i>"}},
		{"br soup in div", `<div>one<br/><br/>two<br/><br/>three</div>`, []string{"one", "two", "three"}},
		{"br soup in body", `one<br/>two<h2>H</h2>three`, []string{"one", "two", "H", "three"}},
		{"br soup in p", `<p id="q">a<br/>b<br/>c<br/>d<br/>e</p><p>f</p>`, []string{"a", "b", "c", "d", "e", "f"}},
		{"poem keeps br", `<p>a<br/>b</p>`, []string{"a<br>b"}},
		{"self closed anchor", `<p><a id="x"/>one</p><p>two</p>`, []string{"one", "two"}},
		{"litrpg", `<p>&lt;Skill: Fireball&gt; 3 &lt; 4</p>`, []string{"<Skill: Fireball> 3 < 4"}},
		{"contents page", `<nav><h2>C</h2><ol><li><a href="#q">one</a><ol><li><a href="#r">two</a></li></ol></li></ol></nav>`, []string{"C", "one", "two"}},
		{"empty dropped", `<p>&#160;</p><p>x</p>`, []string{"x"}},
	} {
		b := sample(t, c.body)
		got, err := b.Paragraphs(0)
		if err != nil || strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
}

func TestViewIsSafe(t *testing.T) {
	b := sample(t, `<p class="mid" onclick="x()">a<script>alert(1)</script><img src="../i/a.png" onerror="x"/><img src="http://evil/x.png"/><a href="javascript:x">j</a><a href="https://ok/">k</a></p><iframe src="x"></iframe><svg><script>1</script></svg><style>p{}</style>`)
	h, n, err := b.View(0, nil, rules.New(nil))
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	for _, bad := range []string{"script", "onclick", "onerror", "evil", "javascript", "iframe", "<style", "svg"} {
		if strings.Contains(h, bad) {
			t.Errorf("%s left in %s", bad, h)
		}
	}
	for _, good := range []string{"text-align:center", `/res/` + b.ID + `/OEBPS/i/a.png`, `data-ext="https://ok/"`, `data-b="0"`} {
		if !strings.Contains(h, good) {
			t.Errorf("%s missing in %s", good, h)
		}
	}
}

func TestRuleAcrossTags(t *testing.T) {
	b := sample(t, `<p><b>Xiao</b> <i>Yen</i> spoke. XiaoYen</p>`)
	h, _, _ := b.View(0, nil, rules.New([]rules.Rule{{ID: "1", Find: "Xiao Yen", Replace: "Xiao Yan", Whole: true}}))
	if !strings.Contains(h, "<b>Xiao Yan</b><i></i> spoke. XiaoYen") {
		t.Fatal(h)
	}
}

func wellFormed(t *testing.T, s string) {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(s))
	d.Entity = map[string]string{}
	for {
		if _, err := d.Token(); err == io.EOF {
			return
		} else if err != nil {
			t.Fatalf("not XML: %v\n%s", err, s)
		}
	}
}

func TestExport(t *testing.T) {
	b := sample(t, `<!-- a -- b --><h1 id="q">第一章</h1><p>Xiao Yen<br/>&nbsp;R&amp;D <img src="a.png"/></p><svg viewBox="0 0 1 1"><image xlink:href="c.jpg"/></svg>`)
	if len(b.TOC) != 1 || b.TOC[0].Title != "Xiao Yen & Co" || b.TOC[0].Frag != "q" {
		t.Fatal(b.TOC)
	}
	m := rules.New([]rules.Rule{{ID: "1", Find: "Yen", Replace: "Yan", Whole: true}})
	dst := filepath.Join(t.TempDir(), "o.epub")
	ed := map[int]Edit{0: {Text: "Chapter <i>1</i> <Skill>"}}
	err := b.Export(dst, func(int) map[int]Edit { return ed }, m, func(s string, _ int) string { o, _ := m.Apply(s); return o }, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	o, err := Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	if o.zr.File[0].Name != "mimetype" || o.zr.File[0].Method != zip.Store {
		t.Fatal("mimetype must be first and stored")
	}
	d, _ := o.Read("OEBPS/Text/one a.xhtml")
	wellFormed(t, string(d))
	n, _ := o.Read("OEBPS/toc.ncx")
	wellFormed(t, string(n))
	ps, _ := o.Paragraphs(0)
	if ps[0] != "Chapter <i>1</i> <Skill>" || !strings.HasPrefix(ps[1], "Xiao Yan<br>") || o.TOC[0].Title != "Xiao Yan & Co" || !strings.Contains(string(d), `<img src="a.png"`) {
		t.Fatal(ps, o.TOC, string(d))
	}
}

func TestBadFiles(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.epub")
	os.WriteFile(p, []byte("nope"), 0o600)
	if _, err := Open(p); err == nil {
		t.Fatal("opened junk")
	}
	if _, err := Open(build(t, map[string]string{"META-INF/container.xml": cont, "META-INF/encryption.xml": "xmlenc#aes128-cbc"})); err == nil || !strings.Contains(err.Error(), "DRM") {
		t.Fatal(err)
	}
}
