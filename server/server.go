// Package server is the app's backend. It is an http.Handler called directly by
// the window, so no network port is opened.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"tezreader/ai"
	"tezreader/art"
	"tezreader/epub"
	"tezreader/pdf"
	"tezreader/rules"
	"tezreader/store"
	"tezreader/voice"
	"tezreader/web"
	"tezreader/write"
)

type Settings struct {
	UI       json.RawMessage   `json:"ui"`
	Library  string            `json:"library,omitempty"`
	Provider string            `json:"provider"`
	Models   map[string]string `json:"models"`
	URLs     map[string]string `json:"urls"`
	Keys     map[string]string `json:"keys,omitempty"` // encrypted
	Parallel int               `json:"parallel"`

	NewChapters string `json:"newChapters,omitempty"` // add, tell or off
}

type Server struct {
	St *store.Store
	// Hooks supplied by the window.
	PickOpen func() (string, error)
	PickSave func(name, dir string) (string, error)
	PickDir  func() (string, error)
	Show     func(dir string) // opens a folder in Explorer
	Browse   func(url string)
	Startup  func() string // file the app was started with, once
	Complete func(ctx context.Context, c ai.Config, system, user string) (string, error)

	Voice *voice.Host

	dir    string // settings and voices
	lost   string // a library folder that was not found at the start
	copies sync.WaitGroup
	covers sync.Map // book IDs whose cover is being made, with a channel that closes

	ui   fs.FS
	mux  *http.ServeMux
	mu   sync.Mutex
	open map[string]*epub.Book
	text map[string][][]string // original paragraphs per open book

	setMu sync.Mutex
	set   Settings

	castMu sync.Mutex
	casts  map[castKey]*bookCast

	Desk     *write.Desk
	editMu   sync.Mutex
	edit     *editJob
	reviewMu sync.Mutex

	artMu sync.Mutex
	art   *artJob
	Draw  func(context.Context, ai.Config, ai.Drawing) ([]byte, error)

	Web   *web.Client
	webMu sync.Mutex
	web   webState
	webWG sync.WaitGroup

	shiftMu sync.Mutex
	shifts  map[string]int
	updMu   sync.Mutex
	upd     *updSeen
	closing []*epub.Book // guarded by mu; closed soon

	jobMu sync.Mutex
	job   *job
}

// New starts the backend. Settings live in dir. The library is the folder the
// person chose, or lib.
func New(dir, lib string, ui fs.FS) (*Server, error) {
	pdf.CacheDir = filepath.Join(dir, "cache")
	s := &Server{dir: dir, ui: ui, mux: http.NewServeMux(), open: map[string]*epub.Book{}, text: map[string][][]string{}, Web: web.New(), Complete: ai.Complete, Draw: ai.Draw, Voice: voice.NewHost(filepath.Join(dir, "voice"))}
	if err := store.Load(s.setPath(), &s.set); err != nil {
		return nil, err
	}
	for _, m := range []*map[string]string{&s.set.Models, &s.set.URLs, &s.set.Keys} {
		if *m == nil {
			*m = map[string]string{}
		}
	}
	if err := s.openLibrary(lib); err != nil {
		return nil, err
	}
	s.Desk = write.New(func() string { return s.St.Root() })
	s.routes()
	return s, nil
}

func (s *Server) setPath() string { return filepath.Join(s.dir, "settings.json") }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		// One bad chapter must not take the whole app down.
		if e := recover(); e == http.ErrAbortHandler {
			panic(e)
		} else if e != nil {
			fail(w, fmt.Errorf("something went wrong inside the app: %v", e))
		}
	}()
	s.mux.ServeHTTP(w, r)
}

func (s *Server) aiConfig(provider string) (ai.Config, int) {
	s.setMu.Lock()
	defer s.setMu.Unlock()
	p := provider
	if p == "" {
		p = s.set.Provider
	}
	key, _ := unseal(s.set.Keys[p])
	return ai.Config{Provider: p, Model: s.set.Models[p], URL: s.set.URLs[p], Key: key}, min(max(s.set.Parallel, 1), 6)
}

