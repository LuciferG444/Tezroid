package web

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"tezreader/web/webtest"
)

func start(t *testing.T, n int) (*webtest.Site, *Client, string) {
	s := webtest.New(n)
	h := httptest.NewServer(s)
	t.Cleanup(h.Close)
	c := New()
	c.Gap, c.Local = time.Millisecond, true
	return s, c, h.URL
}

func look(t *testing.T, c *Client, u string) *Novel {
	t.Helper()
	n, err := c.Look(context.Background(), u, nil)
	if err != nil {
		t.Fatal(u, err)
	}
	return n
}

func TestTable(t *testing.T) {
	_, c, u := start(t, 30)
	for _, p := range []string{"/fiction/77/harbour-lights", "/fiction/77/harbour-lights/chapter/1070/c"} {
		n := look(t, c, u+p)
		if n.Title != "Harbour Lights" || n.Author != "Ana Reyes" || n.Cover != u+"/cover.png" || !strings.HasPrefix(n.About, "Mira keeps") || !strings.HasSuffix(n.About, "\nIt has no crew.") || n.Lang != "en" || n.URL != u+"/fiction/77/harbour-lights" {
			t.Errorf("%s: %+v", p, n)
		}
		if n.Walk || len(n.Chapters) != 30 || n.Chapters[0].Title != "Chapter 1: Salt" || n.Chapters[29].Title != "Chapter 30: The Lamp" {
			t.Fatal(p, n.Walk, len(n.Chapters), n.Chapters)
		}
	}
	x, err := c.Chapter(context.Background(), Link{"Chapter 2: A Letter", u + "/fiction/77/harbour-lights/chapter/1014/c"}, u)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(x.HTML, "<p>") != 12+3 || strings.Contains(x.HTML, "Hidden") || strings.Contains(x.HTML, "Great chapter") || !strings.Contains(x.HTML, "<p>She said <em>nothing</em>,<br/>and left.</p>") || !strings.Contains(x.HTML, "<table><tr><td><p>Name: Mira</p></td><td><p>Level: 3</p></td></tr></table>") || !strings.Contains(x.HTML, "them &amp; why.") {
		t.Error(x.HTML)
	}
	if len(x.Pictures) != 1 || !strings.HasSuffix(x.Next, "/1021/c") {
		t.Error(x.Pictures, x.Next)
	}
}

func TestNewestFirst(t *testing.T) {
	_, c, u := start(t, 50)
	n := look(t, c, u+"/novel/iron-court")
	if n.Title != "Iron Court" || len(n.Chapters) != 50 || n.Chapters[0].Title != "Chapter 1" || n.Chapters[49].Title != "Chapter 50" || n.Walk {
		t.Fatalf("%q %v %d %v", n.Title, n.Walk, len(n.Chapters), n.Chapters)
	}
	x, err := c.Chapter(context.Background(), n.Chapters[2], u)
	if err != nil || strings.Count(x.HTML, "<p>") != 14 || strings.Contains(x.HTML, "boat") || !strings.HasSuffix(x.Next, "chapter-4.html") || !strings.HasPrefix(x.HTML, "<p>Line 1") {
		t.Fatal(err, x)
	}
	if _, err := c.Chapter(context.Background(), n.Chapters[44], u); !errors.Is(err, ErrLocked) {
		t.Fatal(err)
	}
}

func TestBlog(t *testing.T) {
	_, c, u := start(t, 25)
	n := look(t, c, u+"/toc/")
	if len(n.Chapters) != 25 || n.Chapters[2].Title != "Under the Bridge, part 3" || n.Walk {
		t.Fatal(n.Walk, len(n.Chapters), n.Chapters)
	}
	x, err := c.Chapter(context.Background(), n.Chapters[2], u)
	if err != nil || strings.Count(x.HTML, "<p>") != 12 || strings.Contains(x.HTML, "Next") {
		t.Fatal(err, x)
	}
}

