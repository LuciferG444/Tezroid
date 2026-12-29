package server

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"tezreader/epub"
	"tezreader/web/webtest"
)

type webStatus struct {
	Now  *webNow
	Last webLast
	Rev  int
}

type webOpened struct {
	Book struct {
		Chapters int
		Progress struct{ Frac float64 }
	}
	TOC []epub.TOC
	Web *webView
}

func webServer(t *testing.T, data, lib string) tc {
	t.Helper()
	s, err := New(data, lib, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	s.Web.Gap, s.Web.Local = time.Millisecond, true
	return tc{t, s}
}

func (c tc) idle() (st webStatus) {
	c.t.Helper()
	for range 1000 {
		st = webStatus{}
		if err := c.call("/api/web/status", nil, &st); err != nil {
			c.t.Fatal(err)
		}
		if st.Now == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.t.Fatal("still busy")
	return
}

func (c tc) must(path string, body, out any) {
	c.t.Helper()
	if err := c.call(path, body, out); err != nil {
		c.t.Fatal(path, err)
	}
}

func (c tc) add(link string, from int) (id string) {
	c.t.Helper()
	var n struct {
		URL, Title, Author, Cover string
		Chapters                  []string
	}
	c.must("/api/web/look?url="+url.QueryEscape(link), ok{}, &n)
	var r struct{ ID string }
	c.must("/api/web/get", webGet{n.URL, n.Title, n.Author, from}, &r)
	return r.ID
}

func (c tc) open(id string) (o webOpened) {
	c.t.Helper()
	c.must("/api/open", map[string]string{"id": id}, &o)
	return
}

func TestWebNovel(t *testing.T) {
	site := webtest.New(60)
	h := httptest.NewServer(site)
	defer h.Close()
	data, lib := t.TempDir(), t.TempDir()
	c := webServer(t, data, lib)
	id := c.add(h.URL+"/fiction/77/harbour-lights", 0)
	st := c.idle()
	if st.Last.Err != "" || st.Last.Added != 60 || !st.Last.First || !st.Last.Book {
		t.Fatalf("%+v", st.Last)
	}
	o := c.open(id)
	if o.Book.Chapters != 60 || o.TOC[59].Title != "Chapter 60: The Lamp" || o.Web.Fresh != 0 || o.Web.Host != "127.0.0.1" {
		t.Fatalf("%+v", o)
	}
	b, _ := c.s.book(id)
	if b.Author != "Ana Reyes" || b.Cover == "" || len(b.Pictures()) != 1 {
		t.Error(b.Author, b.Cover, b.Pictures())
	}
	if _, err := os.Stat(filepath.Join(c.s.St.BookDir(id), "cover.jpg")); err != nil {
		t.Error(err)
	}

	// The reader works on the novel, and then new chapters come out.
	c.must("/api/edit", map[string]any{"b": id, "ch": 59, "block": 1, "text": "My own words."}, nil)
	c.must("/api/progress", map[string]any{"b": id, "ch": 59, "block": 3, "frac": 1}, nil)
	toc := append([]epub.TOC{{Title: "Mine", Ch: 0}}, o.TOC[1:]...)
	c.must("/api/refine", map[string]any{"b": id, "toc": toc, "title": "Lights"}, nil)
	_, _ = c.s.cast(id, true)
	site.N.Store(75)
	hits := site.Hits.Load()
	c.must("/api/web/update", map[string]any{"b": id}, nil)
	if st = c.idle(); st.Last.Err != "" || st.Last.Added != 15 {
		t.Fatalf("%+v", st.Last)
	}
	if n := site.Hits.Load() - hits; n != 16 {
		t.Errorf("%d pages for 15 new chapters", n)
	}
	var shelf []struct {
		ID, Title string
		Web       *webView
	}
	c.must("/api/library", nil, &shelf)
	if len(shelf) != 1 || shelf[0].Web.Fresh != 15 || shelf[0].Title != "Lights" {
		t.Fatalf("%+v", shelf)
	}
	o = c.open(id)
	if o.Book.Chapters != 75 || len(o.TOC) != 75 || o.TOC[0].Title != "Mine" || o.TOC[74].Title != "Chapter 75: The Lamp" || o.Book.Progress.Frac != 0.8 {
		t.Fatalf("%d %d %+v %v", o.Book.Chapters, len(o.TOC), o.TOC[74], o.Book.Progress)
	}
	if o = c.open(id); o.Web.Fresh != 0 {
		t.Error("still marked as new")
	}
	b, _ = c.s.book(id)
	if v := c.s.visible(b); v[59][1] != "My own words." || !strings.HasPrefix(v[74][1], "Line 1 of chapter 75") {
		t.Error(v[59][1], v[74][1])
	}
	if x, err := c.s.cast(id, true); err != nil || len(x.text) != 75 {
		t.Error("the narrator does not know the new chapters", err)
	}
	c.must("/api/web/update", map[string]any{}, nil)
	if st = c.idle(); st.Last.Added != 0 || st.Last.Err != "" {
		t.Errorf("%+v", st.Last)
	}

	// Taken out of the library, then added by the same link.
	c.must("/api/remove", map[string]any{"b": id}, nil)
	site.N.Store(76)
	if c.add(h.URL+"/fiction/77/harbour-lights", 0) != id {
		t.Error("another id")
	}
	c.idle()
	if o = c.open(id); o.Book.Chapters != 76 || o.TOC[0].Title != "Mine" {
		t.Error(o.Book)
	}
	c.s.Stop()
}

func TestWebLockedAndWalk(t *testing.T) {
	site := webtest.New(45)
	h := httptest.NewServer(site)
	defer h.Close()
	c := webServer(t, t.TempDir(), t.TempDir())
	id := c.add(h.URL+"/novel/iron-court", 10)
	st := c.idle()
	o := c.open(id)
	if o.Book.Chapters != 30 || o.TOC[0].Title != "Chapter 11" || !strings.Contains(o.Web.Err, "members") || o.Web.Wait != 5 {
		t.Fatalf("%+v %+v %+v", o.Book, o.Web, st.Last)
	}
	site.Open.Store(true)
	c.must("/api/web/update", map[string]any{"b": id}, nil)
	c.idle()
	if o = c.open(id); o.Book.Chapters != 35 || o.Web.Err != "" || o.Web.Wait != 0 {
		t.Fatalf("%+v %+v", o.Book, o.Web)
	}

	site.N.Store(12)
	id = c.add(h.URL+"/b/long-road", 0)
	if st = c.idle(); st.Last.Added != 12 {
		t.Fatalf("%+v", st.Last)
	}
	site.N.Store(14)
	c.must("/api/web/update", map[string]any{"b": id}, nil)
	c.idle()
	if o = c.open(id); o.Book.Chapters != 14 || o.TOC[13].Title != "Chapter 14 - Fog" {
		t.Fatalf("%+v %+v", o, o.Web)
	}
	c.s.Stop()
}

// Closing the app in the middle keeps what has arrived and goes on later.
func TestWebResume(t *testing.T) {
	site := webtest.New(80)
	h := httptest.NewServer(site)
	defer h.Close()
	data, lib := t.TempDir(), t.TempDir()
	c := webServer(t, data, lib)
	c.s.Web.Gap = 8 * time.Millisecond
	id := c.add(h.URL+"/toc/", 0)
	for site.Hits.Load() < 20 {
		time.Sleep(2 * time.Millisecond)
	}
	if o := c.open(id); o.Book.Chapters < 3 {
		t.Error("cannot be read while it comes in")
	}
	c.s.Stop()
	c = webServer(t, data, lib)
	o := c.open(id)
	if o.Book.Chapters < 10 || o.Book.Chapters >= 80 {
		t.Fatal(o.Book.Chapters)
	}
	c.s.webAuto()
	c.idle()
	if o = c.open(id); o.Book.Chapters != 80 || o.TOC[79].Title != "Salt, part 76" && o.TOC[79].Title != "The Lamp, part 80" || o.Web.Fresh != 0 {
		t.Fatalf("%+v %+v", o.Book, o.Web)
	}

	// Stop means stop: it does not go on by itself.
	c.s.Web.Gap = 8 * time.Millisecond
	site.N.Store(120)
	c.must("/api/web/update", map[string]any{"b": id}, nil)
	n := site.Hits.Load()
	for site.Hits.Load() < n+6 {
		time.Sleep(2 * time.Millisecond)
	}
	c.must("/api/web/stop", map[string]any{"b": id}, nil)
	c.idle()
	c.s.webAuto()
	c.idle()
	if o = c.open(id); !o.Web.Paused || o.Web.Wait == 0 || o.Book.Chapters+o.Web.Wait != 120 {
		t.Fatalf("%+v %+v", o.Book, o.Web)
	}
	c.s.Stop()
}
