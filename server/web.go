package server

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"tezreader/epub"
	"tezreader/store"
	"tezreader/web"
)

/* Novels from websites. One novel is fetched at a time, and what has arrived is
   saved every few chapters, so it can be read while the rest comes in. */

const (
	webCheck = 12 * time.Hour // between looks for new chapters
	webSave  = 25             // chapters
)

type webTask struct {
	id, title string
	info      *web.Info
	book      *web.Book // set until the novel is in the library
	look      bool      // look at the site's list first
	fetch     bool
	units     []epub.Unit // of the book, while chapters are followed one by one
	auto      bool        // nobody asked, so problems are only noted on the novel's page
}

type webNow struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	State string `json:"state"` // look or get
	Done  int    `json:"done"`
	Total int    `json:"total"` // 0 when the site does not say
	Book  bool   `json:"book"`  // it can be opened already
	seen  bool   // opened since the last chapters came in
}

type webLast struct {
	N     int    `json:"n"`
	ID    string `json:"id"`
	Title string `json:"title"`
	Added int    `json:"added"`
	Err   string `json:"err"`
	Auto  bool   `json:"auto"`
	First bool   `json:"first"`
	Book  bool   `json:"book"`
}

type webFound struct {
	novel *web.Novel
	cover []byte
}

type webState struct {
	now    *webNow
	cancel context.CancelFunc
	queue  []*webTask
	last   webLast
	rev    int // counts changes in the library
	found  int // chapters seen while a link is looked at
	seen   map[string]webFound
	infos  map[string]*web.Info // by folder; nil means "not from a website"
	closed bool
	gone   bool // the person pressed Stop
}

// webInfo returns a copy of what is known about a novel's site, or nil.
func (s *Server) webInfo(id string) *web.Info {
	dir := s.St.BookDir(id)
	s.webMu.Lock()
	defer s.webMu.Unlock()
	i, ok := s.web.infos[dir]
	if !ok {
		i, _ = web.Load(dir)
		if i != nil && i.URL == "" {
			i = nil
		}
		if s.web.infos == nil {
			s.web.infos = map[string]*web.Info{}
		}
		s.web.infos[dir] = i
	}
	if i == nil {
		return nil
	}
	c := *i
	c.Chapters, c.Wait = slices.Clip(i.Chapters), slices.Clip(i.Wait)
	return &c
}

func (s *Server) setWeb(id string, i *web.Info) error {
	s.webSet(func(n *webNow) {
		if n.ID == id && n.seen {
			i.Fresh, n.seen = 0, false
		}
	})
	dir := s.St.BookDir(id)
	if err := i.Save(dir); err != nil {
		return err
	}
	c := *i
	s.webMu.Lock()
	defer s.webMu.Unlock()
	if s.web.infos == nil {
		s.web.infos = map[string]*web.Info{}
	}
	s.web.infos[dir] = &c
	s.web.rev++
	return nil
}

// webSeen clears the sign for new chapters once the novel was opened.
func (s *Server) webSeen(id string) {
	busy := false
	s.webSet(func(n *webNow) {
		if n.ID == id {
			n.seen, busy = true, true
		}
	})
	if i := s.webInfo(id); i != nil && !busy {
		i.Fresh = 0
		_ = s.setWeb(id, i)
	}
}

type webView struct {
	URL     string `json:"url"`
	Host    string `json:"host"`
	Wait    int    `json:"wait"`
	Walk    bool   `json:"walk"` // how many wait is not known
	Fresh   int    `json:"fresh"`
	Checked int64  `json:"checked"`
	Err     string `json:"err"`
	Paused  bool   `json:"paused"`
	Going   bool   `json:"going"`
}

func (s *Server) webView(id string) *webView {
	i := s.webInfo(id)
	if i == nil {
		return nil
	}
	v := &webView{URL: i.URL, Wait: len(i.Wait), Walk: i.Walk, Fresh: i.Fresh, Checked: i.Checked, Err: i.Err, Paused: i.Paused, Going: i.Going}
	if u, err := url.Parse(i.URL); err == nil {
		v.Host = strings.TrimPrefix(u.Hostname(), "www.")
	}
	return v
}

// webAdd puts work in line and starts it if nothing is running.
func (s *Server) webAdd(t *webTask) {
	s.webMu.Lock()
	defer s.webMu.Unlock()
	if s.web.closed || s.web.now != nil && s.web.now.ID == t.id || slices.ContainsFunc(s.web.queue, func(o *webTask) bool { return o.id == t.id }) {
		return
	}
	s.web.queue = append(s.web.queue, t)
	if s.web.now == nil {
		s.webNext()
	}
}

