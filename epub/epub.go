// Package epub opens EPUB files lazily: only the zip directory, the package
// file and the table of contents are read up front, so opening takes
// milliseconds regardless of how many chapters the book has.
package epub

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding/simplifiedchinese"

	"tezreader/pdf"
)

const maxEntry = 128 << 20

type Item struct {
	Path string
	Type string
}

type TOC struct {
	Title string `json:"title"`
	Ch    int    `json:"ch"`
	Frag  string `json:"frag,omitempty"`
	Level int    `json:"level"`
	Block int    `json:"block,omitempty"` // the paragraph it starts at, if not the first
}

type Book struct {
	ID, Path              string
	Title, Author, Lang   string
	About                 string // plain text, one paragraph a line
	OPF, NavPath, NCXPath string
	Cover                 string
	Spine                 []Item
	TOC                   []TOC
	NoTOC                 bool // the file has no table of contents
	File                  Meta // before Refine
	Own                   Refined
	uid                   string
	refs                  [][2]string // id and linear of each file in Spine
	marked                bool        // it carries its own ID, so it may change
	grown                 bool        // chapters were added to it here

	// Original is the PDF this book was made from, until the library has a copy.
	Original []byte
	Scan     bool // a PDF of page pictures without text

	file io.Closer
	src  io.ReaderAt
	size int64
	// Set when an EPUB's files sit in a folder inside the zip.
	prefix string
	loose  bool // built from loose chapter files
	zr     *zip.Reader
	files  map[string]*zip.File
	lower  map[string]*zip.File
	index  map[string]int
	types  map[string]string

	cssOnce sync.Once
	css     map[string]string
}

