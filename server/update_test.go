package server

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"tezreader/art"
	"tezreader/epub"
	"tezreader/store"
	"tezreader/web/webtest"
)

// tale writes chapters with these numbers.
func tale(t *testing.T, name, title string, nums ...int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	w := func(n, c string) { x, _ := z.Create(n); io.WriteString(x, c) }
	man, sp, nav := "", "", ""
	w("META-INF/container.xml", `<container><rootfiles><rootfile full-path="c.opf"/></rootfiles></container>`)
	for _, i := range nums {
		man += fmt.Sprintf(`<item id="c%d" href="c%d.xhtml" media-type="application/xhtml+xml"/>`, i, i)
		sp += fmt.Sprintf(`<itemref idref="c%d"/>`, i)
		nav += fmt.Sprintf(`<navPoint><navLabel><text>Chapter %d</text></navLabel><content src="c%d.xhtml"/></navPoint>`, i, i)
		w(fmt.Sprintf("c%d.xhtml", i), fmt.Sprintf(`<html xmlns="http://www.w3.org/1999/xhtml"><head><title>x</title></head><body><h1>Chapter %d</h1><p>`, i)+strings.Join(webtest.Prose(i), "</p><p>")+"</p></body></html>")
	}
	w("c.opf", `<package xmlns="http://www.idpf.org/2007/opf"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>`+title+`</dc:title></metadata><manifest><item id="n" href="t.ncx" media-type="application/x-dtbncx+xml"/>`+man+`</manifest><spine toc="n">`+sp+`</spine></package>`)
	w("t.ncx", `<ncx><navMap>`+nav+`</navMap></ncx>`)
	z.Close()
	f.Close()
	return p
}

func upTo(a, b int) (l []int) {
	for ; a <= b; a++ {
		l = append(l, a)
	}
	return
}

type updAnswer struct {
	updView
	Choose []string
}

func (u updAnswer) states() string {
	s := ""
	for _, l := range u.List {
		s += l.State[:1]
	}
	return s
}

func (u updAnswer) fresh() (l []int) {
	for i, x := range u.List {
		if x.State == "new" {
			l = append(l, i)
		}
	}
	return
}

// numbers reads which chapter stands where, from the text itself.
func (c tc) numbers(id string) (l []int) {
	c.t.Helper()
	b, err := c.s.book(id)
	if err != nil {
		c.t.Fatal(err)
	}
	for i := range b.Spine {
		p, _ := b.Paragraphs(i)
		n, k := 0, slices.IndexFunc(p, func(s string) bool { return strings.HasPrefix(s, "Line 1 of") })
		if k >= 0 {
			fmt.Sscanf(p[k], "Line 1 of chapter %d.", &n)
		}
		l = append(l, n)
	}
	return
}