// webNext starts the first task in line. The caller holds webMu.
func (s *Server) webNext() {
	s.web.now, s.web.cancel = nil, nil
	if s.web.closed || len(s.web.queue) == 0 {
		return
	}
	t := s.web.queue[0]
	s.web.queue = s.web.queue[1:]
	ctx, cancel := context.WithCancel(context.Background())
	s.web.now, s.web.cancel, s.web.gone = &webNow{ID: t.id, Title: t.title, State: "look", Book: t.book == nil}, cancel, false
	s.webWG.Go(func() {
		defer cancel()
		first := t.info.New
		added, err := s.webRun(ctx, t)
		s.webMu.Lock()
		defer s.webMu.Unlock()
		l := webLast{N: s.web.last.N + 1, ID: t.id, Title: t.title, Added: added, Auto: t.auto, First: first, Book: t.book == nil}
		if err != nil && ctx.Err() == nil {
			l.Err = err.Error()
		}
		if !s.web.gone { // the person knows that they stopped it
			s.web.last = l
		}
		s.webNext()
	})
}

func (s *Server) webSet(f func(*webNow)) {
	s.webMu.Lock()
	defer s.webMu.Unlock()
	if s.web.now != nil {
		f(s.web.now)
	}
}

func (s *Server) stopped() bool {
	s.webMu.Lock()
	defer s.webMu.Unlock()
	return s.web.gone
}

func (s *Server) webRun(ctx context.Context, t *webTask) (added int, err error) {
	i := t.info
	if t.look {
		err = s.webLook(ctx, t.id, i)
		if ctx.Err() != nil {
			return 0, nil
		}
		i.Err, i.Checked = "", time.Now().UnixMilli()
		if err != nil {
			i.Err = err.Error()
		}
		if e := s.setWeb(t.id, i); err == nil {
			err = e
		}
		if err != nil || !t.fetch {
			return 0, err
		}
	}
	return s.webFetch(ctx, t)
}

// webLook finds the chapters that came out since the last time.
func (s *Server) webLook(ctx context.Context, id string, i *web.Info) error {
	if i.Walk {
		if len(i.Wait) > 0 || len(i.Chapters) == 0 {
			return nil
		}
		last := i.Chapters[len(i.Chapters)-1]
		x, err := s.Web.Chapter(ctx, last.Link, i.URL)
		if err == nil && x.Next != "" && !known(i, x.Next) {
			i.Wait = []web.Link{{URL: x.Next}}
		}
		return err
	}
	n, err := s.Web.Look(ctx, i.URL, nil)
	if err != nil {
		return err
	}
	if n.Walk {
		return errors.New("the site no longer shows its full list of chapters on this page")
	}
	if i.Grown {
		return s.linkWait(id, i, n)
	}
	wait, ok := web.After(n.Chapters, i.Links())
	if !ok {
		return errors.New("the site's list no longer holds the chapters you have. If the novel moved, change its link")
	}
	i.Wait = wait
	return nil
}

func known(i *web.Info, link string) bool {
	return slices.ContainsFunc(i.Chapters, func(c web.Chapter) bool { return c.URL == link })
}

const missing = `<p>This chapter could not be fetched from the site yet. It is tried again when you check for new chapters.</p>`