type container struct {
	Roots []struct {
		Path string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}

type opf struct {
	IDs     []string `xml:"metadata>identifier"`
	Title   []string `xml:"metadata>title"`
	Creator []string `xml:"metadata>creator"`
	Lang    []string `xml:"metadata>language"`
	About   []string `xml:"metadata>description"`
	Meta    []struct {
		Name    string `xml:"name,attr"`
		Content string `xml:"content,attr"`
	} `xml:"metadata>meta"`
	Items []struct {
		ID    string `xml:"id,attr"`
		Href  string `xml:"href,attr"`
		Type  string `xml:"media-type,attr"`
		Props string `xml:"properties,attr"`
	} `xml:"manifest>item"`
	Spine struct {
		TOC  string `xml:"toc,attr"`
		Refs []struct {
			ID     string `xml:"idref,attr"`
			Linear string `xml:"linear,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

type navPoint struct {
	Label string `xml:"navLabel>text"`
	Src   struct {
		V string `xml:"src,attr"`
	} `xml:"content"`
	Kids []navPoint `xml:"navPoint"`
}

type ncx struct {
	Points []navPoint `xml:"navMap>navPoint"`
}

func decodeXML(b []byte, v any) error {
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	d.CharsetReader = charset.NewReaderLabel
	return d.Decode(v)
}

// Ext is the file extension of the book itself.
func (b *Book) Ext() string { return ".epub" }

// CopyTo writes the book to a file of its own, also when it came out of a zip.
func (b *Book) CopyTo(file string) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.NewSectionReader(b.src, 0, b.size))
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}

var hexID = regexp.MustCompile(`^[0-9a-f]{16}$`)

func hash(s string) []byte { h := sha1.Sum([]byte(s)); return h[:8] }

func read(r io.ReaderAt, size int64, f io.Closer) (*Book, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, errors.New("this file is not a valid EPUB, or it is damaged")
	}
	b := &Book{file: f, src: r, size: size, zr: zr, files: map[string]*zip.File{}, lower: map[string]*zip.File{}, index: map[string]int{}, types: map[string]string{}}
	b.prefix = "?"
	for _, z := range zr.File {
		if p, ok := strings.CutSuffix(slash(z.Name), "META-INF/container.xml"); ok && !junk(slash(z.Name)) && (b.prefix == "?" || len(p) < len(b.prefix)) {
			b.prefix = p
		}
	}
	if b.prefix == "?" {
		b.prefix = ""
	}
	h := sha1.New()
	for _, z := range zr.File {
		n, ok := b.name(z)
		if !ok {
			continue
		}
		if z.Flags&1 != 0 {
			return nil, errLocked
		}
		b.files[n] = z
		b.lower[strings.ToLower(n)] = z
		fmt.Fprintf(h, "%s %x %d\n", n, z.CRC32, z.UncompressedSize64)
	}
	b.ID = hex.EncodeToString(h.Sum(nil))[:16]

	if enc, err := b.Read("META-INF/encryption.xml"); err == nil && bytes.Contains(enc, []byte("xmlenc#aes")) {
		return nil, errors.New("this book is DRM protected, so it can only be opened in the store's own app")
	}
	cb, err := b.Read("META-INF/container.xml")
	var c container
	if err == nil {
		_ = decodeXML(cb, &c)
	}
	if len(c.Roots) > 0 {
		b.OPF = clean(c.Roots[0].Path)
	} else {
		for n := range b.files {
			if strings.HasSuffix(strings.ToLower(n), ".opf") {
				b.OPF = n
			}
		}
	}
	ob, err := b.Read(b.OPF)
	if err != nil {
		return nil, errors.New("this EPUB has no package file, so its chapters cannot be found")
	}
	var o opf
	if err := decodeXML(ob, &o); err != nil {
		return nil, fmt.Errorf("the EPUB package file is damaged: %w", err)
	}
	b.Title, b.Author, b.Lang = first(o.Title), strings.Join(trimAll(o.Creator), ", "), first(o.Lang)
	b.About, b.uid = PlainText(first(o.About)), first(o.IDs)
	for _, x := range o.IDs {
		if id, ok := strings.CutPrefix(strings.TrimSpace(x), pdf.IDPrefix); ok && hexID.MatchString(id) {
			b.ID, b.marked = id, true
		}
	}
	b.grown = grownMark.Match(ob)
	for _, m := range o.Meta {
		b.Scan = b.Scan || m.Name == "tez-scan"
	}
	if b.Title == looseTitle { // made by pack: it takes the name of its file
		b.Title, b.loose = "", true
	}
	byID := map[string]Item{}
	var guess string
	for _, it := range o.Items {
		p := b.Resolve(b.OPF, it.Href)
		byID[it.ID] = Item{p, it.Type}
		b.types[p] = it.Type
		props := " " + it.Props + " "
		if strings.Contains(props, " nav ") {
			b.NavPath = p
		}
		if strings.Contains(props, " cover-image ") {
			b.Cover = p
		}
		if it.Type == "application/x-dtbncx+xml" {
			b.NCXPath = p
		}
		if guess == "" && strings.HasPrefix(it.Type, "image/") && strings.Contains(strings.ToLower(it.ID+it.Href), "cover") {
			guess = p
		}
	}
	if it, ok := byID[o.Spine.TOC]; ok {
		b.NCXPath = it.Path
	}
	if b.Cover == "" {
		for _, m := range o.Meta {
			if m.Name == "cover" {
				if it, ok := byID[m.Content]; ok && strings.HasPrefix(it.Type, "image/") {
					b.Cover = it.Path
				}
			}
		}
	}
	if b.Cover == "" {
		b.Cover = guess
	}
	for _, r := range o.Spine.Refs {
		it, ok := byID[r.ID]
		if !ok || !b.Has(it.Path) {
			continue
		}
		if _, dup := b.index[it.Path]; !dup {
			b.index[it.Path] = len(b.Spine)
		}
		b.Spine = append(b.Spine, it)
		b.refs = append(b.refs, [2]string{r.ID, r.Linear})
	}
	if len(b.Spine) == 0 {
		return nil, errors.New("this EPUB has no readable chapters")
	}
	b.readTOC()
	return b, nil
}

func (b *Book) name(z *zip.File) (string, bool) { return strings.CutPrefix(slash(z.Name), b.prefix) }

func (b *Book) Close() { b.file.Close() }

func (b *Book) readTOC() {
	if b.NavPath != "" {
		if data, err := b.Read(b.NavPath); err == nil {
			if doc, err := ParseHTML(data); err == nil {
				if nav := findNav(doc); nav != nil {
					b.walkNav(nav, 0)
				}
			}
		}
	}
	if len(b.TOC) == 0 && b.NCXPath != "" {
		if data, err := b.Read(b.NCXPath); err == nil {
			var n ncx
			_ = decodeXML(data, &n)
			b.walkNCX(n.Points, 0)
		}
	}
	if b.NoTOC = len(b.TOC) == 0; b.NoTOC {
		for i := range b.Spine {
			b.TOC = append(b.TOC, TOC{Title: fmt.Sprintf("Section %d", i+1), Ch: i})
		}
	}
}

func (b *Book) add(title, base, href string, level int) {
	title = Squash(title)
	p, frag := href, ""
	if i := strings.IndexByte(href, '#'); i >= 0 {
		p, frag = href[:i], href[i+1:]
	}
	if ch, ok := b.Chapter(b.Resolve(base, p)); ok && title != "" {
		b.TOC = append(b.TOC, TOC{Title: title, Ch: ch, Frag: frag, Level: level})
	}
}

func (b *Book) walkNCX(ps []navPoint, level int) {
	if level > 8 {
		return
	}
	for _, p := range ps {
		b.add(p.Label, b.NCXPath, p.Src.V, level)
		b.walkNCX(p.Kids, level+1)
	}
}

func findNav(n *html.Node) *html.Node {
	var first, toc *html.Node
	Walk(n, func(x *html.Node) bool {
		if x.Type == html.ElementNode && x.Data == "nav" {
			if first == nil {
				first = x
			}
			if toc == nil && strings.Contains(Attr(x, "epub:type")+Attr(x, "role"), "toc") {
				toc = x
			}
		}
		return true
	})
	if toc != nil {
		return toc
	}
	return first
}

func (b *Book) walkNav(n *html.Node, level int) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		switch c.Data {
		case "a":
			b.add(Text(c), b.NavPath, Attr(c, "href"), max(level-1, 0))
		case "ol", "ul":
			b.walkNav(c, level+1)
		default:
			b.walkNav(c, level)
		}
	}
}

// Chapter returns the spine position of a file inside the book.
func (b *Book) Chapter(p string) (int, bool) { i, ok := b.index[p]; return i, ok }

func (b *Book) entry(p string) *zip.File {
	if z := b.files[p]; z != nil {
		return z
	}
	return b.lower[strings.ToLower(p)]
}

func (b *Book) Has(p string) bool { return b.entry(p) != nil }

func (b *Book) Type(p string) string { return b.types[p] }

func (b *Book) Entries() []*zip.File { return b.zr.File }

func (b *Book) Read(p string) ([]byte, error) {
	z := b.entry(p)
	if z == nil {
		return nil, fmt.Errorf("%s is missing from the EPUB", p)
	}
	return ReadEntry(z)
}

func ReadEntry(z *zip.File) ([]byte, error) {
	r, err := z.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	d, err := io.ReadAll(io.LimitReader(r, maxEntry+1))
	if len(d) > maxEntry {
		return nil, errors.New("a file inside the EPUB is too large")
	}
	return d, err
}

// Resolve turns an href found in file base into a path inside the zip. A path
// that exists as written wins over its percent-decoded form.
func (b *Book) Resolve(base, href string) string {
	if i := strings.IndexByte(href, '#'); i >= 0 {
		href = href[:i]
	}
	if href == "" {
		return base
	}
	raw := clean(path.Join(path.Dir(base), href))
	if b.Has(raw) {
		return raw
	}
	if u, err := url.PathUnescape(href); err == nil {
		return clean(path.Join(path.Dir(base), u))
	}
	return raw
}

func clean(p string) string {
	return strings.TrimLeft(path.Clean(strings.ReplaceAll(p, "\\", "/")), "/.")
}

func first(s []string) string {
	for _, x := range s {
		if x = Squash(x); x != "" {
			return x
		}
	}
	return ""
}

func trimAll(s []string) (out []string) {
	for _, x := range s {
		if x = Squash(x); x != "" {
			out = append(out, x)
		}
	}
	return
}

func Squash(s string) string { return strings.Join(strings.Fields(s), " ") }

func toUTF8(data []byte) []byte {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if utf8.Valid(data) {
		return data
	}
	label := "text/html"
	head := data[:min(len(data), 200)]
	if i := bytes.Index(head, []byte("encoding=")); i >= 0 && i+10 < len(head) {
		q := head[i+9]
		if j := bytes.IndexByte(head[i+10:], q); j > 0 {
			label += "; charset=" + string(head[i+10:i+10+j])
		}
	}
	enc, _, certain := charset.DetermineEncoding(data, label)
	if !certain {
		if s, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data); err == nil && mostlyHan(s) {
			return s
		}
	}
	if out, err := enc.NewDecoder().Bytes(data); err == nil {
		return out
	}
	return bytes.ToValidUTF8(data, []byte("\ufffd"))
}

// mostlyHan tells old Chinese text files (GBK) from Western ones, which carry
// no encoding label either.
func mostlyHan(b []byte) bool {
	han, latin := 0, 0
	for _, r := range string(b) {
		switch {
		case r == utf8.RuneError:
			return false
		case unicode.Is(unicode.Han, r):
			han++
		case r < 128 && unicode.IsLetter(r):
			latin++
		}
	}
	return han > latin/4 && han > 0
}