// book returns an open book, opening it from its last known place if needed.
func (s *Server) book(id string) (*epub.Book, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b := s.open[id]; b != nil {
		return b, nil
	}
	e, ok := s.St.Get(id)
	if !ok {
		return nil, errors.New("this book is not in your library")
	}
	var b *epub.Book
	var err error
	if p := s.St.BookPath(id); s.webInfo(id) == nil {
		b, err = epub.Open(p)
	} else { // it grows, so its file must stay free
		var data []byte
		if data, err = os.ReadFile(p); err == nil {
			b, err = epub.Load(data, p)
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("the file has moved or was deleted: %s. Open it again from its new place; your progress and edits are kept", e.Path)
	}
	if err != nil {
		return nil, err
	}
	if b.ID != id {
		b.Close()
		return nil, fmt.Errorf("the file at %s has changed since you last opened it. Use Open file to add the new version", e.Path)
	}
	s.keep(b)
	return b, nil
}

// retire closes a book a little later, because requests in flight may still be
// reading it. swapBook closes it at once. The caller holds s.mu.
func (s *Server) retire(o *epub.Book) {
	s.closing = append(s.closing, o)
	time.AfterFunc(30*time.Second, func() {
		o.Close()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.closing = slices.DeleteFunc(s.closing, func(b *epub.Book) bool { return b == o })
	})
}

// keep registers an open book. The caller holds s.mu.
func (s *Server) keep(b *epub.Book) {
	busy := ""
	if st := s.jobStatus(); st != nil && (st.Status == "running" || st.Status == "paused") {
		busy = st.Book
	}
	for id, o := range s.open {
		if id != busy {
			s.retire(o)
			delete(s.open, id)
			delete(s.text, id)
		}
	}
	b.Refine(s.St.Refined(b.ID))
	s.open[b.ID] = b
}

func (s *Server) openPath(p string) (any, error) {
	if strings.EqualFold(filepath.Ext(p), ".pdf") {
		if id := s.St.FromPDF(p); id != "" {
			b, err := s.book(id)
			if err != nil {
				return nil, err
			}
			return s.opened(b)
		}
	}
	b, err := epub.Open(p)
	if err != nil {
		var many *epub.Many
		if errors.As(err, &many) {
			return map[string]any{"choose": many.Names, "path": many.Path}, nil
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("that file could not be found")
		}
		return nil, err
	}
	// The library's copy may hold more chapters by now than the file it was made from.
	if at := s.St.BookPath(b.ID); at != "" && at != p {
		if mine, err := s.book(b.ID); err == nil {
			b.Close()
			return s.opened(mine)
		}
	}
	s.mu.Lock()
	if old := s.open[b.ID]; old != nil {
		b.Close()
		b = old
	} else {
		s.keep(b)
	}
	s.mu.Unlock()
	return s.opened(b)
}

func (s *Server) opened(b *epub.Book) (any, error) {
	e, err := s.St.Touch(b, b.Cover != "" || b.Own.Cover)
	if err != nil {
		return nil, err
	}
	cover := filepath.Join(s.St.BookDir(b.ID), "cover.jpg")
	if _, err := os.Stat(cover); err != nil && b.Cover != "" && !b.Own.Cover {
		done := make(chan struct{})
		if _, busy := s.covers.LoadOrStore(b.ID, done); !busy {
			go func() {
				defer func() { s.covers.Delete(b.ID); close(done) }()
				makeCover(b, cover)
			}()
		}
	}
	s.copies.Go(func() { _ = s.St.Keep(b) }) // tried again next time if it fails
	// Translated headings need the chapters themselves; the window asks for
	// them after the first page is on screen.
	m := rules.New(s.St.Rules(b.ID))
	toc := append([]epub.TOC{}, b.TOC...)
	for i := range toc {
		toc[i].Title, _ = m.Apply(toc[i].Title)
	}
	sum := b.About
	if b.Own.About == nil {
		sum, _ = m.Apply(sum)
	}
	gap := ""
	if !b.NoTOC || len(b.Own.TOC) > 0 {
		names := make([]string, len(b.TOC))
		for i, t := range b.TOC {
			names[i] = t.Title
		}
		i := s.webInfo(b.ID) // from a link, the reader chose where it starts
		gap = epub.Gaps(names, i == nil || i.Grown)
	}
	return map[string]any{"gap": gap, "shift": s.shiftOf(b.ID), "web": s.webView(b.ID), "summary": sum, "ownSummary": b.Own.About != nil, "bold": b.Own.Bold, "noToc": b.NoTOC && len(b.Own.TOC) == 0, "book": e, "toc": toc, "raw": b.TOC, "edited": s.St.Edited(b.ID), "marks": s.St.Marks(b.ID), "scan": b.Scan, "fixes": len(s.St.Rules(b.ID))}, nil
}

func makeCover(b *epub.Book, dst string) {
	data, err := b.Read(b.Cover)
	if err != nil {
		return
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width*cfg.Height > 60_000_000 || cfg.Width == 0 || cfg.Height == 0 {
		return
	}
	img, err := art.Decode(data)
	if err != nil {
		return
	}
	w := min(360, cfg.Width)
	out := image.NewRGBA(image.Rect(0, 0, w, max(1, cfg.Height*w/cfg.Width)))
	draw.Draw(out, out.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(out, out.Bounds(), img, img.Bounds(), draw.Over, nil)
	var buf bytes.Buffer
	if jpeg.Encode(&buf, out, &jpeg.Options{Quality: 85}) == nil && os.MkdirAll(filepath.Dir(dst), 0o700) == nil {
		_ = os.WriteFile(dst, buf.Bytes(), 0o600)
	}
}

// title gives the current name of a chapter: its translated heading when the
// chapter was translated, with word rules applied.
func (s *Server) titler(b *epub.Book) func(string, int) string {
	f := s.tocTitler(b)
	return func(t string, ch int) string { return f(epub.TOC{Title: t, Ch: ch}) }
}

func (s *Server) tocTitler(b *epub.Book) func(epub.TOC) string {
	m := rules.New(s.St.Rules(b.ID))
	edited := map[int]bool{}
	for _, c := range s.St.Edited(b.ID) {
		edited[c] = true
	}
	orig := map[int][]string{}
	return func(e epub.TOC) string {
		t, ch := e.Title, e.Ch
		if edited[ch] {
			ed := s.St.Edits(b.ID, ch)
			if _, ok := orig[ch]; !ok {
				orig[ch], _ = b.Paragraphs(ch)
			}
			line := func(i int) (was, now string) {
				if i >= len(orig[ch]) {
					return
				}
				was = epub.Squash(epub.Plain(orig[ch][i]))
				if now = was; ed[i].Text != "" {
					now, _ = m.Since(ed[i].At).Apply(epub.Squash(epub.Plain(ed[i].Text)))
				}
				return
			}
			// A title made of a number and the name on a line below it.
			if a, x := line(e.Block); a != "" {
				for k := 1; k < 3; k++ {
					if b, y := line(e.Block + k); b != "" && t == epub.JoinTitle(a, b) {
						return epub.JoinTitle(x, y)
					}
				}
			}
			for i, p := range orig[ch] {
				if i > e.Block+5 {
					break
				}
				if i < e.Block {
					continue
				}
				if e, ok := ed[i]; ok && strings.EqualFold(epub.Squash(epub.Plain(p)), t) {
					out, _ := m.Since(e.At).Apply(epub.Squash(epub.Plain(e.Text)))
					return out
				}
			}
		}
		out, _ := m.Apply(t)
		return out
	}
}

func (s *Server) toc(b *epub.Book) []epub.TOC {
	f := s.tocTitler(b)
	out := append([]epub.TOC{}, b.TOC...)
	for i := range out {
		out[i].Title = f(out[i])
	}
	return out
}

// texts reads the original paragraphs of the whole book once, on all cores.
func (s *Server) texts(b *epub.Book) [][]string {
	s.mu.Lock()
	t := s.text[b.ID]
	s.mu.Unlock()
	if t != nil {
		return t
	}
	t = make([][]string, len(b.Spine))
	each(len(t), func(i int) { t[i], _ = b.Paragraphs(i) })
	s.mu.Lock()
	if s.open[b.ID] == b {
		s.text[b.ID] = t
	}
	s.mu.Unlock()
	return t
}

func each(n int, f func(int)) {
	var wg sync.WaitGroup
	next := make(chan int)
	for range runtime.NumCPU() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				f(i)
			}
		}()
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}

// visible returns every paragraph as the reader sees it now.
func (s *Server) visible(b *epub.Book) [][]string { return s.visibleBut(b, "") }

// visibleBut leaves out one rule, to show what that rule does.
func (s *Server) visibleBut(b *epub.Book, rule string) [][]string {
	src := s.texts(b)
	m := rules.New(slices.DeleteFunc(s.St.Rules(b.ID), func(r rules.Rule) bool { return r.ID == rule && rule != "" }))
	edited := map[int]bool{}
	for _, c := range s.St.Edited(b.ID) {
		edited[c] = true
	}
	out := make([][]string, len(src))
	each(len(src), func(ch int) {
		var ed map[int]epub.Edit
		if edited[ch] {
			ed = s.St.Edits(b.ID, ch)
		}
		ps := make([]string, len(src[ch]))
		for i, t := range src[ch] {
			mm := m
			if e, ok := ed[i]; ok && !m.Wipes(t) {
				t, mm = e.Text, m.Since(e.At)
			}
			ps[i], _ = mm.Apply(epub.Plain(t))
		}
		out[ch] = ps
	})
	return out
}

func containsFold(s, sub string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(sub))
}

