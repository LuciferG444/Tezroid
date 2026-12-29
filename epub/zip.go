package epub

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"tezreader/pdf"
)

// InZip separates a zip file from a book inside it: "C:\a.zip|dir/b.epub".
// Windows does not allow "|" in file names, so it cannot be ambiguous.
const InZip = "|"

const maxBook = 1 << 30

// Many is returned for a zip that holds several books.
type Many struct {
	Path  string
	Names []string
}

func (m *Many) Error() string { return "this ZIP holds several books" }

var errLocked = errors.New("this ZIP is password protected. Extract it first, then open the book inside")

func junk(n string) bool {
	return strings.HasSuffix(n, "/") || strings.HasPrefix(n, "__MACOSX/") || strings.HasPrefix(path.Base(n), ".")
}

func slash(n string) string {
	if !utf8.ValidString(n) {
		n = string(toUTF8([]byte(n)))
	}
	return strings.TrimPrefix(strings.ReplaceAll(n, "\\", "/"), "/")
}

// Open opens an EPUB, a book inside a zip, or a zip of loose chapter files.
func Open(file string) (*Book, error) {
	outer, inner, nested := strings.Cut(file, InZip)
	f, err := os.Open(outer)
	if err != nil {
		return nil, err
	}
	var head [5]byte
	if n, _ := f.ReadAt(head[:], 0); inner == "" && (string(head[:n]) == "%PDF-" || strings.EqualFold(path.Ext(outer), ".pdf")) {
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, maxBook))
		if err != nil {
			return nil, err
		}
		b, err := fromPDF(data, outer)
		if b != nil {
			b.Path = file
		}
		return b, err
	}
	b, name, err := openZip(f, outer, inner)
	if err != nil {
		f.Close()
		return nil, err
	}
	if b.file != io.Closer(f) {
		f.Close() // the book was unpacked into memory
	}
	b.Path = file
	if !nested && name != "" {
		b.Path = outer + InZip + name
	}
	if b.Title == "" {
		if name == "" {
			name = strings.ReplaceAll(outer, "\\", "/")
		}
		b.Title = strings.TrimSuffix(path.Base(name), path.Ext(name))
	}
	return b, nil
}

// fromPDF makes a book from a PDF, so everything works as for an EPUB.
func fromPDF(data []byte, name string) (*Book, error) {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	e, err := pdf.Convert(data, strings.TrimSuffix(name, path.Ext(name)))
	if err != nil {
		return nil, err
	}
	b, err := read(bytes.NewReader(e), int64(len(e)), io.NopCloser(nil))
	if b != nil {
		b.Original = data
	}
	return b, err
}

func openZip(f *os.File, outer, inner string) (*Book, string, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, "", err
	}
	zr, err := zip.NewReader(f, st.Size())
	if err != nil {
		return nil, "", errors.New("this file is not a valid EPUB or ZIP, or it is damaged")
	}
	var books, loose []*zip.File
	isBook := false
	for _, z := range zr.File {
		n := slash(z.Name)
		if junk(n) {
			continue
		}
		switch ext := strings.ToLower(path.Ext(n)); {
		case strings.HasSuffix(n, "META-INF/container.xml") || ext == ".opf":
			isBook = true
		case ext == ".epub" || ext == ".pdf":
			books = append(books, z)
		case ext == ".txt" || ext == ".html" || ext == ".htm" || ext == ".xhtml":
			loose = append(loose, z)
		}
	}
	if len(books) > 0 && !(isBook && inner == "") {
		if inner == "" && len(books) > 1 {
			m := &Many{Path: outer}
			for _, z := range books {
				m.Names = append(m.Names, slash(z.Name))
			}
			sort.Slice(m.Names, func(i, j int) bool { return natural(m.Names[i], m.Names[j]) })
			return nil, "", m
		}
		for _, z := range books {
			n := slash(z.Name)
			if inner != "" && n != inner {
				continue
			}
			if z.Flags&1 != 0 {
				return nil, "", errLocked
			}
			data, err := readMax(z, maxBook)
			if err != nil {
				return nil, "", fmt.Errorf("%s could not be unpacked: %w", n, err)
			}
			if strings.EqualFold(path.Ext(n), ".pdf") {
				b, err := fromPDF(data, n)
				return b, n, err
			}
			b, err := read(bytes.NewReader(data), int64(len(data)), io.NopCloser(nil))
			return b, n, err
		}
	}
	if inner != "" {
		return nil, "", fmt.Errorf("%s is no longer in this ZIP", inner)
	}
	if isBook {
		b, err := read(f, st.Size(), f)
		return b, "", err
	}
	if len(loose) == 0 {
		return nil, "", errors.New("no novel was found in this ZIP. It should hold EPUB or PDF files, or chapters as text or HTML files")
	}
	data, err := pack(zr, loose)
	if err != nil {
		return nil, "", err
	}
	b, err := read(bytes.NewReader(data), int64(len(data)), io.NopCloser(nil))
	return b, "", err
}

