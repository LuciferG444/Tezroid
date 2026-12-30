package epub

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"tezreader/pdf"
)

/* Adding chapters to a book. The old files stay as they are, byte for byte, and
   the new ones get a folder of their own inside the EPUB. */

// Insert is a chapter to add. Paths are inside the new folder.
type Insert struct {
	After  int // the file it follows, or -1 for the very start
	Title  string
	Rename bool // for one that takes the place of another: its title too
	Quiet  bool // it goes on from the one before, so it has no line in the contents
	Path   string
	Doc    []byte
	Files  map[string]func() ([]byte, error) // pictures and styles it uses
}

// Grown says where everything is afterwards.
type Grown struct {
	Index []int // of each old file
	Added []int // of each new chapter, in the order given
	TOC   []TOC // the new entries, with their new places
	Files int
}

const growID = "tez-grown"

var (
	spineBody = regexp.MustCompile(`(?s)(<((?:[A-Za-z][\w.-]*:)?)spine\b[^>]*>)(.*?)(</(?:[A-Za-z][\w.-]*:)?spine\s*>)`)
	grownMark = regexp.MustCompile(`<dc:identifier id="` + growID + `"[^>]*>[^<]*</dc:identifier>\n?`)
)

// Place works out the new order without writing anything.
func Place(files int, add []Insert) (g Grown, order []int) {
	at := make([][]int, files+1)
	for i, a := range add {
		k := min(max(a.After, -1), files-1) + 1
		at[k] = append(at[k], i)
	}
	g.Index, g.Added = make([]int, files), make([]int, len(add))
	put := func(k int) {
		for _, i := range at[k] {
			g.Added[i] = len(order)
			order = append(order, -1-i)
		}
	}
	put(0)
	for ch := range files {
		g.Index[ch] = len(order)
		order = append(order, ch)
		put(ch + 1)
	}
	g.Files = len(order)
	return
}

