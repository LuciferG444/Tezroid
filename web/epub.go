package web

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"tezreader/epub"
	"tezreader/store"
)

// The prefix the app already knows for books it made itself: what follows is
// the novel's id, so the id stays the same while the file grows.
const idPrefix = "urn:tezreader:pdf:"

// ID names a novel after its page.
func ID(link string) string {
	h := sha1.Sum([]byte("web:" + strings.TrimSuffix(link, "/")))
	return hex.EncodeToString(h[:])[:16]
}

// Chapter is a chapter in the book. Bad means its text could not be fetched
// yet; a short note stands in its place.
type Chapter struct {
	Link
	Bad bool `json:"bad,omitempty"`
	At  int  `json:"at,omitempty"` // its place in a Grown book, from 1
}

type Book struct {
	ID, URL, Title, Author, About, Lang string
	Cover                               []byte // only for a new book
	Chapters                            []Chapter
}

// Part is the new content of one chapter.
type Part struct {
	HTML     string
	Pictures map[string][]byte // name in HTML -> picture
}

const css = `body{margin:5%;line-height:1.5}h1{text-align:center;line-height:1.25;margin:1.5em 0}p{margin:0 0 .8em}img{max-width:100%}figure{margin:1em 0;text-align:center}hr{border:0;text-align:center;margin:1.4em 0}hr::before{content:"* * *"}table{border-collapse:collapse;margin:1em auto}td{border:1px solid;padding:.3em .7em}td p{margin:0}`

// esc escapes text and leaves out what XML does not allow.
func esc(s string) string { return html.EscapeString(xmlText(s)) }

func chapterFile(i int) string { return fmt.Sprintf("text/c%05d.xhtml", i+1) }

// Build writes the EPUB. What parts does not hold is copied from old.
func Build(old []byte, b Book, parts map[int]Part) ([]byte, error) {
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	put := func(name string, data []byte, method uint16) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err == nil {
			_, err = w.Write(data)
		}
		return err
	}
	if err := put("mimetype", []byte("application/epub+zip"), zip.Store); err != nil {
		return nil, err
	}
	have, pics := map[string]bool{}, []string{}
	cover := ""
	if old != nil {
		zr, err := zip.NewReader(bytes.NewReader(old), int64(len(old)))
		if err != nil {
			return nil, errors.New("the novel's file in the library is damaged")
		}
		for _, z := range zr.File {
			dir := path.Dir(z.Name)
			if dir != "text" && dir != "pictures" && !strings.HasPrefix(z.Name, "cover.") {
				continue
			}
			i := 0
			if n, _ := fmt.Sscanf(z.Name, "text/c%05d.xhtml", &i); n == 1 {
				if _, again := parts[i-1]; again {
					continue
				}
			}
			r, err := z.OpenRaw()
			if err != nil {
				return nil, err
			}
			h := z.FileHeader
			w, err := zw.CreateRaw(&h)
			if err == nil {
				_, err = io.Copy(w, r)
			}
			if err != nil {
				return nil, err
			}
			have[z.Name] = true
			if dir == "pictures" {
				pics = append(pics, z.Name)
			} else if dir == "." {
				cover = z.Name
			}
		}
	}
	if cover == "" && len(b.Cover) > 0 {
		if x := imageExt[sniff(b.Cover)]; x != "" {
			cover = "cover" + x
			if err := put(cover, b.Cover, zip.Store); err != nil {
				return nil, err
			}
		}
	}
	var man, spine, nav strings.Builder
	for i, c := range b.Chapters {
		name := chapterFile(i)
		if p, ok := parts[i]; ok {
			body, files := p.page(c.Title)
			for file, data := range files {
				if !have[file] {
					have[file] = true
					pics = append(pics, file)
					if err := put(file, data, zip.Store); err != nil {
						return nil, err
					}
				}
			}
			if err := put(name, body, zip.Deflate); err != nil {
				return nil, err
			}
		} else if !have[name] {
			return nil, fmt.Errorf("chapter %d is missing", i+1)
		}
		fmt.Fprintf(&man, `<item id="c%d" href="%s" media-type="application/xhtml+xml"/>`, i+1, name)
		fmt.Fprintf(&spine, `<itemref idref="c%d"/>`, i+1)
		fmt.Fprintf(&nav, `<li><a href="%s">%s</a></li>`, name, esc(c.Title))
	}
	for i, p := range pics {
		fmt.Fprintf(&man, `<item id="p%d" href="%s" media-type="%s"/>`, i+1, p, mime(p))
	}
	if cover != "" {
		fmt.Fprintf(&man, `<item id="cover" href="%s" media-type="%s" properties="cover-image"/>`, cover, mime(cover))
	}
	opt := func(tag, v string) string {
		if v == "" {
			return ""
		}
		return "<dc:" + tag + ">" + esc(v) + "</dc:" + tag + ">"
	}
	lang := b.Lang
	if lang == "" || len(lang) > 3 {
		lang = "und"
	}
	for _, f := range [][2]string{
		{"META-INF/container.xml", `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="book.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`},
		{"book.css", css},
		{"contents.xhtml", strings.Replace(string(sheet("Contents", `<nav epub:type="toc"><ol>`+nav.String()+`</ol></nav>`)), "../book.css", "book.css", 1)},
		{"book.opf", `<?xml version="1.0" encoding="utf-8"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:identifier id="id">` + idPrefix + b.ID + `</dc:identifier><dc:title>` + esc(b.Title) + `</dc:title>` + opt("creator", b.Author) + `<dc:language>` + esc(lang) + `</dc:language>` + opt("description", b.About) + opt("source", b.URL) + `<meta property="dcterms:modified">2000-01-01T00:00:00Z</meta></metadata><manifest><item id="nav" href="contents.xhtml" media-type="application/xhtml+xml" properties="nav"/><item id="css" href="book.css" media-type="text/css"/>` + man.String() + `</manifest><spine>` + spine.String() + `</spine></package>`},
	} {
		if err := put(f[0], []byte(f[1]), zip.Deflate); err != nil {
			return nil, err
		}
	}
	err := zw.Close()
	return out.Bytes(), err
}