func readMax(z *zip.File, limit int64) ([]byte, error) {
	r, err := z.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	d, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(d)) > limit {
		return nil, errors.New("it is too large")
	}
	return d, err
}

// natural sorts "Chapter 2" before "Chapter 10".
func natural(a, b string) bool {
	x, y := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	i, j := 0, 0
	num := func(r []rune, i int) (string, int) {
		s := i
		for i < len(r) && r[i] >= '0' && r[i] <= '9' {
			i++
		}
		return strings.TrimLeft(string(r[s:i]), "0"), i
	}
	for i < len(x) && j < len(y) {
		if x[i] >= '0' && x[i] <= '9' && y[j] >= '0' && y[j] <= '9' {
			p, ni := num(x, i)
			q, nj := num(y, j)
			if len(p) != len(q) {
				return len(p) < len(q)
			}
			if p != q {
				return p < q
			}
			i, j = ni, nj
			continue
		}
		if x[i] != y[j] {
			return x[i] < y[j]
		}
		i++
		j++
	}
	if len(x)-i != len(y)-j {
		return len(x)-i < len(y)-j
	}
	return a < b
}

type part struct{ title, body string }

var heading = regexp.MustCompile(`(?i)^\s*((chapter|volume|book|part|episode)\s+([0-9]+|[ivxlc]+)\b.{0,80}|(prologue|epilogue|afterword)\b.{0,60}|第\s*[0-9零〇一二三四五六七八九十百千万两]+\s*[章回节卷話话].{0,60})$`)