func fail(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func (s *Server) get(p string, f func(r *http.Request) (any, error)) { s.handle("GET "+p, f) }

func (s *Server) handle(p string, f func(r *http.Request) (any, error)) {
	s.mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
		if id, n, ok := strings.Cut(r.Header.Get("X-Place"), ":"); ok && n != strconv.Itoa(s.shiftOf(id)) {
			w.Header().Set("X-Moved", "1")
			fail(w, errors.New("new chapters came in, so the novel is loaded again"))
			return
		}
		v, err := f(r)
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(v)
	})
}

func post[T any](s *Server, p string, f func(T) (any, error)) {
	s.handle("POST "+p, func(r *http.Request) (any, error) {
		var v T
		if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64<<20)).Decode(&v); err != nil {
			return nil, err
		}
		return f(v)
	})
}

type ref struct {
	Book  string `json:"b"`
	Ch    int    `json:"ch"`
	Block int    `json:"block"`
	Text  string `json:"text"`
}

type ok struct{}

func (s *Server) bookOf(r *http.Request) (*epub.Book, error) { return s.book(r.URL.Query().Get("b")) }

func (s *Server) routes() {
	s.get("/api/library", func(*http.Request) (any, error) {
		type row struct {
			store.Entry
			Web *webView `json:"web,omitempty"`
		}
		out := []row{}
		for _, e := range s.St.Library() {
			out = append(out, row{e, s.webView(e.ID)})
		}
		return out, nil
	})
	s.get("/api/startup", func(*http.Request) (any, error) { return s.Startup(), nil })
	post(s, "/api/open", func(v struct{ Path, ID string }) (any, error) {
		if v.ID != "" {
			b, err := s.book(v.ID)
			if err != nil {
				return nil, err
			}
			o, err := s.opened(b)
			if i := s.webInfo(v.ID); err == nil && i != nil && i.Fresh > 0 { // seen now
				s.webSeen(v.ID)
			}
			return o, err
		}
		return s.openPath(v.Path)
	})
	post(s, "/api/pick", func(ok) (any, error) {
		p, err := s.PickOpen()
		if err != nil || p == "" {
			return nil, err
		}
		return s.openPath(p)
	})
	post(s, "/api/book", func(v struct {
		Book string `json:"b"`
		store.Details
	}) (any, error) {
		return ok{}, s.St.SetDetails(v.Book, v.Details)
	})
	s.get("/api/collections", func(*http.Request) (any, error) { return s.St.Collections(), nil })
	post(s, "/api/collections", func(v struct{ Old, Name string }) (any, error) {
		return ok{}, s.St.ChangeCollection(v.Old, v.Name)
	})
	post(s, "/api/marks", func(v struct {
		Book string     `json:"b"`
		Mark store.Mark `json:"mark"`
	}) (any, error) {
		if _, found := s.St.Get(v.Book); !found {
			return nil, errors.New("this book is not in your library")
		}
		err := s.St.PutMark(v.Book, v.Mark)
		return s.St.Marks(v.Book), err
	})
	post(s, "/api/marks/delete", func(v struct {
		Book string `json:"b"`
		ID   string `json:"id"`
	}) (any, error) {
		err := s.St.DeleteMark(v.Book, v.ID)
		return s.St.Marks(v.Book), err
	})
	post(s, "/api/remove", func(v ref) (any, error) { return ok{}, s.St.Remove(v.Book) })
	post(s, "/api/progress", func(v struct {
		Book string `json:"b"`
		store.Progress
		Shift *int `json:"shift"`
	}) (any, error) {
		if v.Shift != nil && *v.Shift != s.shiftOf(v.Book) {
			return ok{}, nil // from before chapters got new numbers
		}
		return ok{}, s.St.SetProgress(v.Book, v.Progress)
	})
	s.get("/api/toc", func(r *http.Request) (any, error) {
		b, err := s.bookOf(r)
		if err != nil {
			return nil, err
		}
		return map[string]any{"toc": s.toc(b), "raw": b.TOC, "edited": s.St.Edited(b.ID), "fixes": len(s.St.Rules(b.ID))}, nil
	})
	s.get("/api/chapter", func(r *http.Request) (any, error) {
		b, err := s.bookOf(r)
		if err != nil {
			return nil, err
		}
		ch, err := strconv.Atoi(r.URL.Query().Get("ch"))
		if err != nil || ch < 0 || ch >= len(b.Spine) {
			return nil, errors.New("that chapter does not exist")
		}
		var ed map[int]epub.Edit
		m := rules.New(nil)
		if r.URL.Query().Get("orig") == "" {
			ed, m = s.St.Edits(b.ID, ch), rules.New(s.St.Rules(b.ID))
		}
		h, n, err := b.View(ch, ed, m)
		src := "" // "ai" when a translation or another AI edit is on the page
		for _, e := range ed {
			if src = e.Src; src == "ai" {
				break
			}
		}
		return map[string]any{"html": h, "blocks": n, "edits": len(ed), "src": src}, err
	})
	post(s, "/api/edit", func(v ref) (any, error) {
		b, err := s.book(v.Book)
		if err != nil {
			return nil, err
		}
		if v.Ch < 0 || v.Ch >= len(b.Spine) || v.Block < 0 {
			return nil, errors.New("that paragraph does not exist")
		}
		return ok{}, s.St.PutEdits(v.Book, v.Ch, map[int]epub.Edit{v.Block: {Text: strings.TrimSpace(v.Text), Src: "manual", At: time.Now().UnixMilli(), Fmt: s.St.Edits(v.Book, v.Ch)[v.Block].Fmt}})
	})
	// Bold and italic by hand. The tags in the text say everything about them.
	post(s, "/api/format", func(v struct {
		Book  string `json:"b"`
		Ch    int    `json:"ch"`
		Items []struct {
			Block int    `json:"block"`
			Text  string `json:"text"`
		} `json:"items"`
	}) (any, error) {
		b, err := s.book(v.Book)
		if err != nil {
			return nil, err
		}
		if v.Ch < 0 || v.Ch >= len(b.Spine) || len(v.Items) == 0 {
			return nil, errors.New("that chapter does not exist")
		}
		set := map[int]epub.Edit{}
		for _, x := range v.Items {
			if x.Block < 0 || strings.TrimSpace(x.Text) == "" {
				return nil, errors.New("that paragraph does not exist")
			}
			set[x.Block] = epub.Edit{Text: strings.TrimSpace(x.Text), Src: "manual", At: time.Now().UnixMilli(), Fmt: true}
		}
		return ok{}, s.St.PutEdits(v.Book, v.Ch, set)
	})
	// What happens to the bold text of a novel.
	post(s, "/api/bold", func(v struct {
		Book string `json:"b"`
		Bold string `json:"bold"`
	}) (any, error) {
		b, err := s.book(v.Book)
		if err != nil {
			return nil, err
		}
		if v.Bold != "" && v.Bold != epub.BoldOff && v.Bold != epub.BoldKeep {
			return nil, errors.New("unknown choice")
		}
		r := s.St.Refined(b.ID)
		r.Bold = v.Bold
		return s.saveRefined(b, r)
	})
	post(s, "/api/revert", func(v ref) (any, error) { return ok{}, s.St.Revert(v.Book, v.Ch, v.Block) })

	s.get("/api/rules", func(r *http.Request) (any, error) { return s.St.Rules(r.URL.Query().Get("b")), nil })
	post(s, "/api/rules", func(v struct {
		Book string     `json:"b"`
		Rule rules.Rule `json:"rule"`
	}) (any, error) {
		return ok{}, s.St.PutRule(v.Book, v.Rule)
	})
	post(s, "/api/rules/delete", func(v struct {
		Book string `json:"b"`
		ID   string `json:"id"`
	}) (any, error) {
		return ok{}, s.St.DeleteRule(v.Book, v.ID)
	})
	post(s, "/api/rules/preview", func(v struct {
		Book string     `json:"b"`
		Rule rules.Rule `json:"rule"`
	}) (any, error) {
		return s.preview(v.Book, v.Rule)
	})
	s.get("/api/names", func(r *http.Request) (any, error) {
		b, err := s.bookOf(r)
		if err != nil {
			return nil, err
		}
		return map[string]any{"found": findNames(s.visible(b)), "ai": s.St.Names(b.ID)}, nil
	})
	post(s, "/api/names", func(v struct {
		Book string `json:"b"`
		Src  string `json:"src"`
		Dst  string `json:"dst"`
	}) (any, error) {
		old := s.St.Names(v.Book)[v.Src]
		if err := s.St.SetName(v.Book, v.Src, strings.TrimSpace(v.Dst)); err != nil {
			return nil, err
		}
		if old != "" && v.Dst != "" && old != v.Dst {
			// Chapters already translated follow the new spelling as well.
			return ok{}, s.St.PutRule(v.Book, rules.Rule{Find: old, Replace: strings.TrimSpace(v.Dst), Whole: true, Case: true})
		}
		return ok{}, nil
	})
	s.get("/api/search", func(r *http.Request) (any, error) {
		b, err := s.bookOf(r)
		if err != nil {
			return nil, err
		}
		return s.search(b, r.URL.Query().Get("q")), nil
	})

	s.libraryRoutes()
	s.webRoutes()
	s.updateRoutes()
	s.refineRoutes()
	s.fontRoutes()
	s.get("/api/opening", func(*http.Request) (any, error) {
		return map[string]int64{"done": pdf.Done.Load(), "total": pdf.Total.Load()}, nil
	})
	s.get("/api/settings", func(*http.Request) (any, error) { return s.publicSettings(), nil })
	post(s, "/api/settings", s.saveSettings)
	s.get("/api/ai/tools", func(*http.Request) (any, error) {
		s.setMu.Lock()
		urls := maps.Clone(s.set.URLs)
		s.setMu.Unlock()
		return ai.Tools(urls), nil
	})
	s.get("/api/ai/models", func(r *http.Request) (any, error) {
		c, _ := s.aiConfig(r.URL.Query().Get("p"))
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		return ai.Models(ctx, c)
	})
	post(s, "/api/ai/test", func(v struct{ Provider string }) (any, error) {
		c, _ := s.aiConfig(v.Provider)
		ps := []ai.Para{{N: 1, Text: "你好，世界。"}}
		sys, user := ai.Build(ai.Task{Mode: "translate", Lang: "English"}, "", nil, ps)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		out, err := s.Complete(ctx, c, sys, user)
		if err != nil {
			return nil, err
		}
		got, _ := ai.Parse(out, ps)
		if got[1] == "" {
			return nil, errors.New("it answered, but not in the expected form. Try another model")
		}
		return map[string]string{"text": got[1]}, nil
	})
	s.get("/api/job", func(*http.Request) (any, error) { return s.jobStatus(), nil })
	post(s, "/api/job", func(v jobReq) (any, error) { return ok{}, s.startJob(v) })
	post(s, "/api/job/control", func(v struct{ Act string }) (any, error) { return ok{}, s.controlJob(v.Act) })
	post(s, "/api/manual/prompt", s.manualPrompt)
	post(s, "/api/manual/apply", s.manualApply)

	post(s, "/api/export", func(v ref) (any, error) { return s.export(v.Book) })
	post(s, "/api/browse", func(v struct{ URL string }) (any, error) {
		if !strings.HasPrefix(v.URL, "http://") && !strings.HasPrefix(v.URL, "https://") {
			return nil, errors.New("that link cannot be opened")
		}
		s.Browse(v.URL)
		return ok{}, nil
	})

	s.mux.HandleFunc("GET /cover/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !store.ValidID(id) {
			http.NotFound(w, r)
			return
		}
		if c, busy := s.covers.Load(id); busy {
			select {
			case <-c.(chan struct{}):
			case <-r.Context().Done():
				return
			}
		}
		d, err := os.ReadFile(filepath.Join(s.St.BookDir(id), "cover.jpg"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(d)
	})
	s.mux.HandleFunc("GET /res/{id}/{p...}", func(w http.ResponseWriter, r *http.Request) {
		p := r.PathValue("p")
		t, img := epub.SafeImage(p)
		b, err := s.book(r.PathValue("id"))
		if !img || err != nil {
			http.NotFound(w, r)
			return
		}
		d, err := b.Read(p)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", t)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		w.Header().Set("Cache-Control", "max-age=3600")
		_, _ = w.Write(d)
	})
	s.voiceRoutes()
	s.artRoutes()
	s.writeRoutes()
	files := http.FileServerFS(s.ui)
	s.mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) { files.ServeHTTP(w, r) })
}