// Grow writes a longer copy of the book to dst. swap holds chapters that take
// the place of an old file, by its number. The book must not be Refined.
func (b *Book) Grow(dst string, add []Insert, swap map[int]Insert) (g Grown, err error) {
	g, order := Place(len(b.Spine), add)
	dir := ""
	for k := 1; ; k++ {
		dir = b.beside(fmt.Sprintf("tez-add-%d", k))
		if !slices.ContainsFunc(b.zr.File, func(z *zip.File) bool { n, _ := b.name(z); return strings.HasPrefix(n, dir+"/") }) {
			break
		}
	}
	// The new book, as far as its lists need it.
	n := &Book{OPF: b.OPF, NavPath: b.NavPath, NCXPath: b.NCXPath, uid: b.uid, Spine: make([]Item, len(order))}
	files, names := map[string]func() ([]byte, error){}, []string{}
	file := func(p string, f func() ([]byte, error)) string {
		p = path.Join(dir, clean(p))
		if _, have := files[p]; !have {
			files[p] = f
			names = append(names, p)
		}
		return p
	}
	page := func(a Insert) (Item, error) {
		p := path.Join(dir, clean(a.Path))
		if _, twice := files[p]; twice {
			return Item{}, errors.New("two new chapters have the same name")
		}
		it := Item{file(a.Path, func() ([]byte, error) { return a.Doc, nil }), "application/xhtml+xml"}
		for _, k := range sorted(a.Files) {
			file(k, a.Files[k])
		}
		return it, nil
	}
	for to, from := range order {
		if from < 0 {
			if n.Spine[to], err = page(add[-1-from]); err != nil {
				return
			}
		} else if a, ok := swap[from]; ok {
			if n.Spine[to], err = page(a); err != nil {
				return
			}
		} else {
			n.Spine[to] = b.Spine[from]
		}
	}
	// The table of contents.
	toc := b.TOC
	if b.NoTOC {
		toc = nil
		for _, t := range b.FindChapters() {
			if len(toc) == 0 || toc[len(toc)-1].Ch != t.Ch {
				t.Block = 0
				toc = append(toc, t)
			}
		}
	}
	var all []TOC
	next := 0 // of order
	level := 0
	fresh := func(before int) { // new chapters that stand before this place
		for ; next < before; next++ {
			if k := order[next]; k < 0 && !add[-1-k].Quiet {
				t := TOC{Title: add[-1-k].Title, Ch: next, Level: level}
				all, g.TOC = append(all, t), append(g.TOC, t)
			}
		}
	}
	for _, t := range toc {
		old := t.Ch
		t.Ch = g.Index[old]
		fresh(t.Ch)
		if a, ok := swap[old]; ok {
			if t.Frag = ""; a.Rename {
				t.Title = a.Title
			}
		}
		level = t.Level
		all = append(all, t)
	}
	fresh(len(order))
	n.TOC = all
	o := &Outline{Refined: Refined{TOC: all}}

	opfData, err := b.Read(b.OPF)
	if err != nil {
		return
	}
	d := toUTF8(opfData)
	items := &strings.Builder{}
	ids := map[string]string{}
	for i, p := range names {
		id := fmt.Sprintf("%s-%d", path.Base(dir), i+1)
		ids[p] = id
		fmt.Fprintf(items, `<item id="%s" href="%s" media-type="%s"/>`+"\n", id, escape(relative(path.Dir(b.OPF), p)), kindOf(p))
	}
	m := manifestEnd.FindIndex(d)
	if m == nil {
		return g, errors.New("the book's list of files is damaged")
	}
	d = insertAt(d, m[0], strings.ReplaceAll(items.String(), "<item", "<"+prefix(d, m[0])+"item"))
	body := spineBody.FindSubmatchIndex(d)
	if body == nil {
		return g, errors.New("the book's list of chapters is damaged")
	}
	var refs strings.Builder
	pre := string(d[body[4]:body[5]])
	for to, from := range order {
		id, linear := "", ""
		if k, ok := ids[n.Spine[to].Path]; ok {
			id = k
		} else {
			id, linear = b.refs[from][0], b.refs[from][1]
		}
		refs.WriteString("<" + pre + `itemref idref="` + escape(id) + `"`)
		if linear != "" {
			refs.WriteString(` linear="` + escape(linear) + `"`)
		}
		refs.WriteString("/>\n")
	}
	d = slices.Concat(d[:body[6]], []byte("\n"+refs.String()), d[body[7]:])
	if !b.marked {
		if m := metaEnd.FindIndex(d); m != nil {
			d = insertAt(d, m[0], `<dc:identifier id="`+growID+`" xmlns:dc="http://purl.org/dc/elements/1.1/">`+pdf.IDPrefix+b.ID+"</dc:identifier>\n")
		} else {
			return g, errors.New("the book's description is damaged")
		}
	}
	d, addNav, addNCX := n.refineOPF(d, o)

	out, err := os.Create(dst)
	if err != nil {
		return
	}
	defer func() {
		if e := out.Close(); err == nil {
			err = e
		}
		if err != nil {
			os.Remove(dst)
		}
	}()
	zw := zip.NewWriter(out)
	put := func(name string, data []byte, method uint16) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err == nil {
			_, err = w.Write(data)
		}
		return err
	}
	if err = put("mimetype", []byte("application/epub+zip"), zip.Store); err != nil {
		return
	}
	for _, z := range b.zr.File {
		name, mine := b.name(z)
		if !mine || name == "mimetype" || strings.HasSuffix(name, "/") {
			continue
		}
		var data []byte
		switch name {
		case b.OPF:
			data = d
		case b.NavPath:
			var raw []byte
			if raw, err = ReadEntry(z); err != nil {
				return
			}
			doc, e := ParseHTML(raw)
			if e != nil {
				return g, e
			}
			if nav := findNav(doc); nav != nil {
				if err = n.replaceNav(nav, o); err != nil {
					return
				}
				if data, err = xhtml(doc); err != nil {
					return
				}
			}
		case b.NCXPath:
			data = n.newNCX(o, name, b.Title)
		}
		if data != nil {
			if err = put(name, data, zip.Deflate); err != nil {
				return
			}
			continue
		}
		h := z.FileHeader
		h.Name = name
		r, e := z.OpenRaw()
		if e != nil {
			return g, e
		}
		w, e := zw.CreateRaw(&h)
		if e != nil {
			return g, e
		}
		if _, err = io.Copy(w, r); err != nil {
			return
		}
	}
	for _, p := range names {
		data, e := files[p]()
		if e != nil {
			return g, e
		}
		method := zip.Deflate
		if strings.HasPrefix(kindOf(p), "image/") && kindOf(p) != "image/svg+xml" {
			method = zip.Store
		}
		if err = put(p, data, method); err != nil {
			return
		}
	}
	if addNav {
		if err = put(b.beside(navName), n.newNav(o, b.beside(navName)), zip.Deflate); err != nil {
			return
		}
	}
	if addNCX {
		if err = put(b.beside(ncxName), n.newNCX(o, b.beside(ncxName), b.Title), zip.Deflate); err != nil {
			return
		}
	}
	return g, zw.Close()
}

