package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"tezreader/art"
	"tezreader/epub"
	"tezreader/store"
	"tezreader/web"
)

/* Update novel: adding the chapters that a newer file or a website has, to a
   novel in the library. A first request compares and changes nothing. */

// updSeen is the last comparison. Only one is kept.
type updSeen struct {
	id    string
	files int // of the novel when it was compared
	other *epub.Book
	novel *web.Novel
	c     epub.Compared
	show  []int // which of c.List the person sees
}

type updLine struct {
	Title string `json:"title"`
	State string `json:"state"`
}

type updView struct {
	Title    string    `json:"title"`
	Author   string    `json:"author"`
	Chapters int       `json:"chapters"` // in the new file or on the site
	Have     int       `json:"have"`     // of them in the novel already
	Doubt    string    `json:"doubt"`    // why it may be another novel, or ""
	Gap      string    `json:"gap"`      // which chapters are missing in between, or ""
	Host     string    `json:"host,omitempty"`
	List     []updLine `json:"list"`
}

func (s *Server) setSeen(u *updSeen) {
	s.updMu.Lock()
	defer s.updMu.Unlock()
	if s.upd != nil && s.upd.other != nil {
		s.upd.other.Close()
	}
	s.upd = u
}

// whole reads a novel's book into memory, as its file is.
func (s *Server) whole(id string) (*epub.Book, error) {
	if _, found := s.St.Get(id); !found {
		return nil, errors.New("this book is not in your library")
	}
	p := s.St.BookPath(id)
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, errors.New("the novel's file is no longer in the library folder")
	}
	b, err := epub.Load(data, p)
	if err != nil { // not copied into the library yet, and in a ZIP or a PDF
		if b, err = epub.Open(p); err != nil {
			return nil, err
		}
	}
	if b.ID != id {
		b.Close()
		return nil, errors.New("the novel's file was changed outside the app")
	}
	return b, nil
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func (u *updSeen) view(mine string, title, author string) updView {
	v := updView{Title: title, Author: author, List: []updLine{}}
	for i, f := range u.c.List {
		if f.Cont >= 0 {
			continue
		}
		u.show = append(u.show, i)
		t := f.Title
		if t == "" {
			t = "A page without a title"
		}
		if r := []rune(t); len(r) > 160 {
			t = string(r[:160]) + "…"
		}
		v.List = append(v.List, updLine{t, f.State})
		if f.State != epub.StateExtra {
			v.Chapters++
		}
		if f.State == epub.StateHave || f.State == epub.StateChanged {
			v.Have++
		}
	}
	known := u.c.Text + u.c.Name
	switch {
	case known == 0 && !epub.SameTitle(mine, title):
		v.Doubt = fmt.Sprintf("This looks like another novel. It is called “%s” and none of its chapters match yours.", title)
	case known+u.c.Number == 0 && v.Chapters > 0:
		v.Doubt = "None of these chapters could be matched with yours by name or number. Choose only the ones that you do not have."
	case known == 0 && u.c.Number > 0 && u.other != nil:
		v.Doubt = "Only the chapter numbers match, not the text. It may be another novel, or another translation of this one."
	}
	if u.c.FarFrom {
		if u.c.Next == u.c.Last+2 {
			v.Gap = fmt.Sprintf("Chapter %s is missing. Your novel ends with chapter %s, and the first new one is %s.", num(u.c.Last+1), num(u.c.Last), num(u.c.Next))
		} else {
			v.Gap = fmt.Sprintf("Your novel ends with chapter %s, and the first new one is chapter %s. The ones in between are missing.", num(u.c.Last), num(u.c.Next))
		}
	}
	return v
}

func (s *Server) nameOf(b *epub.Book) string {
	if r := s.St.Refined(b.ID); r.Title != nil {
		return *r.Title
	}
	return b.Title
}

func (s *Server) updateFile(v struct {
	Book string `json:"b"`
	Path string `json:"path"`
}) (any, error) {
	old, err := s.whole(v.Book)
	if err != nil {
		return nil, err
	}
	defer old.Close()
	n, err := epub.Open(v.Path)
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
	if n.Scan {
		n.Close()
		return nil, errors.New("this PDF holds only pictures of pages, so its chapters can't be found")
	}
	if n.ID == old.ID && len(n.Spine) == len(old.Spine) {
		n.Close()
		return nil, errors.New("this is the same file that the novel was made from. Choose a newer one")
	}
	u := &updSeen{id: v.Book, files: len(old.Spine), other: n, c: epub.Compare(old.Chapters(), n.Chapters())}
	out := u.view(s.nameOf(old), n.Title, n.Author)
	s.setSeen(u)
	return out, nil
}