func sheet(title, body string) []byte {
	return []byte(`<?xml version="1.0" encoding="utf-8"?><!DOCTYPE html><html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops"><head><title>` + esc(title) + `</title><link rel="stylesheet" type="text/css" href="../book.css"/></head><body>` + body + `</body></html>`)
}

// page writes a chapter that stands in the folder text, and its pictures.
func (p Part) page(title string) ([]byte, map[string][]byte) {
	body, files := p.HTML, map[string][]byte{}
	for k, data := range p.Pictures {
		x := imageExt[sniff(data)]
		if x == "" {
			continue
		}
		h := sha1.Sum(data)
		file := "pictures/" + hex.EncodeToString(h[:])[:20] + x
		files[file] = data
		body = strings.ReplaceAll(body, k, `<figure><img src="../`+file+`" alt=""/></figure>`)
	}
	return sheet(title, "<h1>"+esc(title)+"</h1>\n"+pictureMark.ReplaceAllString(body, "")), files
}

// Insert makes a chapter ready to go into a book that was not built here.
func (p Part) Insert(i int, title string) epub.Insert {
	doc, files := p.page(title)
	a := epub.Insert{After: -1, Title: title, Path: chapterFile(i), Doc: doc, Files: map[string]func() ([]byte, error){"book.css": func() ([]byte, error) { return []byte(css), nil }}}
	for name, data := range files {
		a.Files[name] = func() ([]byte, error) { return data, nil }
	}
	return a
}

var pictureMark = regexp.MustCompile("\x00[^\x00\x01]*[\x00\x01]\n?")

func sniff(b []byte) string { return http.DetectContentType(b) }

func mime(name string) string {
	for t, x := range imageExt {
		if strings.HasSuffix(name, x) {
			return t
		}
	}
	return "application/octet-stream"
}

/* ---------- what the library keeps beside the book ---------- */

// A novel that was built from a website has web.json. One that came from a file
// and gets its new chapters from a website has link.json, because its chapters
// must be added to the book it is, not built again.
const (
	infoFile = "web.json"
	linkFile = "link.json"
)

// Info says where a novel came from and which chapters it has.
type Info struct {
	URL      string    `json:"url"`
	Walk     bool      `json:"walk,omitempty"`
	Chapters []Chapter `json:"chapters"`          // in the book, in its order
	Wait     []Link    `json:"wait,omitempty"`    // on the site, not in the book yet
	Going    bool      `json:"going,omitempty"`   // a download was under way
	New      bool      `json:"new,omitempty"`     // the first download is not complete
	Paused   bool      `json:"paused,omitempty"`  // the person stopped it
	Fresh    int       `json:"fresh,omitempty"`   // added since the novel was last opened
	Checked  int64     `json:"checked,omitempty"` // milliseconds
	Err      string    `json:"err,omitempty"`     // why the last check did not work
	Grown    bool      `json:"-"`                 // it has link.json

	// Near holds, for a chapter to come whose title has no number, the chapter
	// before it on the site and the next one that is in the book.
	Near map[string][2]string `json:"near,omitempty"`
}

func Load(dir string) (*Info, error) {
	i := &Info{}
	data, err := os.ReadFile(filepath.Join(dir, linkFile))
	if i.Grown = err == nil; !i.Grown {
		if data, err = os.ReadFile(filepath.Join(dir, infoFile)); err != nil {
			return nil, err
		}
	}
	return i, json.Unmarshal(data, i)
}

// Save writes the one file that fits and removes the other.
func (i *Info) Save(dir string) error {
	name, other := infoFile, linkFile
	if i.Grown {
		name, other = other, name
	}
	if err := store.Save(filepath.Join(dir, name), i); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, other)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// InfoFiles are the names of the files above.
var InfoFiles = []string{infoFile, linkFile}

func (i *Info) Links() []Link {
	out := make([]Link, len(i.Chapters))
	for k, c := range i.Chapters {
		out[k] = c.Link
	}
	return out
}
