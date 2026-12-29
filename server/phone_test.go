package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"tezreader/store"
)

func (c tc) backup() []byte {
	w := httptest.NewRecorder()
	c.s.ServeHTTP(w, httptest.NewRequest("GET", "/phone/backup", nil))
	if w.Code != 200 {
		c.t.Fatal(w.Code)
	}
	return w.Body.Bytes()
}

func (c tc) restore(b []byte) (m store.Merged, code int) {
	r := httptest.NewRequest("POST", "/phone/restore", bytes.NewReader(b))
	w := httptest.NewRecorder()
	c.s.ServeHTTP(w, r)
	if w.Code == 200 {
		r := w.Body.Bytes()
		if err := json.Unmarshal(r, &m); err != nil {
			c.t.Fatal(err)
		}
	}
	return m, w.Code
}

func TestBackupAndRestore(t *testing.T) {
	a, id := setup(t, 3, 4)
	a.s.PhoneRoutes()
	a.s.CopyAll()
	a.s.copies.Wait()
	a.s.St.SetProgress(id, store.Progress{Ch: 2, Frac: .7})
	if err := a.s.St.PutMark(id, store.Mark{Ch: 1, Block: 2, Quote: "q", Note: "mine"}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.s.Desk.Create("My tale", "Me"); err != nil {
		t.Fatal(err)
	}
	zipped := a.backup()

	empty, err := New(filepath.Join(t.TempDir(), "data"), filepath.Join(t.TempDir(), "lib"), nil)
	if err != nil {
		t.Fatal(err)
	}
	empty.PhoneRoutes()
	b := tc{t, empty}
	m, code := b.restore(zipped)
	if code != 200 || m.Added != 1 || m.Writing != 1 {
		t.Fatal(code, m)
	}
	l := b.s.St.Library()
	if len(l) != 1 || l[0].ID != id || l[0].Progress.Ch != 2 || b.s.St.Marks(id)[0].Note != "mine" || len(b.s.Desk.List()) != 1 {
		t.Fatalf("%+v", l)
	}
	if err := b.call("/api/open", M{"id": id}, nil); err != nil { // the book file came along
		t.Fatal(err)
	}
	if m, _ := b.restore(zipped); m.Added+m.Updated+m.Writing != 0 || m.Kept != 1 {
		t.Fatal("restored twice", m)
	}
	if e, _ := os.ReadDir(filepath.Dir(b.s.St.Root())); len(e) != 1 {
		t.Fatal("something was left behind", e)
	}
	for _, x := range b.s.open {
		x.Close()
	}
}

func TestRestoreRefuses(t *testing.T) {
	c, _ := setup(t, 2, 2)
	c.s.PhoneRoutes()
	if _, code := c.restore([]byte("not a zip")); code == 200 {
		t.Fatal("took a file that is no ZIP")
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("photo.jpg")
	io.WriteString(w, "x")
	z.Close()
	if _, code := c.restore(b.Bytes()); code == 200 {
		t.Fatal("took a ZIP without a library")
	}
	b.Reset()
	z = zip.NewWriter(&b)
	for _, n := range []string{"L/library.json", "L/../../../evil.txt", "L/ok/../../../evil.txt"} {
		w, _ := z.Create(n)
		io.WriteString(w, "{}")
	}
	z.Close()
	c.restore(b.Bytes())
	root := filepath.Dir(filepath.Dir(c.s.St.Root()))
	for _, d := range []string{root, filepath.Dir(root)} {
		if _, err := os.Stat(filepath.Join(d, "evil.txt")); err == nil {
			t.Fatal("wrote outside its folder")
		}
	}
	if len(c.s.St.Library()) != 1 {
		t.Fatal("the library changed")
	}
}

func TestPeek(t *testing.T) {
	c, id := setup(t, 2, 2)
	c.s.PhoneRoutes()
	d := t.TempDir()
	mine, other, bad, pdf := filepath.Join(d, "copy.epub"), filepath.Join(d, "o.EPUB"), filepath.Join(d, "bad.epub"), filepath.Join(d, "p.pdf")
	novel(t, mine, 2, 2)
	novel(t, other, 3, 2)
	os.WriteFile(bad, []byte("no"), 0o600)
	data, _ := os.ReadFile("../pdf/testdata/novel.pdf")
	os.WriteFile(pdf, data, 0o600)
	var l []found
	ask := func() {
		if err := c.call("/api/peek", M{"paths": []string{mine, other, bad, pdf, filepath.Join(d, "gone.epub")}}, &l); err != nil {
			t.Fatal(err)
		}
	}
	ask()
	if l[0].ID != id || !l[0].Have || l[0].Title != "Novel" || l[1].Have || l[1].ID == "" || l[2].Err == "" || l[3].Have || l[3].Err != "" || l[4].Err == "" {
		t.Fatalf("%+v", l)
	}
	if err := c.call("/api/open", M{"path": pdf}, nil); err != nil {
		t.Fatal(err)
	}
	c.s.copies.Wait()
	if ask(); !l[3].Have {
		t.Fatalf("%+v", l[3])
	}
	if len(c.s.St.Library()) != 2 {
		t.Fatal("looking at files must not add them")
	}
}
