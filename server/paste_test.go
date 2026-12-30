package server

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tezreader/epub"
	"tezreader/store"
)

func pasteServer(t *testing.T) tc {
	d := t.TempDir()
	return webServer(t, filepath.Join(d, "data"), filepath.Join(d, "lib"))
}

func (c tc) keep(path string) string {
	c.t.Helper()
	var o struct{ Book store.Entry }
	c.must("/api/open", M{"path": path}, &o)
	c.s.copies.Wait()
	return o.Book.ID
}

func (c tc) fails(path string, body any) string {
	if err := c.call(path, body, nil); err != nil {
		return err.Error()
	}
	return ""
}

func said(n int) string {
	return fmt.Sprintf("<p>Pasted words of number %d, long enough to be a paragraph.</p><p>And <b>more</b> of it.</p>", n)
}

func (c tc) starts(id string) (l []string) {
	c.t.Helper()
	b, err := c.s.book(id)
	if err != nil {
		c.t.Fatal(err)
	}
	for _, t := range b.TOC {
		l = append(l, t.Title)
	}
	return
}

func TestPasteChapters(t *testing.T) {
	c := pasteServer(t)
	id := c.keep(tale(t, "p.epub", "Pasted", 1, 2, 3, 8, 10))
	c.s.St.PutEdits(id, 3, map[int]epub.Edit{1: {Text: "mine", Src: "manual"}})
	var v pasteView
	c.must("/api/chapters?b="+id, nil, &v)
	if !v.Numbered || !reflect.DeepEqual(v.Missing, [][2]int{{4, 7}, {9, 9}}) || v.Next != 11 {
		t.Fatalf("%+v", v)
	}
	// Each one that comes next, in the order the window offers them.
	n, seen := epub.NextMissing(v.Missing, v.Next, 0), []int{}
	for range 7 {
		seen = append(seen, n)
		v = pasteView{}
		c.must("/api/chapters/add", map[string]any{"b": id, "num": n, "html": said(n)}, &v)
		n = epub.NextMissing(v.Missing, v.Next, n)
	}
	if !reflect.DeepEqual(seen, []int{4, 5, 6, 7, 9, 11, 12}) {
		t.Fatal(seen)
	}
	names := []string{}
	for i := 1; i <= 12; i++ {
		names = append(names, fmt.Sprintf("Chapter %d", i))
	}
	if got := c.starts(id); !reflect.DeepEqual(got, names) {
		t.Fatal(got)
	}
	b, _ := c.s.book(id)
	if p, _ := b.Paragraphs(8); len(p) != 3 || !strings.Contains(p[1], "number 9,") || p[2] != "And <strong>more</strong> of it." {
		t.Fatal(p)
	}
	if e := c.s.St.Edits(id, 7); e[1].Text != "mine" {
		t.Fatal("the change in chapter 8 did not move along")
	}
	for _, bad := range []map[string]any{
		{"b": id, "num": 8, "html": said(8)}, {"b": id, "num": 13, "html": "<p> </p>"}, {"b": id, "num": 13, "title": "Chapter 14", "html": said(1)}, {"b": id, "html": said(1)},
	} {
		if c.fails("/api/chapters/add", bad) == "" {
			t.Error("accepted", bad)
		}
	}
	// Titles, and a chapter without a number.
	c.must("/api/chapters/add", map[string]any{"b": id, "num": 13, "title": "The Lamp", "html": said(13)}, &v)
	c.must("/api/chapters/add", map[string]any{"b": id, "title": "Side story", "after": 0, "html": said(0)}, &v)
	if got := c.starts(id); got[1] != "Side story" || got[13] != "Chapter 13: The Lamp" || v.At != 1 {
		t.Fatal(got, v.At)
	}
	// Other text for chapter 8, which has a change and a note.
	c.s.St.PutMark(id, store.Mark{Ch: 8, Block: 1, Note: "look here", Quote: "x"})
	req := map[string]any{"b": id, "ch": 8, "title": "Chapter 8: New", "html": said(88)}
	if e := c.fails("/api/chapters/replace", req); !strings.Contains(e, "notes or changes") {
		t.Fatal(e)
	}
	req["force"] = true
	c.must("/api/chapters/replace", req, &v)
	b, _ = c.s.book(id)
	p, _ := b.Paragraphs(8)
	m := c.s.St.Marks(id)
	if len(p) != 3 || p[0] != "Chapter 8: New" || !strings.Contains(p[1], "number 88") || len(c.s.St.Edits(id, 8)) != 0 || len(m) != 1 || m[0].Block != -1 || c.starts(id)[8] != "Chapter 8: New" {
		t.Fatal(p, m, c.starts(id))
	}
	c.must("/api/update/undo", map[string]any{"b": id}, nil)
	b, _ = c.s.book(id)
	if p, _ := b.Paragraphs(8); strings.Contains(p[1], "Pasted") {
		t.Fatal(p)
	}
}

func TestBoldChoice(t *testing.T) {
	c := pasteServer(t)
	id := c.keep(tale(t, "b.epub", "Bold", 1, 2))
	c.must("/api/format", map[string]any{"b": id, "ch": 0, "items": []map[string]any{{"block": 1, "text": "A <b>dark</b> room"}}}, nil)
	var v struct{ HTML string }
	c.must("/api/chapter?b="+id+"&ch=0", nil, &v)
	if !strings.Contains(v.HTML, "A <b>dark</b> room") || !strings.Contains(v.HTML, "font-weight:normal") {
		t.Fatal(v.HTML)
	}
	c.must("/api/edit", map[string]any{"b": id, "ch": 0, "block": 1, "text": "A <b>dark</b> hall"}, nil)
	var o struct{ Bold string }
	c.must("/api/bold", map[string]any{"b": id, "bold": "off"}, &o)
	c.must("/api/chapter?b="+id+"&ch=0", nil, &v)
	if o.Bold != "off" || !strings.Contains(v.HTML, "A <b>dark</b> hall") {
		t.Fatal(o, v.HTML)
	}
	// Chapters can be added right after it: no old copy keeps the file busy.
	c.s.mu.Lock()
	n := len(c.s.closing)
	c.s.mu.Unlock()
	if n == 0 {
		t.Error("the book from before is not known, so Windows could not replace its file")
	}
	c.must("/api/chapters/add", M{"b": id, "num": 3, "html": said(3)}, nil)
	if c.fails("/api/bold", map[string]any{"b": id, "bold": "x"}) == "" {
		t.Error("accepted")
	}
}

func TestUnreadStaysAtTheStart(t *testing.T) {
	c := pasteServer(t)
	id := c.keep(tale(t, "u.epub", "Unread", 3, 4, 5))
	c.must("/api/chapters/add", M{"b": id, "num": 1, "html": said(1)}, nil)
	if e, _ := c.s.St.Get(id); e.Progress != (store.Progress{}) {
		t.Error(e.Progress)
	}
}
