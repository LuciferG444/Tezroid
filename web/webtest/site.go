// Package webtest is a small stand-in for different kinds of novel websites.
package webtest

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strings"
	"sync/atomic"
)

type Site struct {
	N    atomic.Int32 // chapters out so far
	Hits atomic.Int32 // pages asked for, robots.txt aside
	Busy atomic.Int32 // answer this many requests with "too many"
	Open atomic.Bool  // chapters above 40 are open to all
}

func New(n int) *Site { s := &Site{}; s.N.Store(int32(n)); return s }

func Prose(n int) (out []string) {
	for i := range 12 {
		out = append(out, fmt.Sprintf("Line %d of chapter %d. Mira walked along the old harbour wall, counting the lamps, and wondered who had lit them & why.", i+1, n))
	}
	return
}

func pic(w http.ResponseWriter, c color.RGBA) {
	m := image.NewRGBA(image.Rect(0, 0, 60, 90))
	for i := range 60 * 90 {
		m.SetRGBA(i%60, i/60, c)
	}
	var b bytes.Buffer
	_ = png.Encode(&b, m)
	w.Header().Set("Content-Type", "image/png")
	w.Write(b.Bytes())
}

func page(w http.ResponseWriter, title, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!DOCTYPE html><html lang="en-US"><head><title>%s</title><style>.x{color:red}</style></head><body class="has-comments"><header><nav><ul class="menu"><li><a href="/">Home</a></li><li><a href="/genre/action">Action</a></li><li><a href="/genre/drama">Drama</a></li><li><a href="/genre/magic">Magic</a></li><li><a href="/genre/war">War</a></li><li><a href="/login">Log in to continue your list</a></li></ul></nav></header>%s<footer><a href="/terms">Terms</a><p>Copyright of everything belongs to its writers, and this is a long line of small print that is not part of any story at all.</p></footer><script>var a="<p>no</p>"</script></body></html>`, title, body)
}

var words = []string{"The Lamp", "Salt", "A Letter", "Under the Bridge", "Fog"}

func road(i int) string { return fmt.Sprintf("/b/long-road/c/%d-x", i*13+5) }

func (s *Site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if p == "/robots.txt" {
		fmt.Fprint(w, "User-agent: BadBot\nDisallow: /\n\nUser-agent: *\nDisallow: /private/\nAllow: /private/open\n")
		return
	}
	s.Hits.Add(1)
	if s.Busy.Load() > 0 {
		s.Busy.Add(-1)
		w.Header().Set("Retry-After", "1")
		w.WriteHeader(429)
		return
	}
	n := int(s.N.Load())
	var i int
	has := func(f string) bool {
		i = 0
		k, _ := fmt.Sscanf(p, f, &i)
		return k == 1 && fmt.Sprintf(f, i) == p && i >= 1 && i <= n
	}
	para := func(i int) string { return "<p>" + strings.Join(Prose(i), "</p>\n<p>") + "</p>" }
	switch {
	case p == "/cover.png":
		pic(w, color.RGBA{30, 90, 140, 255})
	case p == "/map.png":
		pic(w, color.RGBA{140, 90, 30, 255})

	// A table with the date in a second link, and a list of other novels.
	case p == "/fiction/77/harbour-lights":
		var b strings.Builder
		for i := 1; i <= n; i++ {
			fmt.Fprintf(&b, `<tr class="chapter-row"><td><a href="/fiction/77/harbour-lights/chapter/%d/c">Chapter %d: %s</a></td><td><a href="/fiction/77/harbour-lights/chapter/%d/c"><time>%d days ago</time></a></td></tr>`, 1000+i*7, i, words[i%5], 1000+i*7, n-i+1)
		}
		page(w, "Harbour Lights | Test Royal", `<div class="fic-header"><img class="thumbnail cover" src="/cover.png"><h1>Harbour Lights</h1><h4>by <a href="/profile/5">Ana Reyes</a></h4></div><div class="description"><p>Mira keeps the lamps of a harbour that no ship has used in years. One night a ship comes in.</p><p>It has no crew.</p></div><a class="btn" href="/fiction/77/harbour-lights/chapter/1007/c">Start Reading</a><table id="chapters"><tbody>`+b.String()+`</tbody></table><div class="similar"><a href="/fiction/1/a">Sea Salt</a><a href="/fiction/2/b">Old Iron</a><a href="/fiction/3/c">Two Moons</a><a href="/fiction/4/d">Nine Doors</a><a href="/fiction/5/e">The Last Baker</a></div>`)
	case strings.HasPrefix(p, "/fiction/77/harbour-lights/chapter/"):
		fmt.Sscanf(p, "/fiction/77/harbour-lights/chapter/%d/c", &i)
		i = (i - 1000) / 7
		if i < 1 || i > n {
			http.NotFound(w, r)
			return
		}
		next := ""
		if i < n {
			next = fmt.Sprintf(`<a class="btn" href="/fiction/77/harbour-lights/chapter/%d/c">Next <br>Chapter</a>`, 1000+(i+1)*7)
		}
		extra := ""
		if i == 2 {
			extra = `<p><img src="/map.png" alt="map"></p><table><tr><td>Name: Mira</td><td>Level: <b>3</b></td></tr></table><p>She said <em>nothing</em>,<br>and left.</p><p style="display: none">Hidden line.</p>`
		}
		page(w, "Chapter", fmt.Sprintf(`<h1>Chapter %d: %s</h1><a href="/fiction/77/harbour-lights">Fiction Index</a><div class="chapter-inner chapter-content">%s%s</div>%s<div class="comments"><p>%s</p></div>`, i, words[i%5], para(i), extra, next, strings.Repeat("Great chapter, thank you for writing it! ", 60)))

	// Newest first, 20 to a page, text with line breaks only, a chapter in two parts.
	case p == "/novel/iron-court" || p == "/novel/iron-court/":
		q := 1
		fmt.Sscanf(r.URL.Query().Get("page"), "%d", &q)
		var b strings.Builder
		for i := n - (q-1)*20; i > n-q*20 && i >= 1; i-- {
			fmt.Fprintf(&b, `<li><span class="dot"></span><a href="/novel/iron-court/chapter-%d.html" title="Iron Court Chapter %d">Chapter %d <span class="date">2 hours ago</span></a></li>`, i, i, i)
		}
		pages := ""
		for k := 1; k <= (n+19)/20; k++ {
			pages += fmt.Sprintf(`<li><a href="/novel/iron-court?page=%d">%d</a></li>`, k, k)
		}
		if q*20 < n {
			pages += fmt.Sprintf(`<li class="next"><a href="/novel/iron-court?page=%d">&gt;</a></li><li class="last"><a href="/novel/iron-court?page=%d">&gt;&gt;</a></li>`, q+1, (n+19)/20)
		}
		page(w, "Iron Court - Read Iron Court online free", `<meta property="og:title" content="Iron Court"><div class="book"><img src="/cover.png"></div><h3 class="title">Iron Court</h3><ul class="l-chapters"><li><a href="/novel/iron-court/chapter-`+fmt.Sprint(n)+`.html">Chapter `+fmt.Sprint(n)+`</a></li></ul><ul class="list-chapter">`+b.String()+`</ul><ul class="pagination">`+pages+`</ul>`)
	case p == "/novel/iron-court/chapter-3_2.html":
		page(w, "x", `<div id="chapter-content">The second half begins here, with rather more about the court and its iron doors.<br><br>And it ends here, at last, when the doors close behind all of them.</div><a href="/novel/iron-court/chapter-3.html">Prev</a><a href="/novel/iron-court/chapter-4.html">Next</a>`)
	case has("/novel/iron-court/chapter-%d.html"):
		if i > 40 && !s.Open.Load() {
			page(w, "x", `<h2>Chapter `+fmt.Sprint(i)+`</h2><div id="chapter-content"><p>This chapter is locked. Log in to continue.</p></div>`)
			return
		}
		next := fmt.Sprintf("/novel/iron-court/chapter-%d.html", i+1)
		if i == 3 {
			next = "/novel/iron-court/chapter-3_2.html"
		} else if i == n {
			next = "/novel/iron-court/"
		}
		page(w, "x", fmt.Sprintf(`<h2>Chapter %d</h2><div id="chapter-content">Chapter %d<br><br>%s<div class="ads">Buy a boat</div></div><a href="%s">Next Chapter</a>`, i, i, strings.Join(Prose(i), "<br><br>"), next))

	// A blog: the contents are plain links in a post, and names are not numbered.
	case p == "/toc/":
		var b strings.Builder
		for i := 1; i <= n; i++ {
			t := fmt.Sprintf(`<a href="/2021/%02d/%02d/%s-%d/">%s, part %d</a>`, i%12+1, i%28+1, strings.ReplaceAll(strings.ToLower(words[i%5]), " ", "-"), i, words[i%5], i)
			if i%3 == 0 {
				t = "<strong>" + t + "</strong>"
			}
			b.WriteString("<p>" + t + "</p>")
		}
		page(w, "Table of Contents – Quiet Rooms", `<meta property="og:site_name" content="Quiet Rooms"><article><h1 class="entry-title">Table of Contents</h1><div class="entry-content">`+b.String()+`<div class="sharedaddy"><a href="/toc/?share=x">Share</a></div></div></article><aside><ul><li><a href="/2021/01/">January 2021</a></li><li><a href="/2021/02/">February 2021</a></li></ul></aside>`)
	case strings.HasPrefix(p, "/2021/"):
		k := strings.Split(strings.Trim(p, "/"), "-")
		fmt.Sscanf(k[len(k)-1], "%d", &i)
		page(w, "Post", fmt.Sprintf(`<article><h1 class="entry-title">%s, part %d</h1><div class="entry-content"><p><a href="/a">Last Chapter</a> <a href="/b">Next Chapter</a></p>%s<p><a href="/a">Last Chapter</a> <a href="/b">Next Chapter</a></p></div></article>`, words[i%5], i, para(i)))

	// Only the newest chapters are listed; the rest is reached with Next.
	case p == "/b/long-road":
		var b strings.Builder
		for i := n; i > n-5 && i > 0; i-- {
			fmt.Fprintf(&b, `<li><a href="%s">Chapter %d</a></li>`, road(i), i)
		}
		page(w, "Long Road", `<h1>Long Road</h1><a href="`+road(1)+`">READ NOW</a><ul class="latest">`+b.String()+`</ul>`)
	case strings.HasPrefix(p, "/b/long-road/c/"):
		fmt.Sscanf(p[len("/b/long-road/c/"):], "%d", &i)
		if i = (i - 5) / 13; i < 1 || i > n || road(i) != p {
			http.NotFound(w, r)
			return
		}
		next := `<a class="next" href="/b/long-road">Next</a>`
		if i < n {
			next = fmt.Sprintf(`<a class="next" href="%s">Next</a>`, road(i+1))
		}
		var b strings.Builder
		for _, l := range Prose(i) {
			b.WriteString("<div>" + l + "</div>")
		}
		page(w, "x", fmt.Sprintf(`<h1>Long Road</h1><h2>Chapter %d - %s</h2><div class="txt">%s</div>%s`, i, words[i%5], b.String(), next))

	// No list at all, and addresses that count.
	case has("/n/plain/%d"):
		next := ""
		if i < n {
			next = fmt.Sprintf(`<a href="/n/plain/%d">Next</a>`, i+1)
		}
		page(w, "x", fmt.Sprintf(`<h2>Chapter %d</h2><div>%s</div>%s`, i, para(i), next))

	// Japanese, in pages.
	case p == "/n1234ab/":
		q := 1
		fmt.Sscanf(r.URL.Query().Get("p"), "%d", &q)
		var b strings.Builder
		for i := (q-1)*10 + 1; i <= n && i <= q*10; i++ {
			fmt.Fprintf(&b, `<div class="p-eplist__sublist"><a href="/n1234ab/%d/" class="p-eplist__subtitle">灯りの話</a><div class="p-eplist__update">2024/01/01</div></div>`, i)
		}
		if q*10 < n {
			fmt.Fprintf(&b, `<a href="/n1234ab/?p=%d" class="c-pager__item c-pager__item--next">次へ</a><a href="/n1234ab/?p=%d" class="c-pager__item">最後へ</a>`, q+1, (n+9)/10)
		}
		page(w, "港の灯り", `<h1 class="p-novel__title">港の灯り</h1><div class="p-novel__author">作者：<a href="https://other.example/1">山田</a></div><div class="p-eplist">`+b.String()+`</div>`)
	case has("/n1234ab/%d/"):
		page(w, "x", `<h1 class="p-novel__title p-novel__title--rensai">灯りの話</h1><div class="p-novel__body"><div class="js-novel-text p-novel__text"><p id="L1">`+strings.Repeat("港の灯りが一つずつ消えていく。", 30)+`</p><p id="L2"><br></p><p id="L3">「誰だ？」</p></div></div>`)

	case strings.HasPrefix(p, "/private/"):
		page(w, "x", para(1))
	case p == "/guard":
		w.WriteHeader(403)
		fmt.Fprint(w, "<html><head><title>Just a moment...</title></head></html>")
	case p == "/empty":
		page(w, "Shop", `<p>Nothing to read here.</p>`)
	case p == "/book.epub":
		w.Header().Set("Content-Type", "application/epub+zip")
	default:
		http.NotFound(w, r)
	}
}
