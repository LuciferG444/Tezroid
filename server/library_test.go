package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"tezreader/epub"
	"tezreader/store"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Data from the older hidden folder has to arrive complete in the library folder.
func TestLibraryFromBefore(t *testing.T) {
	d := t.TempDir()
	src := filepath.Join(d, "n.epub")
	novel(t, src, 2, 3)
	b, err := epub.Open(src)
	must(t, err)
	id := b.ID
	b.Close()
	data, lib := filepath.Join(d, "data"), filepath.Join(d, "lib")
	put := func(p, s string) {
		p = filepath.Join(data, p)
		must(t, os.MkdirAll(filepath.Dir(p), 0o700))
		must(t, os.WriteFile(p, []byte(s), 0o600))
	}
	l, _ := json.Marshal(map[string]any{
		id:                 M{"id": id, "title": "My: Demons?", "path": src, "chapters": 2, "rating": 4, "progress": M{"ch": 1, "block": 1, "frac": .5}, "collections": []string{"Best"}},
		"00000000000000aa": M{"id": "00000000000000aa", "title": "My Demons", "path": filepath.Join(d, "gone.epub")},
	})
	put("library.json", string(l))
	put("collections.json", `["Best"]`)
	put("rules.json", `[{"id":"1","find":"zzz","replace":"yyy"}]`)
	put("settings.json", `{"parallel":3}`)
	put("books/"+id+"/marks.json", `[{"id":"m","ch":0,"block":1,"note":"hello"}]`)
	put("books/"+id+"/edits/0.json", `{"1":{"t":"Edited","a":1}}`)
	put("books/00000000000000aa/names.json", `{"a":"b"}`)

	s, err := New(data, lib, fstest.MapFS{})
	must(t, err)
	s.CopyAll()
	s.copies.Wait()
	e, _ := s.St.Get(id)
	if e.Rating != 4 || e.Progress.Ch != 1 || e.Folder == "" || !strings.HasPrefix(e.Folder, "My Demons") || e.File != "My Demons.epub" {
		t.Fatalf("%+v", e)
	}
	if o, _ := s.St.Get("00000000000000aa"); strings.EqualFold(o.Folder, e.Folder) || o.Folder == "" || s.St.Names(o.ID)["a"] != "b" {
		t.Fatalf("%+v", o)
	}
	if s.St.Marks(id)[0].Note != "hello" || s.St.Edits(id, 0)[1].Text != "Edited" || len(s.St.Rules("")) != 1 || s.set.Parallel != 3 {
		t.Fatal("something was lost", s.St.Marks(id), s.St.Edits(id, 0), s.St.Rules(""), s.set.Parallel)
	}
	must(t, os.Remove(src)) // the original is no longer needed
	if _, err := s.book(id); err != nil {
		t.Fatal(err)
	}
	s.closeBooks()

	// A renamed folder is found again.
	must(t, os.Rename(filepath.Join(lib, e.Folder), filepath.Join(lib, "Renamed")))
	s, err = New(data, filepath.Join(d, "other"), fstest.MapFS{})
	must(t, err)
	if s.St.Root() != lib || s.St.BookDir(id) != filepath.Join(lib, "Renamed") {
		t.Fatal(s.St.Root(), s.St.BookDir(id))
	}

	// Moving keeps everything and leaves the old folder.
	to := filepath.Join(d, "new")
	if s.St.MoveTo(filepath.Join(lib, "inside")) == nil {
		t.Fatal("moved into itself")
	}
	must(t, s.St.MoveTo(to))
	must(t, s.setLibrary(to))
	if _, err := s.book(id); err != nil || s.St.Marks(id)[0].Note != "hello" || !store.IsLibrary(lib) {
		t.Fatal(err)
	}
	s.closeBooks()

	// A missing library does not stop the app, and old data does not come back.
	must(t, os.RemoveAll(to))
	s, err = New(data, filepath.Join(d, "fresh"), fstest.MapFS{})
	must(t, err)
	if s.lost != to || len(s.St.Library()) != 0 {
		t.Fatal(s.lost, s.St.Library())
	}
}

func TestPDF(t *testing.T) {
	c, _ := setup(t, 1, 1)
	c.s.closeBooks() // or it stays open for a while, and Windows cannot delete it
	d := t.TempDir()
	p := filepath.Join(d, "x.pdf")
	data, err := os.ReadFile("../pdf/testdata/novel.pdf")
	must(t, err)
	must(t, os.WriteFile(p, data, 0o600))
	var v struct {
		Book struct{ ID, Title, Folder string }
	}
	must(t, c.call("/api/open", M{"path": p}, &v))
	c.s.copies.Wait()
	dir := c.s.St.BookDir(v.Book.ID)
	for _, n := range []string{"Small Novel.epub", "Small Novel.pdf"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Error(err)
		}
	}
	// The second time it comes from the library, with the same identity.
	if id := c.s.St.FromPDF(p); id != v.Book.ID {
		t.Fatal(id, v.Book.ID)
	}
	c.s.closeBooks()
	b, err := c.s.book(v.Book.ID)
	if err != nil || b.ID != v.Book.ID || b.Original != nil || len(b.Spine) != 3 {
		t.Fatal(err)
	}
}