func (s *Server) publicSettings() any {
	s.setMu.Lock()
	defer s.setMu.Unlock()
	has := map[string]bool{}
	for k, v := range s.set.Keys {
		has[k] = v != ""
	}
	return map[string]any{"ui": s.set.UI, "provider": s.set.Provider, "models": s.set.Models, "urls": s.set.URLs, "hasKey": has, "parallel": min(max(s.set.Parallel, 1), 6)}
}

func (s *Server) saveSettings(v struct {
	UI       json.RawMessage   `json:"ui"`
	Provider *string           `json:"provider"`
	Models   map[string]string `json:"models"`
	URLs     map[string]string `json:"urls"`
	Keys     map[string]string `json:"keys"`
	Parallel int               `json:"parallel"`
}) (any, error) {
	s.setMu.Lock()
	defer s.setMu.Unlock()
	if len(v.UI) > 0 {
		s.set.UI = v.UI
	}
	if v.Provider != nil {
		s.set.Provider = *v.Provider
	}
	if v.Parallel > 0 {
		s.set.Parallel = v.Parallel
	}
	for k, x := range v.Models {
		s.set.Models[k] = strings.TrimSpace(x)
	}
	for k, x := range v.URLs {
		s.set.URLs[k] = strings.TrimSpace(x)
	}
	for k, x := range v.Keys {
		enc, err := seal(strings.TrimSpace(x))
		if err != nil {
			return nil, err
		}
		s.set.Keys[k] = enc
	}
	return ok{}, store.Save(s.setPath(), s.set)
}