func TestWalk(t *testing.T) {
	_, c, u := start(t, 12)
	n := look(t, c, u+"/b/long-road")
	if !n.Walk || len(n.Chapters) != 1 || n.Chapters[0].URL != u+"/b/long-road/c/18-x" || n.Title != "Long Road" {
		t.Fatalf("%+v", n)
	}
	got, l := 0, n.Chapters[0]
	for l.URL != "" && got < 20 {
		x, err := c.Chapter(context.Background(), l, u)
		if err != nil || strings.Count(x.HTML, "<p>") != 12 {
			t.Fatal(err, x)
		}
		if got++; got == 1 && x.Title != "Chapter 1 - Salt" {
			t.Error(x.Title)
		}
		l = Link{"", x.Next}
	}
	if got != 12 {
		t.Fatal(got)
	}
}

func TestJapanese(t *testing.T) {
	_, c, u := start(t, 34)
	n := look(t, c, u+"/n1234ab/")
	if len(n.Chapters) != 34 || n.Chapters[33].URL != u+"/n1234ab/34/" || n.Title != "港の灯り" {
		t.Fatal(n.Title, len(n.Chapters), n.Chapters)
	}
	x, err := c.Chapter(context.Background(), n.Chapters[0], u)
	if err != nil || strings.Count(x.HTML, "<p>") != 2 {
		t.Fatal(err, x)
	}
}

func TestRefusals(t *testing.T) {
	s, c, u := start(t, 5)
	ctx := context.Background()
	var r *Refused
	if _, err := c.Look(ctx, u+"/private/x", nil); !errors.As(err, &r) || s.Hits.Load() != 0 {
		t.Error(err, s.Hits.Load())
	}
	if _, err := c.Look(ctx, u+"/guard", nil); !errors.As(err, &r) || !strings.Contains(err.Error(), "person") {
		t.Error(err)
	}
	for _, p := range []string{"/empty", "/book.epub", "/none"} {
		if _, err := c.Look(ctx, u+p, nil); err == nil {
			t.Error(p)
		} else {
			t.Log(err)
		}
	}
	s.Busy.Store(2)
	if _, err := c.Look(ctx, u+"/toc/", nil); err != nil {
		t.Error("should wait and try again:", err)
	}
	c.Local = false
	for _, l := range []string{"", "hello", "ftp://a.com", "http://localhost/x", "http://192.168.1.1/", "javascript:alert(1)"} {
		if _, err := c.Parse(l); err == nil {
			t.Error(l)
		}
	}
	if x, err := c.Parse(" www.site.com/novel#top "); err != nil || x.String() != "https://www.site.com/novel" {
		t.Error(x, err)
	}
}

func TestRobots(t *testing.T) {
	r, gap := robots([]byte("User-agent: a\nUser-agent: *\nCrawl-delay: 2\nDisallow: /x\nAllow: /x/y$\nDisallow: /*.pdf\n\nUser-agent: b\nDisallow: /\n"))
	for p, want := range map[string]bool{"/": true, "/x/1": false, "/x/y": true, "/x/yz": false, "/a/b.pdf": false, "/b": true} {
		if u, _ := url.Parse("http://h" + p); permitted(r, u) != want {
			t.Error(p)
		}
	}
	if gap != 2*time.Second {
		t.Error(gap)
	}
}

func TestAfter(t *testing.T) {
	l := []Link{{"1", "a"}, {"2", "b"}, {"3", "c"}, {"4", "d"}}
	if x, ok := After(l, l[:2]); !ok || len(x) != 2 {
		t.Error(x, ok)
	}
	if x, ok := After(l, []Link{{"9", "z"}, {"3", "old"}}); !ok || len(x) != 1 {
		t.Error(x, ok)
	}
	if _, ok := After(l, []Link{{"9", "z"}}); ok {
		t.Error("matched nothing")
	}
}