func want(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestUpdateFromFile(t *testing.T) {
	d := t.TempDir()
	c := webServer(t, filepath.Join(d, "data"), filepath.Join(d, "lib"))
	src := tale(t, "old.epub", "Harbour", 1, 2, 5, 6)
	before, _ := os.ReadFile(src)
	var o struct{ Book store.Entry }
	c.must("/api/open", M{"path": src}, &o)
	id := o.Book.ID
	c.s.copies.Wait()
	st := c.s.St
	st.PutEdits(id, 2, map[int]epub.Edit{1: {Text: "FIVE", Tr: true}})
	st.PutEdits(id, 3, map[int]epub.Edit{1: {Text: "SIX"}})
	st.PutMark(id, store.Mark{ID: "m3", Ch: 3, Block: 1, Note: "a note"})
	st.SetSpeaker(id, 2, 3, "Mira")
	st.SetProgress(id, store.Progress{Ch: 2, Block: 4, Frac: 0.625})
	st.SetRefined(id, epub.Refined{TOC: []epub.TOC{{Title: "One", Ch: 0}, {Title: "Two", Ch: 1}, {Title: "Five", Ch: 2}, {Title: "Six", Ch: 3}}})
	store.Save(filepath.Join(st.BookDir(id), "pictures", "pictures.json"), art.Album{Pictures: []art.Picture{{ID: "a", Ch: 2, Placed: true, Kept: true}}})

	// The new one has other words in chapters 1 and 5.
	next := tale(t, "new.epub", "Harbour", upTo(1, 8)...)
	var u updAnswer
	c.must("/api/update/file", M{"b": id, "path": next}, &u)
	want(t, "states", u.states(), "hhnnhhnn")
	want(t, "doubt and gap", u.Doubt+u.Gap, "")
	want(t, "have", []int{u.Chapters, u.Have}, []int{8, 4})
	if err := c.call("/api/update/apply", M{"b": id, "add": []int{}}, nil); err == nil {
		t.Error("nothing chosen, but it worked")
	}
	var r struct{ Added, Replaced, Kept int }
	c.must("/api/update/apply", M{"b": id, "add": u.fresh()}, &r)
	want(t, "added", r.Added, 4)
	want(t, "chapters", c.numbers(id), upTo(1, 8))
	want(t, "edited", st.Edited(id), []int{4, 5})
	want(t, "edit", st.Edits(id, 4)[1].Text+st.Edits(id, 5)[1].Text, "FIVESIX")
	want(t, "mark", st.Marks(id)[0].Ch, 5)
	v, _ := st.Voices(id)
	want(t, "voice", v.Lines, map[string]string{"4:3": "Mira"})
	e, _ := st.Get(id)
	want(t, "progress", e.Progress, store.Progress{Ch: 4, Block: 4, Frac: 4.5 / 8})
	a, _ := art.Load(st.BookDir(id))
	want(t, "picture", a.Pictures[0].Ch, 4)
	toc := ""
	for _, x := range st.Refined(id).TOC {
		toc += fmt.Sprint(x.Title, x.Ch, " ")
	}
	want(t, "toc", toc, "One0 Two1 Chapter 32 Chapter 43 Five4 Six5 Chapter 76 Chapter 87 ")
	now, _ := os.ReadFile(src)
	want(t, "the file it came from", string(now) == string(before), true)

	// A window that still has the old numbers.
	q := httptest.NewRequest("GET", "/api/chapter?b="+id+"&ch=2", nil)
	q.Header.Set("X-Place", id+":0")
	w := httptest.NewRecorder()
	c.s.ServeHTTP(w, q)
	want(t, "old window", []any{w.Code, w.Header().Get("X-Moved")}, []any{400, "1"})
	c.must("/api/progress", M{"b": id, "ch": 0, "shift": 0}, nil)

	// Back again, with a note made since.
	st.PutMark(id, store.Mark{ID: "m0", Ch: 0, Block: 1, Note: "later"})
	var back struct{ Undo bool }
	c.must("/api/update?b="+id, nil, &back)
	want(t, "undo", back.Undo, true)
	c.must("/api/update/undo", M{"b": id}, nil)
	want(t, "chapters after undo", c.numbers(id), []int{1, 2, 5, 6})
	want(t, "edited after undo", st.Edited(id), []int{2, 3})
	want(t, "marks after undo", len(st.Marks(id)), 2)
	e, _ = st.Get(id)
	want(t, "progress after undo", e.Progress, store.Progress{Ch: 2, Block: 4, Frac: 0.625})
	want(t, "toc after undo", len(st.Refined(id).TOC), 4)
	c.must("/api/update?b="+id, nil, &back)
	want(t, "undo twice", back.Undo, false)
	want(t, "same novel", len(st.Library()), 1)
}

func TestUpdateReplace(t *testing.T) {
	d := t.TempDir()
	c := webServer(t, filepath.Join(d, "data"), filepath.Join(d, "lib"))
	var o struct{ Book store.Entry }
	c.must("/api/open", M{"path": tale(t, "old.epub", "Harbour", 1, 2, 3)}, &o)
	id := o.Book.ID
	c.s.copies.Wait()
	c.s.St.PutEdits(id, 1, map[int]epub.Edit{1: {Text: "MINE"}})
	// Chapters 11 to 13 are numbered 1 to 3 here, so they are other text.
	p := tale(t, "x.epub", "Harbour", 11, 12, 13, 4)
	z, _ := epub.Open(p)
	dst := filepath.Join(d, "y.epub")
	f, _ := os.Create(dst)
	w := zip.NewWriter(f)
	for _, x := range z.Entries() {
		data, _ := epub.ReadEntry(x)
		e, _ := w.Create(x.Name)
		e.Write([]byte(strings.ReplaceAll(string(data), "Chapter 1", "Chapter ")))
	}
	w.Close()
	f.Close()
	z.Close()
	var u updAnswer
	c.must("/api/update/file", M{"b": id, "path": dst}, &u)
	want(t, "states", u.states(), "cccn")
	want(t, "doubt", u.Doubt != "", true)
	var r struct{ Added, Replaced, Kept int }
	c.must("/api/update/apply", M{"b": id, "add": u.fresh(), "replace": true}, &r)
	want(t, "result", r, struct{ Added, Replaced, Kept int }{1, 2, 1})
	want(t, "chapters", c.numbers(id), []int{11, 2, 13, 4})
	want(t, "edit", c.s.St.Edits(id, 1)[1].Text, "MINE")
	c.must("/api/update/undo", M{"b": id}, nil)
	want(t, "back", c.numbers(id), []int{1, 2, 3})
	// Another novel, and a ZIP with several.
	c.must("/api/update/file", M{"b": id, "path": tale(t, "z.epub", "Iron", 20, 21)}, &u)
	want(t, "gap and doubt", []bool{u.Doubt != "", u.Gap != ""}, []bool{true, true})
	if err := c.call("/api/update/file", M{"b": id, "path": filepath.Join(d, "none.epub")}, nil); err == nil {
		t.Error("no such file")
	}
}

func TestUpdateFromLink(t *testing.T) {
	site := webtest.New(8)
	h := httptest.NewServer(site)
	defer h.Close()
	for _, walk := range []bool{false, true} {
		site.N.Store(8)
		d := t.TempDir()
		c := webServer(t, filepath.Join(d, "data"), filepath.Join(d, "lib"))
		var o struct{ Book store.Entry }
		c.must("/api/open", M{"path": tale(t, "old.epub", "Harbour Lights", 1, 2, 5, 6)}, &o)
		id := o.Book.ID
		c.s.copies.Wait()
		c.s.St.PutEdits(id, 2, map[int]epub.Edit{1: {Text: "FIVE"}})
		link := h.URL + "/fiction/77/harbour-lights"
		all := upTo(1, 8)
		if walk {
			link = h.URL + "/b/long-road/c/96-x"
			all = []int{1, 2, 5, 6, 7, 8}
		}
		var u updAnswer
		c.must("/api/update/link", M{"b": id, "url": link}, &u)
		if !walk {
			want(t, "states", u.states(), "hhnnhhnn")
		} else {
			want(t, "walk", u.states(), "n")
		}
		want(t, "doubt", u.Doubt, "")
		var r struct{ Added int }
		c.must("/api/update/apply", M{"b": id, "add": u.fresh()}, &r)
		st := c.idle()
		want(t, "error", st.Last.Err, "")
		want(t, "chapters", c.numbers(id), all)
		at := slices.Index(all, 5)
		want(t, "edit", c.s.St.Edits(id, at)[1].Text, "FIVE")
		// Two more come out.
		site.N.Store(10)
		c.must("/api/web/update", M{"b": id}, nil)
		want(t, "added later", c.idle().Last.Added, 2)
		want(t, "chapters later", c.numbers(id), append(all, 9, 10))
		c.must("/api/web/update", M{"b": id}, nil)
		want(t, "added again", c.idle().Last.Added, 0)
		// A file brings three; the site must not bring them again.
		c.must("/api/update/file", M{"b": id, "path": tale(t, "new.epub", "Harbour Lights", upTo(8, 13)...)}, &u)
		c.must("/api/update/apply", M{"b": id, "add": u.fresh()}, nil)
		site.N.Store(14)
		c.must("/api/web/update", M{"b": id}, nil)
		c.idle()
		want(t, "file, then site", c.numbers(id), append(slices.Clone(all), upTo(9, 14)...))
		if _, err := os.Stat(filepath.Join(c.s.St.BookDir(id), "web.json")); err == nil {
			t.Error("an older app would build this book anew")
		}
	}
}

// A file that starts with chapter 11, and a site that has them all.
func TestUpdateFirstChaptersMissing(t *testing.T) {
	site := webtest.New(33)
	h := httptest.NewServer(site)
	defer h.Close()
	for link, pages := range map[string]int{
		"/fiction/77/harbour-lights": 1 + 10 + 3,     // a list
		"/b/long-road":               1 + 33,         // no list, and addresses that say nothing
		"/b/long-road/c/18-x":        1 + 1 + 33,     // the first chapter
		"/n/plain/1":                 1 + 1 + 11 + 3, // no list, but addresses count
	} {
		t.Run(link, func(t *testing.T) {
			d := t.TempDir()
			c := webServer(t, filepath.Join(d, "data"), filepath.Join(d, "lib"))
			var o struct {
				Book store.Entry
				Gap  string
			}
			c.must("/api/open", M{"path": tale(t, "old.epub", "Long Road", upTo(11, 30)...)}, &o)
			id := o.Book.ID
			want(t, "gap", o.Gap, "Chapters 1 to 10 are missing")
			c.s.copies.Wait()
			c.s.St.PutEdits(id, 0, map[int]epub.Edit{1: {Text: "ELEVEN"}})
			c.must("/api/progress", M{"b": id, "ch": 4, "block": 2, "frac": 0.2}, nil)
			var u updAnswer
			site.Hits.Store(0)
			c.must("/api/update/link", M{"b": id, "url": h.URL + link}, &u)
			c.must("/api/update/apply", M{"b": id, "add": u.fresh()}, nil)
			want(t, "error", c.idle().Last.Err, "")
			want(t, "chapters", c.numbers(id), upTo(1, 33))
			want(t, "edit", c.s.St.Edits(id, 10)[1].Text, "ELEVEN")
			e, _ := c.s.St.Get(id)
			want(t, "place", e.Progress.Ch, 14)
			c.must("/api/open", M{"id": id}, &o)
			want(t, "no gap", o.Gap, "")
			if n := int(site.Hits.Load()); n > pages+1 {
				t.Errorf("%d pages, not about %d", n, pages)
			}
			c.must("/api/web/update", M{"b": id}, nil)
			want(t, "nothing more", c.idle().Last.Added, 0)
		})
	}
}

func TestUpdateWebNovelFromFile(t *testing.T) {
	site := webtest.New(4)
	h := httptest.NewServer(site)
	defer h.Close()
	d := t.TempDir()
	c := webServer(t, filepath.Join(d, "data"), filepath.Join(d, "lib"))
	id := c.add(h.URL+"/fiction/77/harbour-lights", 0)
	c.idle()
	want(t, "from the site", c.numbers(id), upTo(1, 4))
	var u updAnswer
	c.must("/api/update/file", M{"b": id, "path": tale(t, "new.epub", "Harbour Lights", upTo(1, 6)...)}, &u)
	want(t, "new", len(u.fresh()), 2)
	c.must("/api/update/apply", M{"b": id, "add": u.fresh()}, nil)
	site.N.Store(7)
	c.must("/api/web/update", M{"b": id}, nil)
	c.idle()
	want(t, "chapters", c.numbers(id), upTo(1, 7))
	// Once more from the file, and back.
	c.must("/api/update/file", M{"b": id, "path": tale(t, "new2.epub", "Harbour Lights", upTo(1, 9)...)}, &u)
	c.must("/api/update/apply", M{"b": id, "add": u.fresh()}, nil)
	want(t, "chapters", c.numbers(id), upTo(1, 9))
	c.must("/api/update/undo", M{"b": id}, nil)
	want(t, "undone", c.numbers(id), upTo(1, 7))
	o := c.open(id)
	want(t, "waits", o.Web != nil && o.Web.Paused, true)
	site.N.Store(8)
	c.must("/api/web/update", M{"b": id}, nil)
	c.idle()
	want(t, "goes on", c.numbers(id), upTo(1, 8))
}

// The first file of a novel that grew since must not come in its place.
func TestUpdateOpenFirstFileAgain(t *testing.T) {
	d := t.TempDir()
	c := webServer(t, filepath.Join(d, "data"), filepath.Join(d, "lib"))
	src := tale(t, "old.epub", "Harbour", 1, 2, 5, 6)
	var o struct{ Book store.Entry }
	c.must("/api/open", M{"path": src}, &o)
	id := o.Book.ID
	c.s.copies.Wait()
	var u updAnswer
	c.must("/api/update/file", M{"b": id, "path": tale(t, "new.epub", "Harbour", upTo(1, 8)...)}, &u)
	c.must("/api/update/apply", M{"b": id, "add": u.fresh()}, nil)
	drop := func() { // as after a new start of the app
		c.s.swapBook(id, func() error { return nil })
		c.must("/api/open", M{"path": src}, &o)
		c.s.copies.Wait()
		want(t, "id", o.Book.ID, id)
	}
	drop()
	want(t, "chapters", o.Book.Chapters, 8)
	want(t, "text", c.numbers(id), upTo(1, 8))
	c.must("/api/remove", M{"b": id}, nil)
	drop()
	want(t, "chapters after removing it", o.Book.Chapters, 8)
	want(t, "text after removing it", c.numbers(id), upTo(1, 8))
}