func (s *Server) export(id string) (any, error) {
	b, err := s.book(id)
	if err != nil {
		return nil, err
	}
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || unicode.IsControl(r) {
			return -1
		}
		return r
	}, b.Title)
	if r := []rune(name); len(r) > 100 {
		name = string(r[:100])
	}
	dst, err := s.PickSave(strings.TrimSpace(name)+" (edited).epub", s.St.BookDir(id))
	if err != nil || dst == "" {
		return nil, err
	}
	if !strings.EqualFold(filepath.Ext(dst), ".epub") {
		dst += ".epub"
	}
	if a, e1 := os.Stat(dst); e1 == nil {
		for _, p := range []string{b.Path, s.St.BookPath(id)} {
			if o, e2 := os.Stat(p); e2 == nil && os.SameFile(a, o) {
				return nil, errors.New("choose a different name, so the original book is kept")
			}
		}
	}
	m := rules.New(s.St.Rules(id))
	err = b.Export(dst, func(ch int) map[int]epub.Edit { return s.St.Edits(id, ch) }, m, s.titler(b), "", s.placedPics(b), s.outline(b))
	return map[string]string{"path": dst}, err
}

// outline is what the reader changed about the book, or nil.
func (s *Server) outline(b *epub.Book) *epub.Outline {
	r := b.Own
	r.Bold = "" // no matter of the book's lists
	if r.Empty() {
		return nil
	}
	o := &epub.Outline{Refined: r}
	if len(o.TOC) > 0 {
		o.TOC = s.toc(b)
	}
	if o.Refined.Cover {
		o.Cover = filepath.Join(s.St.BookDir(b.ID), ownCover)
	}
	return o
}