func titles(l []web.Link) []string {
	out := make([]string, len(l))
	for i, x := range l {
		out[i] = x.Title
	}
	return out
}

func (s *Server) updateLink(ctx context.Context, id, link string) (any, error) {
	old, err := s.whole(id)
	if err != nil {
		return nil, err
	}
	defer old.Close()
	count := func(n int) { s.webMu.Lock(); s.web.found = n; s.webMu.Unlock() }
	count(0)
	n, err := s.Web.Look(ctx, link, count)
	if err != nil {
		return nil, err
	}
	u := &updSeen{id: id, files: len(old.Spine), novel: n, c: epub.Compare(old.Chapters(), epub.TitleUnits(titles(n.Chapters)))}
	if i := s.webInfo(id); i != nil { // links that are known already say more than titles
		for k, l := range n.Chapters {
			if at := slices.IndexFunc(i.Chapters, func(c web.Chapter) bool { return c.URL == l.URL }); at >= 0 {
				f := &u.c.List[k]
				f.State, f.Old = epub.StateHave, at
				if i.Grown {
					f.Old = i.Chapters[at].At - 1
				}
				u.c.Name++
			}
		}
	}
	v := u.view(s.nameOf(old), n.Title, n.Author)
	if n.Walk { // the title of a chapter page says little about the novel
		v.Doubt = ""
	}
	if p, err := url.Parse(n.URL); err == nil {
		v.Host = strings.TrimPrefix(p.Hostname(), "www.")
	}
	s.setSeen(u)
	return struct {
		updView
		Walk bool `json:"walk"`
	}{v, n.Walk}, nil
}

// free says why a novel can't change now.
func (s *Server) free(id string) error {
	if st := s.jobStatus(); st != nil && st.Book == id && (st.Status == "running" || st.Status == "paused") {
		return errors.New("AI is working on this novel. Wait until it is done, or stop it first")
	}
	s.artMu.Lock()
	drawing := s.art != nil && s.art.state().Status == "drawing" && s.art.state().Book == id
	s.artMu.Unlock()
	if drawing {
		return errors.New("a picture for this novel is being made. Try again when it is done")
	}
	s.webMu.Lock()
	defer s.webMu.Unlock()
	if s.web.now != nil && s.web.now.ID == id || slices.ContainsFunc(s.web.queue, func(t *webTask) bool { return t.id == id }) {
		return errors.New("chapters of this novel are being fetched. Wait until that is done, or stop it first")
	}
	return nil
}

func (s *Server) updateApply(v struct {
	Book    string `json:"b"`
	Add     []int  `json:"add"`
	Replace bool   `json:"replace"`
}) (any, error) {
	s.updMu.Lock()
	u := s.upd
	s.updMu.Unlock()
	if u == nil || u.id != v.Book {
		return nil, errors.New("choose the newer file or link again first")
	}
	if err := s.free(v.Book); err != nil {
		return nil, err
	}
	want := map[int]bool{}
	for _, k := range v.Add {
		if k < 0 || k >= len(u.show) {
			return nil, errors.New("that chapter does not exist")
		}
		if f := u.c.List[u.show[k]]; u.novel != nil && u.novel.Walk || f.State == epub.StateNew || f.State == epub.StateExtra {
			want[u.show[k]] = true
		}
	}
	old, err := s.whole(v.Book)
	if err != nil {
		return nil, err
	}
	defer old.Close()
	if len(old.Spine) != u.files {
		return nil, errors.New("the novel has changed since. Choose the newer file or link again")
	}
	if u.novel != nil {
		return s.linkApply(u, want)
	}
	var add []epub.Insert
	swap := map[int]epub.Insert{}
	for i, f := range u.c.List {
		if !want[i] && !(f.Cont >= 0 && want[f.Cont]) {
			continue
		}
		a, err := u.other.Take(f.Unit)
		if err != nil {
			return nil, err
		}
		a.After, a.Quiet = f.After, f.Cont >= 0
		add = append(add, a)
	}
	n := len(want)
	skipped := 0
	if v.Replace {
		mine := s.replaceable(v.Book, old)
		for i, f := range u.c.List {
			if f.State != epub.StateChanged {
				continue
			}
			long := slices.ContainsFunc(u.c.List, func(o epub.Found) bool { return o.Cont == i })
			twice := slices.ContainsFunc(u.c.List[:i], func(o epub.Found) bool { return o.Old == f.Old })
			if long || twice || !mine(f.Old) {
				skipped++
				continue
			}
			a, err := u.other.Take(f.Unit)
			if err != nil {
				return nil, err
			}
			swap[f.Old] = a
		}
	}
	if len(add)+len(swap) == 0 {
		if skipped > 0 {
			return nil, errors.New("nothing was changed, because you made notes or changes in the chapters that are different")
		}
		return nil, errors.New("choose at least one chapter")
	}
	info := s.webInfo(v.Book)
	g, err := s.grow(old, add, swap, n)
	if err != nil {
		return nil, err
	}
	if info != nil { // from now on chapters are added to this book, not built anew
		for k := range info.Chapters {
			if !info.Grown {
				info.Chapters[k].At = k + 1
			}
		}
		info.Grown, info.Going, info.New, info.Wait = true, false, false, nil
		shiftInfo(info, g.Index)
		if err := s.setWeb(v.Book, info); err != nil {
			return nil, err
		}
	}
	s.setSeen(nil)
	return map[string]int{"added": n, "replaced": len(swap), "kept": skipped}, nil
}