func sorted[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func kindOf(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".xhtml", ".html", ".htm", ".xml":
		return "application/xhtml+xml"
	case ".css":
		return "text/css"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	}
	return "application/octet-stream"
}

// Take cuts a chapter out of this book, ready to go into another.
func (b *Book) Take(u Unit) (a Insert, err error) {
	from := b.Spine[u.Ch].Path
	raw, err := b.Read(from)
	if err != nil {
		return
	}
	doc, err := ParseHTML(raw)
	if err != nil {
		return
	}
	a = Insert{After: -1, Title: u.Title, Files: map[string]func() ([]byte, error){}}
	base := strings.TrimSuffix(from, path.Ext(from))
	if u.Part {
		base += fmt.Sprintf("-part%d", u.From)
	}
	a.Path = base + ".xhtml"
	if a.Title == "" {
		a.Title = "New chapter"
	}
	if u.Part {
		only(doc, u.From, u.To)
	}
	var gone []*html.Node
	Walk(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode {
			return true
		}
		if n.Data == "script" || n.Data == "iframe" || n.Data == "object" {
			gone = append(gone, n)
			return false
		}
		for i, at := range n.Attr {
			if at.Key != "src" && at.Key != "href" && !strings.HasSuffix(at.Key, ":href") || at.Val == "" {
				continue
			}
			link := at.Val
			if strings.HasPrefix(link, "#") || strings.Contains(strings.SplitN(link, "/", 2)[0], ":") {
				continue // in this page, or on the web
			}
			p := b.Resolve(from, link)
			kind := kindOf(p)
			_, page := b.Chapter(p)
			switch {
			case n.Data == "a" && p == from:
				if k := strings.IndexByte(link, '#'); k >= 0 {
					n.Attr[i].Val = link[k:]
				} else {
					n.Attr[i].Val = "#"
				}
			case n.Data != "a" && !page && b.Has(p) && (kind == "text/css" || strings.HasPrefix(kind, "image/")):
				a.Files[p] = func() ([]byte, error) { return b.Read(p) }
			default:
				n.Attr[i].Val = "#" // it does not come along
				if n.Data == "link" || n.Data == "img" || n.Data == "image" {
					gone = append(gone, n)
				}
			}
		}
		return true
	})
	for _, n := range gone {
		if n.Parent != nil {
			n.Parent.RemoveChild(n)
		}
	}
	a.Doc, err = xhtml(doc)
	a.Doc = bytes.ReplaceAll(a.Doc, []byte("\x00"), nil)
	return
}