type hitOut struct {
	Ch    int    `json:"ch"`
	Block int    `json:"block"`
	Pre   string `json:"pre"`
	Hit   string `json:"hit"`
	Post  string `json:"post"`
}

func snippet(t []rune, a, b int) (string, string, string) {
	return string(t[max(0, a-50):a]), string(t[a:b]), string(t[b:min(len(t), b+70)])
}

func (s *Server) search(b *epub.Book, q string) any {
	hits := []hitOut{}
	total := 0
	if strings.TrimSpace(q) != "" {
		m := rules.New([]rules.Rule{{ID: "q", Find: q}})
		for ch, ps := range s.visible(b) {
			for i, p := range ps {
				t := []rune(p)
				for _, h := range m.Find(t) {
					total++
					if len(hits) < 300 {
						x, y, z := snippet(t, h.Start, h.End)
						hits = append(hits, hitOut{ch, i, x, y, z})
					}
				}
			}
		}
	}
	return map[string]any{"hits": hits, "total": total}
}

func (s *Server) preview(id string, r rules.Rule) (any, error) {
	b, err := s.book(id)
	if err != nil {
		return nil, err
	}
	r.Off, r.ID = false, "p"
	m := rules.New([]rules.Rule{r})
	hits := []hitOut{}
	total, chs := 0, 0
	for ch, ps := range s.visible(b) {
		n := total
		for i, p := range ps {
			t := []rune(p)
			for _, h := range m.Find(t) {
				total++
				if len(hits) < 4 {
					x, _, z := snippet(t, h.Start, h.End)
					hits = append(hits, hitOut{ch, i, x, string(h.Repl), z})
				}
			}
		}
		if total > n {
			chs++
		}
	}
	return map[string]any{"total": total, "chapters": chs, "hits": hits}, nil
}