func (s *Server) webFetch(ctx context.Context, t *webTask) (added int, err error) {
	i := t.info
	i.Going, i.Paused, i.Err = true, false, ""
	parts, since, bad := map[int]web.Part{}, time.Now(), 0
	over := "" // where the chapters after a jump should start
	lang := ""
	status := func() {
		total := len(i.Chapters) + len(i.Wait)
		if i.Walk {
			total = 0
		}
		s.webSet(func(n *webNow) { n.State, n.Done, n.Total, n.Book = "get", len(i.Chapters), total, t.book == nil })
	}
	save := func() error {
		if len(parts) == 0 && t.book != nil {
			return nil
		}
		if err := s.webKeep(t, parts, lang); err != nil {
			return err
		}
		parts, since = map[int]web.Part{}, time.Now()
		status()
		return nil
	}
	one := func(l web.Link) (*web.Text, web.Part, error) {
		x, err := s.Web.Chapter(ctx, l, i.URL)
		if err != nil {
			return nil, web.Part{}, err
		}
		p := web.Part{HTML: x.HTML, Pictures: map[string][]byte{}}
		for name, link := range x.Pictures {
			data, _, err := s.Web.Image(ctx, link, l.URL)
			if ctx.Err() != nil {
				return nil, p, ctx.Err()
			}
			if err == nil { // a chapter is still good without one of its pictures
				p.Pictures[name] = data
			}
		}
		if lang == "" {
			lang = x.Lang
		}
		return x, p, nil
	}
	status()
	// Chapters that did not work before.
	for k := range i.Chapters {
		if i.Chapters[k].Bad && ctx.Err() == nil && t.look {
			if _, p, e := one(i.Chapters[k].Link); e == nil {
				i.Chapters = slices.Clone(i.Chapters)
				i.Chapters[k].Bad = false
				parts[k] = p
			}
		}
	}
	for len(i.Wait) > 0 {
		l := i.Wait[0]
		x, p, e := one(l)
		if ctx.Err() != nil {
			break
		}
		if l.URL == over && errors.Is(e, web.ErrGone) { // the site has no more than the book
			i.Wait = nil
			break
		}
		switch {
		case e == nil:
			bad = 0
			if l.Title = x.Title; l.Title == "" {
				l.Title = fmt.Sprintf("Chapter %d", len(i.Chapters)+1)
			}
		case !i.Walk && (errors.Is(e, web.ErrGone) || errors.Is(e, web.ErrNoText)):
			if bad++; bad < 3 && (len(i.Chapters) >= bad || len(i.Wait) > 1) {
				p = web.Part{HTML: missing}
				break
			}
			// Three in a row: the site has changed, so the notes go out again.
			for range bad - 1 {
				k := len(i.Chapters) - 1
				if _, here := parts[k]; !here {
					break
				}
				i.Wait = append([]web.Link{i.Chapters[k].Link}, i.Wait...)
				i.Chapters = i.Chapters[:k]
				delete(parts, k)
				added--
			}
			err = e
		default:
			err = e
		}
		if err != nil {
			break
		}
		at, skip := 0, ""
		var jump *web.Chapter
		if i.Walk && i.Grown { // the book may have it from a file
			at, jump, skip = s.linkHas(t, l, x)
		}
		if at == 0 {
			parts[len(i.Chapters)] = p
			added++
		}
		i.Chapters = append(i.Chapters, web.Chapter{Link: l, Bad: e != nil, At: at})
		i.Wait = i.Wait[1:]
		if i.Walk && x.Next != "" && !known(i, x.Next) {
			i.Wait = []web.Link{{URL: x.Next}}
			if jump != nil && !known(i, jump.URL) { // straight to the end of those it has
				i.Chapters = append(i.Chapters, *jump)
				i.Wait, over = []web.Link{{URL: skip}}, skip
			}
		}
		if !i.New && at == 0 {
			i.Fresh++
		}
		status()
		first := t.book != nil && len(i.Chapters) == 3
		if bad == 0 && (first || len(parts) >= webSave || t.book == nil && time.Since(since) > time.Minute) {
			if err = save(); err != nil {
				return added, err
			}
		}
	}
	if s.stopped() {
		i.Paused = true
	}
	if len(i.Chapters) == 0 {
		return 0, err
	}
	var no *web.Refused
	final := err != nil && (errors.Is(err, web.ErrLocked) || errors.Is(err, web.ErrGone) || errors.Is(err, web.ErrNoText) || errors.As(err, &no))
	if len(i.Wait) == 0 || final {
		i.Going, i.New = false, false
		i.Checked = time.Now().UnixMilli()
	}
	if err != nil {
		i.Err = err.Error()
	}
	if len(parts) > 0 || t.book != nil {
		if e := save(); e != nil {
			return added, e
		}
	}
	return added, errors.Join(err, s.setWeb(t.id, i))
}