func shiftInfo(i *web.Info, index []int) {
	i.Chapters = slices.Clone(i.Chapters)
	for k := range i.Chapters {
		if at := i.Chapters[k].At - 1; at >= 0 && at < len(index) {
			i.Chapters[k].At = index[at] + 1
		}
	}
}

// replaceable tells which chapters can get other text: those in a file of
// their own, in which the reader made nothing.
func (s *Server) replaceable(id string, old *epub.Book) func(int) bool {
	touched := s.St.Touched(id)
	bad := map[int]bool{}
	if a, err := art.Load(s.St.BookDir(id)); err == nil {
		for _, p := range a.Pictures {
			bad[p.Ch] = bad[p.Ch] || p.Placed
		}
	}
	for _, t := range s.St.Refined(id).TOC {
		bad[t.Ch] = bad[t.Ch] || t.Block > 0
	}
	last := -1
	for _, u := range old.Chapters() {
		if u.Part {
			bad[u.Ch] = true
		} else if !u.Named && !u.HasNum && last >= 0 {
			bad[last] = true // it goes on in the next file
		} else {
			last = u.Ch
		}
	}
	return func(ch int) bool { return ch >= 0 && !bad[ch] && !touched(ch) }
}

// grow puts the longer book in the place of the old one. undo is how many
// chapters the person added, or -1 when this can't be taken back.
func (s *Server) grow(old *epub.Book, add []epub.Insert, swap map[int]epub.Insert, undo int) (g epub.Grown, err error) {
	id := old.ID
	dir := s.St.BookDir(id)
	s.copies.Wait()
	if !strings.HasPrefix(s.St.BookPath(id), dir) { // the first copy did not work
		if err = s.St.Keep(old); err != nil {
			return
		}
	}
	tmp := filepath.Join(dir, "longer.epub.tmp")
	if g, err = old.Grow(tmp, add, swap); err != nil {
		return
	}
	n, err := epub.Open(tmp) // never put a book in place that does not open
	if err == nil {
		if n.ID != id || len(n.Spine) != g.Files {
			err = errors.New("the longer book could not be made, so nothing has changed")
		}
		n.Close()
	}
	if err != nil {
		os.Remove(tmp)
		return
	}
	h := store.Shift{Index: g.Index, Chapters: g.Files, TOC: g.TOC}
	var b *store.Before
	if undo >= 0 {
		var swapped []int
		for ch := range swap {
			swapped = append(swapped, ch)
		}
		b = store.NewBefore(len(old.Spine), g.Index, swapped, undo)
	}
	err = s.swapBook(id, func() error {
		s.moved(id, h)
		return s.St.Update(id, tmp, h, b, web.InfoFiles)
	})
	if err != nil {
		os.Remove(tmp)
		return
	}
	return g, art.Move(dir, h.At)
}

// moved counts how often the chapters of a novel got new numbers. A window that
// still has the old numbers sends the old count, and is told to load again.
func (s *Server) moved(id string, h store.Shift) {
	if h.Same() {
		return
	}
	s.shiftMu.Lock()
	defer s.shiftMu.Unlock()
	if s.shifts == nil {
		s.shifts = map[string]int{}
	}
	s.shifts[id]++
}

func (s *Server) shiftOf(id string) int {
	s.shiftMu.Lock()
	defer s.shiftMu.Unlock()
	return s.shifts[id]
}