// textParts turns a plain text file into chapters. A long file that holds a
// whole novel is split at its chapter headings.
func textParts(name, s string) []part {
	var out []part
	var b strings.Builder
	title, n := name, 0
	big := len(s) > 150_000
	flush := func() {
		if n > 0 {
			out = append(out, part{title, b.String()})
		}
		b.Reset()
		n = 0
	}
	for l := range strings.SplitSeq(s, "\n") {
		l = strings.TrimFunc(l, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' })
		if l == "" {
			continue
		}
		head := heading.MatchString(l)
		if big && (head || n >= 1500) {
			flush()
			if head {
				title = l
			} else {
				title = fmt.Sprintf("%s (%d)", name, len(out)+1)
			}
		}
		tag := "p"
		if head {
			tag = "h2"
		}
		fmt.Fprintf(&b, "<%s>%s</%s>\n", tag, html.EscapeString(l), tag)
		n++
	}
	flush()
	return out
}

// pack builds an EPUB in memory from loose files, so reading, editing, AI and
// export all work the same way as for any other book.
func pack(zr *zip.Reader, loose []*zip.File) ([]byte, error) {
	sort.SliceStable(loose, func(i, j int) bool { return natural(slash(loose[i].Name), slash(loose[j].Name)) })
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestSpeed) })
	put := func(n, s string) error {
		w, err := zw.Create(n)
		if err == nil {
			_, err = io.WriteString(w, s)
		}
		return err
	}
	var man, spine, nav strings.Builder
	n := 0
	add := func(file, title string) {
		e := html.EscapeString
		href := e((&url.URL{Path: file}).EscapedPath())
		fmt.Fprintf(&man, `<item id="c%d" href="%s" media-type="application/xhtml+xml"/>`, n, href)
		fmt.Fprintf(&spine, `<itemref idref="c%d"/>`, n)
		fmt.Fprintf(&nav, `<li><a href="%s">%s</a></li>`, href, e(title))
		n++
	}
	var total int64
	for _, z := range loose {
		if z.Flags&1 != 0 {
			return nil, errLocked
		}
		data, err := ReadEntry(z)
		if err != nil {
			return nil, fmt.Errorf("%s could not be unpacked: %w", slash(z.Name), err)
		}
		if total += int64(len(data)); total > maxBook {
			return nil, errors.New("this ZIP is too large to open")
		}
		name := slash(z.Name)
		title := strings.TrimSuffix(path.Base(name), path.Ext(name))
		if !strings.EqualFold(path.Ext(name), ".txt") {
			if err := put(name, string(toUTF8(data))); err != nil {
				return nil, err
			}
			add(name, title)
			continue
		}
		for i, p := range textParts(title, string(toUTF8(data))) {
			file := fmt.Sprintf("%s.%d.xhtml", name, i+1)
			if err := put(file, `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>`+html.EscapeString(p.title)+`</title></head><body>`+p.body+`</body></html>`); err != nil {
				return nil, err
			}
			add(file, p.title)
		}
	}
	if n == 0 {
		return nil, errors.New("the chapter files in this ZIP are empty")
	}
	for i, z := range zr.File {
		name := slash(z.Name)
		t, img := SafeImage(name)
		if !img || junk(name) || z.Flags&1 != 0 {
			continue
		}
		if total += int64(z.UncompressedSize64); total > maxBook {
			return nil, errors.New("this ZIP is too large to open")
		}
		r, err := z.OpenRaw()
		if err != nil {
			return nil, err
		}
		h := z.FileHeader
		h.Name, h.NonUTF8, h.Flags = name, false, h.Flags|0x800
		w, err := zw.CreateRaw(&h)
		if err != nil {
			return nil, err
		}
		if _, err := io.Copy(w, r); err != nil {
			return nil, err
		}
		fmt.Fprintf(&man, `<item id="i%d" href="%s" media-type="%s"/>`, i, html.EscapeString((&url.URL{Path: name}).EscapedPath()), t)
	}
	for _, f := range [][2]string{
		{"META-INF/container.xml", `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="tez.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`},
		{"tez-contents.xhtml", `<?xml version="1.0" encoding="utf-8"?><!DOCTYPE html><html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>Contents</title></head><body><nav epub:type="toc"><ol>` + nav.String() + `</ol></nav></body></html>`},
		{"tez.opf", `<?xml version="1.0" encoding="utf-8"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="id">urn:tezreader:` + fmt.Sprintf("%x", hash(man.String()+nav.String())) + `</dc:identifier><dc:title>` + looseTitle + `</dc:title><dc:language>und</dc:language><meta property="dcterms:modified">2000-01-01T00:00:00Z</meta></metadata><manifest><item id="nav" href="tez-contents.xhtml" media-type="application/xhtml+xml" properties="nav"/>` + man.String() + `</manifest><spine>` + spine.String() + `</spine></package>`},
	} {
		if err := put(f[0], f[1]); err != nil {
			return nil, err
		}
	}
	err := zw.Close()
	return out.Bytes(), err
}

const looseTitle = "Tez Reader book"

// Load opens an EPUB from memory, so its file can be replaced while it is read.
func Load(data []byte, file string) (*Book, error) {
	b, err := read(bytes.NewReader(data), int64(len(data)), io.NopCloser(nil))
	if b != nil {
		b.Path = file
	}
	return b, err
}