type manualReq struct {
	jobReq
	Part  int    `json:"part"`
	Reply string `json:"reply"`
}

func (s *Server) manualGroups(v manualReq) (*epub.Book, [][]ai.Para, error) {
	b, err := s.book(v.Book)
	if err != nil {
		return nil, nil, err
	}
	if len(v.Chapters) != 1 || v.Chapters[0] < 0 || v.Chapters[0] >= len(b.Spine) {
		return nil, nil, errors.New("copy and paste works on one chapter at a time")
	}
	ps, err := s.source(b, v.jobReq, v.Chapters[0])
	return b, ai.Group(ps, groupSize), err
}

// manualPrompt always offers the first unfinished part, so progress needs no
// extra bookkeeping: applied parts drop out of the list.
func (s *Server) manualPrompt(v manualReq) (any, error) {
	b, g, err := s.manualGroups(v)
	if err != nil {
		return nil, err
	}
	if len(g) == 0 {
		return map[string]any{"left": 0}, nil
	}
	sys, user := ai.Build(v.Task, b.Title, s.names(v.Book, g[0]), g[0])
	return map[string]any{"left": len(g), "prompt": sys + "\n\n" + user, "paras": len(g[0])}, nil
}

func (s *Server) manualApply(v manualReq) (any, error) {
	_, g, err := s.manualGroups(v)
	if err != nil {
		return nil, err
	}
	if len(g) == 0 {
		return map[string]any{"applied": 0, "left": 0}, nil
	}
	texts, names := ai.Parse(v.Reply, g[0])
	if len(texts) == 0 {
		return nil, errors.New("no numbered paragraphs like [[12]] were found. Copy the AI's whole reply and paste it here")
	}
	if err := s.store(v.jobReq, v.Chapters[0], names, texts); err != nil {
		return nil, err
	}
	return map[string]any{"applied": len(texts), "asked": len(g[0])}, nil
}

