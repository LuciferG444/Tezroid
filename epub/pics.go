package epub

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// Pic is an illustration that goes after paragraph Block of chapter Ch in an
// exported book.
type Pic struct {
	ID, File, Caption string
	Ch, Block         int
}

const picDir = "tez-pictures"

func (b *Book) picPath(p Pic) string { return path.Join(path.Dir(b.OPF), picDir, p.ID+".jpg") }

// placePics adds the pictures of one chapter. blocks are its paragraphs.
func (b *Book) placePics(blocks []*html.Node, file string, pics []Pic) {
	last := map[*html.Node]*html.Node{}
	for _, p := range pics {
		if len(blocks) == 0 {
			return
		}
		at := blocks[min(max(p.Block, 0), len(blocks)-1)]
		// A picture inside a list or table would break it, so it goes after.
		for n := at.Parent; n != nil && n.Data != "body"; n = n.Parent {
			switch n.Data {
			case "ul", "ol", "dl", "table":
				at = n
			}
		}
		if at.Parent == nil {
			continue
		}
		box := element("div")
		SetAttr(box, "class", picDir)
		SetAttr(box, "style", "margin:1em 0;text-align:center;page-break-inside:avoid")
		img := element("img")
		SetAttr(img, "src", relative(path.Dir(file), b.picPath(p)))
		SetAttr(img, "alt", p.Caption)
		SetAttr(img, "style", "max-width:100%;max-height:95vh")
		box.AppendChild(img)
		if p.Caption != "" {
			c := element("p")
			SetAttr(c, "style", "text-align:center;font-size:0.85em")
			c.AppendChild(&html.Node{Type: html.TextNode, Data: p.Caption})
			box.AppendChild(c)
		}
		prev := at
		if last[at] != nil {
			prev = last[at]
		}
		at.Parent.InsertBefore(box, prev.NextSibling)
		last[at] = box
	}
}

func relative(from, to string) string {
	a, b := strings.Split(path.Clean("/"+from), "/")[1:], strings.Split(path.Clean("/"+to), "/")[1:]
	if a[0] == "" {
		a = nil
	}
	i := 0
	for i < len(a) && i < len(b)-1 && a[i] == b[i] {
		i++
	}
	out := make([]string, 0, len(a)+len(b))
	for range a[i:] {
		out = append(out, "..")
	}
	for _, s := range b[i:] {
		out = append(out, url.PathEscape(s))
	}
	return strings.Join(out, "/")
}

var manifestEnd = regexp.MustCompile(`</([A-Za-z][\w.-]*:)?manifest\s*>`)

// listPics adds the pictures to the book's file list.
func listPics(opf []byte, pics []Pic) []byte {
	m := manifestEnd.FindSubmatchIndex(opf)
	if m == nil || len(pics) == 0 {
		return opf
	}
	pre := ""
	if m[2] >= 0 {
		pre = string(opf[m[2]:m[3]])
	}
	var s strings.Builder
	for _, p := range pics {
		s.WriteString("<" + pre + `item id="tez-pic-` + p.ID + `" href="` + picDir + "/" + p.ID + `.jpg" media-type="image/jpeg"/>` + "\n")
	}
	return append(append(append([]byte{}, opf[:m[0]]...), s.String()...), opf[m[0]:]...)
}
