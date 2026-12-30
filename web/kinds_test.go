package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func prose(n int) string {
	var b strings.Builder
	for i := range 9 {
		fmt.Fprintf(&b, "<p>Line %d of chapter %d. The road went on past the mill, and nobody on it looked back at the town they had left.</p>", i+1, n)
	}
	return b.String()
}

func links(f string, from, to int, wrap string) string {
	var b strings.Builder
	for i := from; i <= to; i++ {
		fmt.Fprintf(&b, wrap, fmt.Sprintf(f, i), i)
	}
	return b.String()
}

// serve answers with pages by path, and with a chapter for "/ch/N" anywhere.
func serve(t *testing.T, pages map[string]string) (*Client, string) {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.URL.RequestURI()
		if r.Method == "POST" {
			_ = r.ParseForm()
			key = "POST " + r.URL.Path + "?" + r.PostForm.Encode()
		}
		if s, ok := pages[key]; ok {
			if !strings.HasPrefix(s, "{") && !strings.HasPrefix(s, "[") {
				s = "<html><head><title>x</title></head><body>" + s + "</body></html>"
			}
			fmt.Fprint(w, s)
			return
		}
		n := 0
		if i := strings.LastIndex(r.URL.Path, "/ch-"); i >= 0 {
			if k, _ := fmt.Sscanf(r.URL.Path[i:], "/ch-%d", &n); k == 1 && n > 0 && n <= 90 && r.URL.Path[i:] == fmt.Sprintf("/ch-%d", n) {
				fmt.Fprintf(w, "<html><body><h1>Chapter %d: Dust</h1><div>%s</div></body></html>", n, prose(n))
				return
			}
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(h.Close)
	c := New()
	c.Gap, c.Local = time.Millisecond, true
	return c, h.URL
}

func want(t *testing.T, n *Novel, count int, first, last string) {
	t.Helper()
	if n.Walk || len(n.Chapters) != count || !strings.HasSuffix(n.Chapters[0].URL, first) || !strings.HasSuffix(n.Chapters[count-1].URL, last) {
		t.Fatalf("walk %v, %d: %v", n.Walk, len(n.Chapters), n.Chapters)
	}
}

const li = `<li class="wp-manga-chapter"><a href="%s">Chapter %d</a></li>`

func TestLoadedLater(t *testing.T) {
	c, u := serve(t, map[string]string{
		"/novel/a/":                     `<h1>A</h1><div id="manga-chapters-holder" data-id="7"></div>`,
		"POST /novel/a/ajax/chapters/?": `<ul>` + links("/novel/a/ch-%d", 1, 20, li) + `</ul>`,
		"/novel/b/":                     `<h1>B</h1><div id="manga-chapters-holder" data-id="8"></div>`,
		"POST /wp-admin/admin-ajax.php?action=manga_get_chapters&manga=8": `<ul>` + links("/novel/b/ch-%d", 1, 12, li) + `</ul>`,
		"/c.html":                             `<h3>C</h3><div id="rating" data-novel-id="c-1"></div><ul>` + links("/c/ch-%d", 88, 90, li) + `</ul>`,
		"/ajax/chapter-archive?novelId=c-1":   `<ul>` + links("/c/ch-%d", 1, 90, li) + `</ul>`,
		"/d.html":                             `<h3>D</h3><div data-novel-id="d-1"></div>`,
		"/ajax-chapter-option?novelId=d-1":    `<select>` + links("/d/ch-%d", 1, 30, `<option value="%s">Chapter %d</option>`) + `</select>`,
		"/e.html":                             `<h3>E</h3><div data-novel-id="5"></div>`,
		"/ajax-chapter-list?novelId=5&page=1": js(map[string]any{"totalPage": 2, "html": links("/e/ch-%d", 1, 10, li)}),
		"/ajax-chapter-list?novelId=5&page=2": js(map[string]any{"totalPage": 2, "html": links("/e/ch-%d", 11, 15, li)}),
		"/f":                                  `<h1>F</h1><select id="indexselect"><option value="1">C.1 - C.5</option><option value="2">C.6 - C.10</option><option value="3">C.11 - C.12</option></select><ul id="l">` + links("/f/ch-%d", 1, 5, li) + `</ul>`,
		"/f?page=2":                           `<ul id="l">` + links("/f/ch-%d", 6, 10, li) + `</ul>`,
		"/f?page=3":                           `<ul id="l">` + links("/f/ch-%d", 11, 12, li) + `</ul>`,
		"/novel/g":                            `<h1>G</h1><nav><a href="/novel/g/chapters">Chapters 40</a></nav><p>Latest: <a href="/novel/g/ch-40">Chapter 40</a></p>`,
		"/novel/g/chapters":                   `<ul class="chapter-list">` + links("/novel/g/ch-%d", 1, 20, li) + `</ul><ul class="pagination"><li><a href="/x.php?page=0">1</a></li><li><a href="/x.php?page=1">2</a></li></ul>`,
		"/x.php?page=1":                       `<ul class="chapter-list">` + links("/novel/g/ch-%d", 21, 40, li) + `</ul>`,
	})
	for p, x := range map[string][3]any{"/novel/a/": {20, "/ch-1", "/ch-20"}, "/novel/b/": {12, "/ch-1", "/ch-12"}, "/c.html": {90, "/ch-1", "/ch-90"}, "/d.html": {30, "/ch-1", "/ch-30"}, "/e.html": {15, "/ch-1", "/ch-15"}, "/f": {12, "/ch-1", "/ch-12"}, "/novel/g": {40, "/ch-1", "/ch-40"}} {
		t.Run(p, func(t *testing.T) { want(t, look(t, c, u+p), x[0].(int), x[1].(string), x[2].(string)) })
	}
}

func js(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestFeeds(t *testing.T) {
	var posts, more []any
	for i := 1; i <= 103; i++ {
		p := map[string]any{"link": fmt.Sprintf("/ch-%d", i), "title": map[string]any{"rendered": fmt.Sprintf("Dust &#8211; %d", i)}, "content": map[string]any{"protected": i == 103}}
		if i <= 100 {
			posts = append(posts, p)
		} else {
			more = append(more, p)
		}
	}
	var entries []any
	for i := 12; i >= 1; i-- {
		entries = append(entries, map[string]any{"title": map[string]any{"$t": fmt.Sprintf("Chapter %d", i)}, "link": []any{map[string]any{"rel": "replies", "href": "/no"}, map[string]any{"rel": "alternate", "href": fmt.Sprintf("/b/ch-%d", i)}}})
	}
	q := "/wp-json/wp/v2/posts?categories=4&per_page=100&page=%d&orderby=date&order=asc&_fields=link,title,content.protected"
	c, u := serve(t, map[string]string{
		"/wp-json/wp/v2/categories?slug=dust&_fields=id,name,description": js([]any{map[string]any{"id": 4, "name": "Dust &amp; Rain", "description": "<p>A road.</p>"}}),
		fmt.Sprintf(q, 1): js(posts), fmt.Sprintf(q, 2): js(more),
		"/feeds/posts/summary/-/My%20Novel?alt=json&max-results=100&start-index=1":  js(map[string]any{"feed": map[string]any{"entry": entries}}),
		"/feeds/posts/summary/-/My%20Novel?alt=json&max-results=100&start-index=13": js(map[string]any{"feed": map[string]any{}}),
	})
	n := look(t, c, u+"/category/novels/dust/")
	want(t, n, 102, "/ch-1", "/ch-102")
	if n.Title != "Dust & Rain" || n.Chapters[4].Title != "Dust – 5" || n.About != "A road." {
		t.Error(n.Title, n.Chapters[4], n.About)
	}
	n = look(t, c, u+"/search/label/My%20Novel")
	want(t, n, 12, "/ch-1", "/ch-12")
	if n.Title != "My Novel" {
		t.Error(n.Title)
	}
}

func TestLists(t *testing.T) {
	box := func(a, b int) string {
		return `<div class="v` + fmt.Sprint(a) + `x"><div><p>` + links("/p/ch-%d", a, b, `<a href="%s">Part %d</a><br>`) + `</p></div></div>`
	}
	c, u := serve(t, map[string]string{
		// First and newest chapters only, the middle behind a script.
		"/a": `<h1>A</h1><ul><li><a href="/a/ch-1">Chapter 1</a></li><li><a href="/a/ch-2">Chapter 2</a></li><li><a href="/a/ch-60">Chapter 60</a></li></ul>`,
		// Numbers that the site simply does not have.
		"/b": `<h1>B</h1><ul>` + links("/b/no-%d", 85, 99, li) + `</ul>`,
		// A post with a box for each volume.
		"/c": `<h1>C</h1><div class="entry-content">` + box(1, 10) + "<section>" + box(11, 30) + `</section></div>`,
		// Volumes on pages of their own.
		"/d":   `<h1>D</h1><div><a href="/d/1">Volume 1: Mill</a><a href="/d/2">Volume 2: Town</a></div>`,
		"/d/1": `<ul>` + links("/d/ch-%d", 1, 6, li) + `</ul>`, "/d/2": `<ul>` + links("/d/ch-%d", 7, 11, li) + `</ul>`,
		// Chapters on another site.
		"/e": `<h1>E</h1><div class="entry-content">` + links("http://localhost:1/ch-%d", 1, 9, `<p><a href="%s">Chapter %d</a></p>`) + `</div>`,
		// Locked ones are marked.
		"/f": `<h1>F</h1><ul>` + links("/f/ch-%d", 1, 8, li) + links("/f/ch-%d", 9, 12, `<li class="premium-block"><a href="%s">Chapter %d</a></li>`) + `<li><a href="/f/ch-13">Chapter 13 <i class="fa fa-lock"></i></a></li></ul>`,
		// A chapter whose page leads to the novel only by its address.
		"/g/my-novel":    `<h1>My Novel</h1><ul>` + links("/g/my-novel/c%d", 1, 5, li) + `</ul>`,
		"/g/my-novel/c3": `<a href="/g/my-novel">My Novel</a><h1>Chapter 3</h1><div>` + prose(3) + `</div><a href="/g/my-novel/c4">Next</a>`,
		// The page sends the reader on.
		"/h": `<meta http-equiv="refresh" content="0; url=/a">`,
		// One whole story on a page.
		"/i": `<h1>The Mill</h1><div>` + strings.Repeat(prose(1), 3) + `</div>`,
	})
	for p, x := range map[string][3]any{"/a": {60, "/ch-1", "/ch-60"}, "/b": {15, "/no-85", "/no-99"}, "/c": {30, "/ch-1", "/ch-30"}, "/d": {11, "/ch-1", "/ch-11"}, "/e": {9, "/ch-1", "/ch-9"}, "/f": {8, "/ch-1", "/ch-8"}, "/g/my-novel/c3": {5, "/c1", "/c5"}, "/h": {60, "/ch-1", "/ch-60"}} {
		t.Run(p, func(t *testing.T) { want(t, look(t, c, u+p), x[0].(int), x[1].(string), x[2].(string)) })
	}
	if n := look(t, c, u+"/i"); !n.Walk || n.Title != "The Mill" || len(n.Chapters) != 1 {
		t.Error(n)
	}
	x, err := c.Chapter(context.Background(), Link{"Chapter 33", u + "/a/ch-33"}, "")
	if err != nil || x.Title != "Chapter 33: Dust" {
		t.Error(x, err)
	}
}

func TestTextInData(t *testing.T) {
	story := strings.ReplaceAll(prose(4), "</p>", "</p>\n")
	flight := "1:[\"$\",\"div\"]\n2:T" + fmt.Sprintf("%x", len(story)) + "," + story + "3:null\n"
	c, u := serve(t, map[string]string{
		"/next":                    `<h1>Chapter 4</h1><script id="__NEXT_DATA__" type="application/json">` + js(map[string]any{"props": map[string]any{"description": strings.Repeat(story, 2), "chapter": map[string]any{"content": story}}}) + `</script>`,
		"/flight":                  `<h1>Chapter 4</h1><script>self.__next_f.push(` + js([]any{1, flight[:200]}) + `)</script><script>self.__next_f.push(` + js([]any{1, flight[200:]}) + `)</script>`,
		"/locked":                  `<h1>Chapter 4</h1><p>This chapter is locked. Log in to continue.</p><script type="application/json">` + js(map[string]any{"content": story}) + `</script>`,
		"/none":                    `<h1>Chapter 4</h1><p>Hello.</p>`,
		"/hidden":                  `<style>@import "x";.a,.cj9{color:red}.cj9{display:none;speak:never}</style><h1>Chapter 4</h1><div>` + prose(4) + `<p class="cj9">Read this story on its own site.</p></div>`,
		"/threads/x.1/page-2":      `<article data-content="post-8"><div class="bbWrapper">` + strings.ReplaceAll(prose(8), "<p>", "") + `</div></article><article data-content="post-9"><div class="bbWrapper">` + prose(9) + `</div></article><a href="/threads/x.1/page-3">Next</a>`,
		"/threads/x.1/":            `<h1>X</h1><a href="/threads/x.1/threadmarks">Threadmarks</a><article data-content="post-1"><div class="bbWrapper">` + prose(1) + `</div></article>`,
		"/threads/x.1/threadmarks": `<div class="structItemContainer">` + links("/threads/x.1/page-2#post-%d", 8, 11, `<div class="structItem"><a href="%s">Mark %d</a></div>`) + `</div>`,
	})
	get := func(p string) (*Text, error) { return c.Chapter(context.Background(), Link{"Chapter 4", u + p}, "") }
	for _, p := range []string{"/next", "/flight", "/hidden"} {
		if x, err := get(p); err != nil || strings.Count(x.HTML, "<p>") != 9 || strings.Contains(x.HTML, "own site") {
			t.Error(p, x, err)
		}
	}
	if _, err := get("/locked"); !errors.Is(err, ErrLocked) {
		t.Error(err)
	}
	if _, err := get("/none"); !errors.Is(err, ErrNoText) {
		t.Error(err)
	}
	n := look(t, c, u+"/threads/x.1/")
	want(t, n, 4, "#post-8", "#post-11")
	if x, err := c.Chapter(context.Background(), n.Chapters[1], ""); err != nil || strings.Contains(x.HTML, "chapter 8") || strings.Count(x.HTML, "<p>") != 9 || x.Next != "" {
		t.Error(x, err)
	}
}

func TestSameOwner(t *testing.T) {
	b, _ := url.Parse("https://www.novels.co.uk/a")
	for l, ok := range map[string]bool{"https://read.novels.co.uk/1": true, "/x": true, "https://other.co.uk/1": false, "mailto:a@b": false} {
		if (link(b, l) != nil) != ok {
			t.Error(l)
		}
	}
	b, _ = url.Parse("https://one.wordpress.com/")
	if link(b, "https://two.wordpress.com/x") != nil {
		t.Error("another blog")
	}
}