// webKeep writes the chapters that have arrived into the library.
func (s *Server) webKeep(t *webTask, parts map[int]web.Part, lang string) error {
	i := t.info
	titles := make([]string, len(i.Chapters))
	for k, c := range i.Chapters {
		titles[k] = c.Title
	}
	if t.book != nil {
		b := *t.book
		b.ID, b.Chapters, b.Lang = t.id, i.Chapters, lang
		data, err := web.Build(nil, b, parts)
		if err != nil {
			return err
		}
		bk, err := epub.Load(data, i.URL)
		if err != nil {
			return err
		}
		if _, err := s.St.Touch(bk, bk.Cover != ""); err != nil {
			return err
		}
		if err := s.St.Keep(bk); err != nil {
			return err
		}
		if bk.Cover != "" {
			makeCover(bk, filepath.Join(s.St.BookDir(t.id), "cover.jpg"))
		}
		t.book = nil
		return s.setWeb(t.id, i)
	}
	if i.Grown {
		if len(parts) == 0 {
			return s.setWeb(t.id, i)
		}
		t.units = nil
		return s.linkKeep(t, parts)
	}
	old, err := os.ReadFile(s.St.BookPath(t.id))
	if err != nil {
		return errors.New("the novel's file is no longer in the library folder")
	}
	was, err := epub.Load(old, "")
	if err != nil {
		return err
	}
	data, err := web.Build(old, web.Book{ID: t.id, URL: i.URL, Title: was.Title, Author: was.Author, About: was.About, Lang: was.Lang, Chapters: i.Chapters}, parts)
	if err != nil {
		return err
	}
	if err := s.St.Replace(t.id, data, titles); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.open, t.id) // the next request opens the longer book
	delete(s.text, t.id)
	s.mu.Unlock()
	s.castMu.Lock()
	clear(s.casts)
	s.castMu.Unlock()
	return s.setWeb(t.id, i)
}

/* ---------- checking by itself ---------- */

// StartWeb goes on with unfinished downloads and looks for new chapters now
// and then, for as long as the app is open.
func (s *Server) StartWeb(first time.Duration) {
	go func() {
		for d := first; ; d = time.Hour {
			time.Sleep(d)
			s.webMu.Lock()
			end := s.web.closed
			s.webMu.Unlock()
			if end {
				return
			}
			s.webAuto()
		}
	}()
}

func (s *Server) webClosed() bool {
	s.webMu.Lock()
	defer s.webMu.Unlock()
	return s.web.closed
}

func (s *Server) webMode() string {
	s.setMu.Lock()
	defer s.setMu.Unlock()
	if s.set.NewChapters == "" {
		return "add"
	}
	return s.set.NewChapters
}

func (s *Server) webAuto() {
	mode := s.webMode()
	for _, e := range s.St.Library() {
		i := s.webInfo(e.ID)
		if e.Hidden || i == nil || i.Paused {
			continue
		}
		if i.Going {
			s.webAdd(&webTask{id: e.ID, title: e.Title, info: i, fetch: true, auto: true})
		} else if mode != "off" && e.Status != "dropped" && time.Since(time.UnixMilli(i.Checked)) > webCheck {
			s.webAdd(&webTask{id: e.ID, title: e.Title, info: i, look: true, fetch: mode == "add", auto: true})
		}
	}
}

func (s *Server) stopWeb() {
	s.webMu.Lock()
	s.web.closed, s.web.queue = true, nil
	if s.web.cancel != nil {
		s.web.cancel()
	}
	s.webMu.Unlock()
	done := make(chan struct{})
	go func() { s.webWG.Wait(); close(done) }()
	select { // what has arrived is saved first
	case <-done:
	case <-time.After(5 * time.Second):
	}
}

func (s *Server) webBusy() bool {
	s.webMu.Lock()
	defer s.webMu.Unlock()
	return s.web.now != nil
}

/* ---------- requests ---------- */

func (s *Server) webHave(link string) string {
	id := web.ID(link)
	for _, e := range s.St.Library() {
		if i := s.webInfo(e.ID); i != nil && !e.Hidden && (e.ID == id || strings.TrimSuffix(i.URL, "/") == strings.TrimSuffix(link, "/")) {
			return e.ID
		}
	}
	return ""
}

func (s *Server) webFind(ctx context.Context, link string) (any, error) {
	count := func(n int) { s.webMu.Lock(); s.web.found = n; s.webMu.Unlock() }
	count(0)
	n, err := s.Web.Look(ctx, link, count)
	if err != nil {
		return nil, err
	}
	f := webFound{novel: n}
	pic := ""
	if n.Cover != "" {
		if data, t, err := s.Web.Image(ctx, n.Cover, n.URL); err == nil {
			f.cover = data
			pic = "data:" + t + ";base64," + base64.StdEncoding.EncodeToString(data)
		}
	}
	n.About = epub.PlainText(n.About)
	s.webMu.Lock()
	s.web.seen = map[string]webFound{n.URL: f} // only the last one is needed
	s.webMu.Unlock()
	names := make([]string, len(n.Chapters))
	for i, c := range n.Chapters {
		names[i] = c.Title
	}
	u, _ := url.Parse(n.URL)
	return map[string]any{"url": n.URL, "host": strings.TrimPrefix(u.Hostname(), "www."), "title": n.Title, "author": n.Author, "about": n.About, "cover": pic, "walk": n.Walk, "chapters": names, "have": s.webHave(n.URL)}, nil
}