type nameOut struct {
	Name  string   `json:"name"`
	Count int      `json:"count"`
	Like  []string `json:"like,omitempty"`
}

// findNames lists the capitalised names in a novel and flags near-identical
// spellings, the usual sign of a machine translation slip.
func findNames(chs [][]string) []nameOut {
	low, mid, all := map[string]int{}, map[string]int{}, map[string]int{}
	type run struct {
		w     []string
		start bool
	}
	var runs []run
	for _, ps := range chs {
		for _, p := range ps {
			start := true
			var cur run
			flush := func() {
				if len(cur.w) > 0 {
					runs = append(runs, cur)
				}
				cur = run{}
			}
			word := func(w string) {
				w = strings.Trim(w, "'’-")
				if i := strings.LastIndexAny(w, "'’"); i > 0 && (w[i:] == "'s" || w[i:] == "’s") {
					w = w[:i]
				}
				r := []rune(w)
				if len(r) == 0 {
					return
				}
				if unicode.IsUpper(r[0]) && len(r) > 1 && unicode.IsLower(r[len(r)-1]) {
					if len(cur.w) == 0 {
						cur.start = start
					}
					if !start {
						mid[w]++
					}
					cur.w = append(cur.w, w)
				} else {
					low[strings.ToLower(w)]++
					flush()
				}
				start = false
			}
			ws := -1
			for i, r := range p {
				if unicode.IsLetter(r) || r == '\'' || r == '’' || r == '-' {
					if ws < 0 {
						ws = i
					}
					continue
				}
				if ws >= 0 {
					word(p[ws:i])
					if strings.HasSuffix(p[ws:i], "s") && strings.ContainsAny(p[ws:i], "'’") {
						flush()
					}
					ws = -1
				}
				if r != ' ' && r != '\u00a0' {
					flush()
				}
				if strings.ContainsRune(".!?:“\"「『…*[(", r) {
					start = true
				}
			}
			if ws >= 0 {
				word(p[ws:])
			}
			flush()
		}
	}
	common := func(w string) bool { return low[strings.ToLower(w)] > mid[w]/4 }
	for _, r := range runs {
		w := r.w
		for len(w) > 0 && common(w[0]) {
			w = w[1:]
		}
		for len(w) > 0 && common(w[len(w)-1]) {
			w = w[:len(w)-1]
		}
		if len(w) == 0 || len(w) > 4 || len(w) == 1 && mid[w[0]] == 0 {
			continue
		}
		all[strings.Join(w, " ")]++
	}
	out := []nameOut{}
	for n, c := range all {
		if c >= 2 {
			out = append(out, nameOut{Name: n, Count: c})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > 500 {
		out = out[:500]
	}
	key := make([][]rune, len(out))
	for i := range out {
		key[i] = []rune(strings.NewReplacer(" ", "", "-", "", "'", "", "’", "").Replace(strings.ToLower(out[i].Name)))
	}
	for i := range out {
		for j := range out {
			if i != j && similar(key[i], key[j]) {
				out[i].Like = append(out[i].Like, out[j].Name)
			}
		}
	}
	return out
}

func similar(a, b []rune) bool {
	lim := 0
	if n := min(len(a), len(b)); n >= 10 {
		lim = 2
	} else if n >= 5 {
		lim = 1
	}
	if d := len(a) - len(b); d > lim || -d > lim {
		return false
	}
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := range a {
		cur := make([]int, len(b)+1)
		cur[0] = i + 1
		for j := range b {
			c := prev[j]
			if a[i] != b[j] {
				c++
			}
			cur[j+1] = min(c, prev[j+1]+1, cur[j]+1)
		}
		prev = cur
	}
	return prev[len(b)] <= lim
}