// swapBook changes a novel's file while nobody has it open.
func (s *Server) swapBook(id string, f func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b := s.open[id]; b != nil {
		b.Close()
	}
	for _, b := range s.closing {
		if b.ID == id {
			b.Close()
		}
	}
	delete(s.open, id)
	delete(s.text, id)
	err := f()
	s.castMu.Lock()
	clear(s.casts)
	s.castMu.Unlock()
	return err
}

func (s *Server) updateUndo(v ref) (any, error) {
	if err := s.free(v.Book); err != nil {
		return nil, err
	}
	s.setSeen(nil)
	dir := s.St.BookDir(v.Book)
	var h store.Shift
	err := s.swapBook(v.Book, func() (err error) {
		h, err = s.St.Undo(v.Book)
		s.moved(v.Book, h)
		return
	})
	if err != nil {
		return nil, err
	}
	if err := art.Move(dir, h.At); err != nil {
		return nil, err
	}
	// The link as it was. It waits, so that the chapters do not come right back.
	i, _ := web.Load(s.St.BeforeDir(v.Book))
	for _, n := range web.InfoFiles {
		_ = os.Remove(filepath.Join(dir, n))
	}
	s.webMu.Lock()
	delete(s.web.infos, dir)
	s.webMu.Unlock()
	if i != nil && i.URL != "" {
		i.Paused, i.Going = true, false
		if err := s.setWeb(v.Book, i); err != nil {
			return nil, err
		}
	}
	s.St.Forget(v.Book)
	return ok{}, nil
}

/* ---------- links for novels that came from a file ---------- */

func (s *Server) linkApply(u *updSeen, want map[int]bool) (any, error) {
	e, _ := s.St.Get(u.id)
	i := &web.Info{URL: u.novel.URL, Walk: u.novel.Walk, Grown: true, Near: map[string][2]string{}}
	next := "" // the next one that the book has
	for k := len(u.c.List) - 1; k >= 0; k-- {
		f, l := u.c.List[k], u.novel.Chapters[k]
		if f.Old >= 0 {
			next = l.URL
		} else if want[k] && !f.HasNum {
			before := ""
			for j := k - 1; j >= 0 && before == ""; j-- {
				if want[j] || u.c.List[j].Old >= 0 {
					before = u.novel.Chapters[j].URL
				}
			}
			i.Near[l.URL] = [2]string{before, next}
		}
	}
	for k, f := range u.c.List {
		l := u.novel.Chapters[k]
		switch {
		case want[k]:
			i.Wait = append(i.Wait, l)
		case f.Old >= 0:
			i.Chapters = append(i.Chapters, web.Chapter{Link: l, At: f.Old + 1})
		}
	}
	if len(want) == 0 && len(i.Chapters) == 0 {
		return nil, errors.New("choose at least one chapter")
	}
	if was := s.webInfo(u.id); was != nil && !was.Grown && strings.TrimSuffix(was.URL, "/") == strings.TrimSuffix(i.URL, "/") {
		if !slices.ContainsFunc(i.Wait, func(l web.Link) bool { return web.Earlier(u.novel.Chapters, was.Links(), l) }) {
			i = was // the same site it was built from: nothing new to set up
			i.Wait = nil
			for k, l := range u.novel.Chapters {
				if want[k] {
					i.Wait = append(i.Wait, l)
				}
			}
		}
	}
	i.Going = len(i.Wait) > 0
	s.St.Forget(u.id)
	if err := s.setWeb(u.id, i); err != nil {
		return nil, err
	}
	if len(i.Wait) > 0 {
		s.webAdd(&webTask{id: u.id, title: e.Title, info: s.webInfo(u.id), fetch: true})
	}
	s.setSeen(nil)
	return map[string]int{"added": len(i.Wait), "replaced": 0, "kept": 0}, nil
}

// linkWait finds what a site has after the chapters of a grown book.
func (s *Server) linkWait(id string, i *web.Info, n *web.Novel) error {
	old, err := s.whole(id)
	if err != nil {
		return err
	}
	c := epub.Compare(old.Chapters(), epub.TitleUnits(titles(n.Chapters)))
	last := -1
	for k, l := range n.Chapters {
		if known(i, l.URL) || c.List[k].Old >= 0 {
			last = k
		}
	}
	if last < 0 {
		return errors.New("the site's list no longer holds the chapters you have. If the novel moved, change its link")
	}
	i.Wait = slices.Clone(n.Chapters[last+1:])
	return nil
}