type webGet struct {
	URL    string `json:"url"`
	Title  string `json:"title"`
	Author string `json:"author"`
	From   int    `json:"from"` // the first chapter wanted, from 0
}

func (s *Server) webStart(v webGet) (any, error) {
	s.webMu.Lock()
	f, found := s.web.seen[v.URL]
	s.webMu.Unlock()
	if !found {
		return nil, errors.New("look at the link again first")
	}
	n := f.novel
	id := web.ID(n.URL)
	if e, have := s.St.Get(id); have {
		if i := s.webInfo(id); i != nil && len(i.Chapters) > 0 { // it was here before
			if err := s.St.Unhide(id); err != nil {
				return nil, err
			}
			s.webAdd(&webTask{id: id, title: e.Title, info: i, look: true, fetch: true})
			return map[string]string{"id": id}, nil
		}
	}
	title := epub.Squash(v.Title)
	if title == "" {
		title = n.Title
	}
	i := &web.Info{URL: n.URL, Walk: n.Walk, New: true, Wait: n.Chapters[min(max(v.From, 0), len(n.Chapters)-1):]}
	s.webAdd(&webTask{id: id, title: title, info: i, fetch: true, book: &web.Book{URL: n.URL, Title: title, Author: epub.Squash(v.Author), About: n.About, Cover: f.cover}})
	return map[string]string{"id": id}, nil
}

func (s *Server) webUpdate(v struct {
	Book string `json:"b"` // empty for all
	URL  string `json:"url"`
}) (any, error) {
	n := 0
	for _, e := range s.St.Library() {
		if v.Book != "" && e.ID != v.Book || e.Hidden {
			continue
		}
		i := s.webInfo(e.ID)
		if i == nil || v.Book == "" && e.Status == "dropped" {
			continue
		}
		if v.URL != "" && v.Book != "" {
			if s.webBusy() {
				return nil, errors.New("chapters are being fetched right now. Try again when that is done")
			}
			u, err := s.Web.Parse(v.URL)
			if err != nil {
				return nil, err
			}
			i.URL = u.String()
			if err := s.setWeb(e.ID, i); err != nil {
				return nil, err
			}
		}
		n++
		s.webAdd(&webTask{id: e.ID, title: e.Title, info: i, look: true, fetch: true})
	}
	if n == 0 {
		return nil, errors.New("no novel in your library came from a link")
	}
	return map[string]int{"novels": n}, nil
}

func (s *Server) webRoutes() {
	s.handle("POST /api/web/look", func(r *http.Request) (any, error) { return s.webFind(r.Context(), r.URL.Query().Get("url")) })
	post(s, "/api/web/get", s.webStart)
	post(s, "/api/web/update", s.webUpdate)
	post(s, "/api/web/stop", func(v ref) (any, error) {
		s.webMu.Lock()
		s.web.queue = slices.DeleteFunc(s.web.queue, func(t *webTask) bool { return t.id == v.Book || v.Book == "" })
		if s.web.now != nil && (v.Book == "" || s.web.now.ID == v.Book) {
			s.web.gone = true
			s.web.cancel()
		}
		s.webMu.Unlock()
		return ok{}, nil
	})
	post(s, "/api/web/mode", func(v struct{ Mode string }) (any, error) {
		if v.Mode != "add" && v.Mode != "tell" && v.Mode != "off" {
			return nil, errors.New("that choice does not exist")
		}
		s.setMu.Lock()
		defer s.setMu.Unlock()
		s.set.NewChapters = v.Mode
		return ok{}, store.Save(s.setPath(), s.set)
	})
	s.get("/api/web/status", func(*http.Request) (any, error) {
		mode := s.webMode()
		s.webMu.Lock()
		defer s.webMu.Unlock()
		var now *webNow
		if s.web.now != nil {
			c := *s.web.now
			now = &c
		}
		q := []string{}
		for _, t := range s.web.queue {
			q = append(q, t.id)
		}
		return map[string]any{"now": now, "queue": q, "last": s.web.last, "rev": s.web.rev, "found": s.web.found, "mode": mode}, nil
	})
}