// linkHas finds a chapter that was fetched in the book: its place from 1, or 0.
// skip is the address where the first chapter after those the book has should
// be, and to its last one, when the site's addresses count up.
func (s *Server) linkHas(t *webTask, l web.Link, x *web.Text) (at int, to *web.Chapter, skip string) {
	if t.units == nil {
		old, err := s.whole(t.id)
		if err != nil {
			return
		}
		t.units = old.Chapters()
		old.Close()
	}
	u := epub.TextUnit(l.Title, strings.Split(epub.PlainText(x.HTML), "\n"))
	f := epub.Compare(t.units, []epub.Unit{u}).List[0]
	if f.Old < 0 {
		return
	}
	at = f.Old + 1
	if !u.HasNum || epub.Repeats(t.units) {
		return
	}
	last, ch := int(u.Num), 0
	for _, o := range t.units {
		if o.HasNum && o.Num == float64(last+1) {
			last, ch = last+1, o.Ch
		}
	}
	if last-int(u.Num) >= 3 {
		if skip = web.Count(l, x.Next, last+1); skip != "" {
			to = &web.Chapter{Link: web.Link{Title: fmt.Sprintf("Chapter %d", last), URL: web.Count(l, x.Next, last)}, At: ch + 1}
		}
	}
	return
}

// linkKeep adds chapters that were fetched to a book that was not built here.
func (s *Server) linkKeep(t *webTask, parts map[int]web.Part) error {
	i := t.info
	old, err := s.whole(t.id)
	if err != nil {
		return err
	}
	units := old.Chapters()
	var add []epub.Insert
	var which []int
	swap := map[int]epub.Insert{}
	after := map[int]int{} // of the new ones
	for k, c := range i.Chapters {
		p, here := parts[k]
		if !here {
			continue
		}
		a := p.Insert(k, c.Title)
		if c.At > 0 {
			swap[c.At-1] = a
			continue
		}
		if to, _, ok := epub.Where(units, c.Title); ok {
			a.After = to
		} else {
			a.After = s.beside(i, k, after, units, len(old.Spine)-1)
		}
		after[k] = a.After
		add, which = append(add, a), append(which, k)
	}
	// New numbers must not come while AI works through the old ones.
	for slices.ContainsFunc(add, func(a epub.Insert) bool { return a.After < len(old.Spine)-1 }) {
		st := s.jobStatus()
		if st == nil || st.Book != t.id || st.Status != "running" && st.Status != "paused" {
			break
		}
		if s.stopped() || s.webClosed() {
			return errors.New("AI is working on this novel, so the new chapters could not be added yet")
		}
		time.Sleep(500 * time.Millisecond)
	}
	g, err := s.grow(old, add, swap, -1)
	if err != nil {
		return err
	}
	shiftInfo(i, g.Index)
	for n, k := range which {
		i.Chapters[k].At = g.Added[n] + 1
	}
	return s.setWeb(t.id, i)
}

// beside finds the place of chapter k, whose title has no number, from the
// chapters around it.
func (s *Server) beside(i *web.Info, k int, after map[int]int, units []epub.Unit, end int) int {
	find := func(link string) int {
		return slices.IndexFunc(i.Chapters, func(c web.Chapter) bool { return link != "" && c.URL == link })
	}
	before, next := k-1, -1
	if n, ok := i.Near[i.Chapters[k].URL]; ok {
		before, next = find(n[0]), find(n[1])
	} else if i.Walk {
		next = k + 1
	}
	if before >= 0 {
		if at, fresh := after[before]; fresh {
			return at
		} else if at := i.Chapters[before].At; at > 0 {
			return at - 1
		}
	}
	for ; next >= 0 && next < len(i.Chapters); next++ {
		if at := i.Chapters[next].At; at > 0 {
			return at - 2
		}
		if to, _, ok := epub.Where(units, i.Chapters[next].Title); ok {
			return to
		}
	}
	return end
}

func (s *Server) updateRoutes() {
	post(s, "/api/update/file", s.updateFile)
	post(s, "/api/update/link", func(v struct {
		Book string `json:"b"`
		URL  string `json:"url"`
	}) (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return s.updateLink(ctx, v.Book, v.URL)
	})
	post(s, "/api/update/apply", s.updateApply)
	post(s, "/api/update/undo", s.updateUndo)
	// The file dialog of the computer. Phones pass a path to /api/update/file.
	post(s, "/api/update/pick", func(ok) (any, error) {
		p, err := s.PickOpen()
		return map[string]string{"path": p}, err
	})
	s.get("/api/update", func(r *http.Request) (any, error) {
		b := s.St.Before(r.URL.Query().Get("b"))
		if b == nil {
			return map[string]any{"undo": false}, nil
		}
		return map[string]any{"undo": true, "added": b.Added, "replaced": len(b.Swapped), "time": b.Time}, nil
	})
}
