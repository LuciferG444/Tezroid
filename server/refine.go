package server

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	xdraw "golang.org/x/image/draw"

	"tezreader/art"
	"tezreader/epub"
	"tezreader/rules"
	"tezreader/store"
)

const ownCover = "own-cover.jpg"

type refineReq struct {
	Book   string      `json:"b"`
	Title  *string     `json:"title"`
	Author *string     `json:"author"`
	About  *string     `json:"about"`
	TOC    *[]epub.TOC `json:"toc"` // empty goes back to the file's own
}

// own returns a pointer to v, or nil when it is what the file says anyway.
func own(v, file string) *string {
	if v = strings.TrimSpace(v); v == strings.TrimSpace(file) {
		return nil
	}
	return &v
}

func (s *Server) refine(v refineReq) (any, error) {
	b, err := s.book(v.Book)
	if err != nil {
		return nil, err
	}
	r := s.St.Refined(b.ID)
	if v.Title != nil {
		if r.Title = own(*v.Title, b.File.Title); r.Title != nil && *r.Title == "" {
			return nil, errors.New("the novel needs a title")
		}
	}
	if v.Author != nil {
		r.Author = own(*v.Author, b.File.Author)
	}
	if v.About != nil {
		if r.About = own(*v.About, b.File.About); r.About != nil && *r.About == "" {
			r.About = nil
		}
	}
	if v.TOC != nil {
		r.TOC = nil
		for _, t := range *v.TOC {
			if t.Title = epub.Squash(t.Title); t.Title == "" || t.Ch < 0 || t.Ch >= len(b.Spine) || t.Block < 0 {
				continue
			}
			t.Level = min(max(t.Level, 0), 8)
			r.TOC = append(r.TOC, t)
		}
		sort.SliceStable(r.TOC, func(i, j int) bool {
			a, b := r.TOC[i], r.TOC[j]
			return a.Ch < b.Ch || a.Ch == b.Ch && a.Block < b.Block
		})
		if slices.Equal(r.TOC, b.File.TOC) {
			r.TOC = nil
		}
	}
	return s.saveRefined(b, r)
}

func (s *Server) saveRefined(b *epub.Book, r epub.Refined) (any, error) {
	s.copies.Wait() // the book opens again from the library's copy
	if err := s.St.SetRefined(b.ID, r); err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.open[b.ID] == b {
		delete(s.open, b.ID)
		time.AfterFunc(30*time.Second, b.Close) // requests may still be reading
	}
	s.mu.Unlock()
	b, err := s.book(b.ID)
	if err != nil {
		return nil, err
	}
	return s.opened(b)
}

type tocRow struct {
	epub.TOC
	Peek string `json:"peek"` // how the chapter starts
}

func (s *Server) rows(b *epub.Book, toc []epub.TOC) []tocRow {
	text := s.texts(b)
	out := make([]tocRow, len(toc))
	for i, t := range toc {
		out[i].TOC = t
		if t.Ch >= len(text) || t.Frag != "" {
			continue
		}
		for _, p := range text[t.Ch][min(t.Block, len(text[t.Ch])):] {
			p = epub.Squash(epub.Plain(p))
			if p == "" || strings.Contains(strings.ToLower(t.Title), strings.ToLower(p)) {
				continue
			}
			if r := []rune(p); len(r) > 90 {
				p = string(r[:90]) + "…"
			}
			out[i].Peek = p
			break
		}
	}
	return out
}

func (s *Server) saveCover(b *epub.Book, data []byte) (any, error) {
	dir := s.St.BookDir(b.ID)
	r := s.St.Refined(b.ID)
	small := filepath.Join(dir, "cover.jpg")
	if data == nil {
		r.Cover = false
		_ = os.Remove(filepath.Join(dir, ownCover))
		_ = os.Remove(small)
		if b.Cover != "" {
			makeCover(b, small)
		}
		return s.saveRefined(b, r)
	}
	if err := shrink(data, filepath.Join(dir, ownCover), 1600); err != nil {
		return nil, err
	}
	if err := shrink(data, small, 360); err != nil {
		return nil, err
	}
	r.Cover = true
	return s.saveRefined(b, r)
}

// shrink saves a picture as a JPEG no wider than w.
func shrink(data []byte, dst string, w int) error {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return errors.New("this file is not a picture the app can read. Use a PNG, JPEG, WebP or GIF file")
	}
	if cfg.Width*cfg.Height > 100_000_000 || cfg.Width == 0 || cfg.Height == 0 {
		return errors.New("this picture is too large")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return errors.New("this picture is damaged")
	}
	w = min(w, cfg.Width)
	out := image.NewRGBA(image.Rect(0, 0, w, max(1, cfg.Height*w/cfg.Width)))
	draw.Draw(out, out.Bounds(), image.White, image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(out, out.Bounds(), img, img.Bounds(), xdraw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 88}); err != nil {
		return err
	}
	return os.WriteFile(dst, buf.Bytes(), 0o600)
}

/* ---------- description by AI ---------- */

const aboutSystem = `You write the short description that stands beside a novel in a library, like the text on the back of a book.
Write 90 to 150 words in two or three paragraphs, in the language of the text you get. Say who the main character is, where they are and what they face. Use only what the text says.
You get only the opening of the novel. Do not guess what happens later, do not give away a surprise, and do not mention that you saw only a part.
Answer with the description only: no heading, no title, no markdown.`

// Enough for a few chapters and a small part of any plan.
const aboutText = 14000

func (s *Server) describe(ctx context.Context, id string) (any, error) {
	b, err := s.book(id)
	if err != nil {
		return nil, err
	}
	text := s.visible(b)
	// Title pages and notices come first, so start at the first real chapter.
	start := 0
	for i, t := range b.TOC {
		n := 0
		for k := t.Block; t.Ch < len(text) && k < len(text[t.Ch]); k++ {
			n += len([]rune(text[t.Ch][k]))
		}
		if i < 12 && n > 1500 {
			start = t.Ch
			break
		}
	}
	var o strings.Builder
	n := 0
	for ch := start; ch < len(text) && n < aboutText; ch++ {
		for _, p := range text[ch] {
			if p = epub.Squash(p); p != "" && n < aboutText {
				o.WriteString(p + "\n")
				n += len([]rune(p))
			}
		}
	}
	if n < 200 {
		return nil, errors.New("this novel has too little text for a description")
	}
	user := "Title: " + b.Title + "\n"
	if b.Author != "" {
		user += "Author: " + b.Author + "\n"
	}
	user += "\nOpening of the novel:\n" + o.String()
	cfg, _ := s.aiConfig("")
	if cfg.Provider == "" {
		return nil, errors.New("choose an AI tool first, under Settings, AI tools")
	}
	if cfg.Provider == "manual" {
		return map[string]any{"prompt": aboutSystem + "\n\n" + user}, nil
	}
	reply, err := s.Complete(ctx, cfg, aboutSystem, user)
	if err != nil {
		return nil, err
	}
	reply = epub.PlainText(strings.NewReplacer("**", "", "```", "").Replace(reply))
	if reply == "" {
		return nil, errors.New("the AI sent no description. Try again")
	}
	return map[string]any{"text": reply}, nil
}

/* ---------- lines that do not belong to the story ---------- */

var (
	site = regexp.MustCompile(`(?i)https?://|www\s?\.|[\p{L}\d-]{3,}\s?[.．]\s?(c\s?o\s?m|net|org|io|me|co|xyz|site|online|info|cc|club|top|app)\b|patreon|discord\.gg|\bko-?fi\b`)
	plug = regexp.MustCompile(`(?i)\b(read|latest|updated?|chapters?|novels?|website|visit|source|translat(or|ed|ion)|support|stolen|unauthori[sz]ed|amazon|royal road|bookmark|follow|subscribe|advertis\w*)\b`)
	stop = regexp.MustCompile(`[.!?。！？…]["”’」』)]*\s+`)
)

type repeat struct {
	Text  string `json:"text"`
	Count int    `json:"count"` // chapters
	Site  bool   `json:"site"`
}

// repeats lists lines that stand in many chapters or name a website.
func (s *Server) repeats(b *epub.Book) []repeat {
	text := s.visible(b)
	type seen struct {
		text  string
		chs   map[int]bool
		whole bool
	}
	all := map[string]*seen{}
	add := func(t string, ch int, whole bool) {
		t = strings.TrimSpace(t)
		if n := len([]rune(t)); n < 8 || n > 260 {
			return
		}
		k := rules.Bare(t)
		if len([]rune(k)) < 8 {
			return
		}
		x := all[k]
		if x == nil {
			x = &seen{text: t, chs: map[int]bool{}}
			all[k] = x
		}
		x.chs[ch] = true
		x.whole = x.whole || whole
	}
	for ch, ps := range text {
		for _, p := range ps {
			p = epub.Squash(p)
			cuts := stop.FindAllStringIndex(p, -1)
			add(p, ch, true)
			if len(cuts) == 0 || len(cuts) == 1 && cuts[0][1] == len(p) {
				continue
			}
			at := 0
			for _, c := range append(cuts, []int{len(p), len(p)}) {
				add(p[at:c[1]], ch, false)
				at = c[1]
			}
		}
	}
	chapterTitle := map[string]bool{}
	for _, t := range b.TOC {
		chapterTitle[rules.Bare(t.Title)] = true
	}
	var list []*seen
	for k, x := range all {
		n := len(x.chs)
		url := site.MatchString(x.text)
		if chapterTitle[k] || !(url || n >= 3 && (plug.MatchString(x.text) || n*4 >= len(text) && len([]rune(k)) >= 14)) {
			continue
		}
		list = append(list, x)
	}
	sort.Slice(list, func(i, j int) bool {
		if len(list[i].chs) != len(list[j].chs) {
			return len(list[i].chs) > len(list[j].chs)
		}
		if list[i].whole != list[j].whole {
			return list[i].whole
		}
		return list[i].text < list[j].text
	})
	// Lines that differ a little are one suggestion.
	out := []repeat{}
	var taken []*rules.Matcher
	var got []map[int]bool
	for _, x := range list {
		at := slices.IndexFunc(taken, func(m *rules.Matcher) bool { return len(m.Find([]rune(x.text))) > 0 })
		if at < 0 {
			if len(out) == 40 {
				continue
			}
			taken = append(taken, rules.New([]rules.Rule{{ID: "x", Find: x.text, Cut: true, Near: true}}))
			got = append(got, x.chs)
			out = append(out, repeat{Text: x.text, Site: site.MatchString(x.text)})
			continue
		}
		for c := range x.chs {
			got[at][c] = true
		}
	}
	for i := range out {
		out[i].Count = len(got[i])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Site != out[j].Site {
			return out[i].Site
		}
		return out[i].Count > out[j].Count
	})
	return out
}

type cutHit struct {
	Ch    int    `json:"ch"`
	Block int    `json:"block"`
	Pre   string `json:"pre"`
	Hit   string `json:"hit"`
	Post  string `json:"post"`
	Count int    `json:"count"`
	Para  string `json:"para"` // the whole paragraph, to keep it
}

type cutReq struct {
	Book  string       `json:"b"`
	Rules []rules.Rule `json:"rules"`
}

// previewCut shows every paragraph that would lose something.
func (s *Server) previewCut(v cutReq) (any, error) {
	b, err := s.book(v.Book)
	if err != nil {
		return nil, err
	}
	but := ""
	for i := range v.Rules {
		but = v.Rules[i].ID
		v.Rules[i].Off, v.Rules[i].Cut, v.Rules[i].Keep = false, true, nil
	}
	m := rules.New(v.Rules)
	hits, at := []*cutHit{}, map[string]*cutHit{}
	total, chs := 0, map[int]bool{}
	if !m.Empty() {
		for ch, ps := range s.visibleBut(b, but) {
			for i, p := range ps {
				t := []rune(p)
				f := m.Find(t)
				if len(f) == 0 {
					continue
				}
				total++
				chs[ch] = true
				k := rules.Bare(p)
				if x := at[k]; x != nil {
					x.Count++
					continue
				}
				x := &cutHit{Ch: ch, Block: i, Count: 1, Para: p}
				if len(hits) < 300 {
					x.Pre, x.Hit, x.Post = snippet(t, f[0].Start, f[0].End)
					hits = append(hits, x)
				}
				at[k] = x
			}
		}
	}
	return map[string]any{"total": total, "chapters": len(chs), "hits": hits, "kinds": len(at)}, nil
}

/* ---------- taking a translation out again ---------- */

type dropReq struct {
	Book string `json:"b"`
	From int    `json:"from"`
	To   int    `json:"to"`
	Hand bool   `json:"hand"` // translated paragraphs that were corrected by hand too
	Do   bool   `json:"do"`
}

func otherScript(a, b string) bool {
	han := func(s string) bool { return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) }) }
	return han(a) && han(b) && latin(a) != latin(b)
}

func (s *Server) dropTranslation(v dropReq) (any, error) {
	if st := s.jobStatus(); v.Do && st != nil && st.Book == v.Book && (st.Status == "running" || st.Status == "paused") {
		return nil, errors.New("the AI is still working on this novel. Stop it first")
	}
	b, err := s.book(v.Book)
	if err != nil {
		return nil, err
	}
	var chs []int
	for _, c := range s.St.Edited(v.Book) {
		if c >= v.From && c <= v.To {
			chs = append(chs, c)
		}
	}
	paras, hand, in, orig := 0, 0, map[int]bool{}, map[int][]string{}
	// Older edits do not say that they changed a translation,
	// so a different alphabet than the original counts as well.
	from := func(ch, k int, e epub.Edit) bool {
		if store.Translated(e) {
			return true
		}
		if orig[ch] == nil {
			orig[ch], _ = b.Paragraphs(ch)
		}
		return k < len(orig[ch]) && otherScript(epub.Plain(orig[ch][k]), epub.Plain(e.Text))
	}
	match := func(ch, k int, e epub.Edit) bool { return from(ch, k, e) && (e.Src == "ai" || v.Hand) }
	for _, ch := range chs {
		for k, e := range s.St.Edits(v.Book, ch) {
			if !from(ch, k, e) {
				continue
			}
			in[ch] = true
			if e.Src == "ai" {
				paras++
			} else {
				hand++
			}
		}
	}
	if v.Do {
		if err := s.St.Drop(v.Book, chs, match); err != nil {
			return nil, err
		}
	}
	return map[string]any{"paras": paras, "hand": hand, "chapters": len(in), "back": s.St.HasDropped(v.Book)}, nil
}

func (s *Server) refineRoutes() {
	post(s, "/api/refine", s.refine)
	s.get("/api/refine", func(r *http.Request) (any, error) {
		b, err := s.bookOf(r)
		if err != nil {
			return nil, err
		}
		toc := b.TOC
		if r.URL.Query().Has("find") {
			toc = b.FindChapters()
		} else if r.URL.Query().Has("file") {
			toc = b.File.TOC
		}
		return map[string]any{"title": b.Title, "author": b.Author, "file": map[string]string{"title": b.File.Title, "author": b.File.Author}, "toc": s.rows(b, toc), "none": b.NoTOC && len(b.Own.TOC) == 0, "own": len(b.Own.TOC) > 0, "noToc": b.NoTOC}, nil
	})
	s.get("/api/refine/pictures", func(r *http.Request) (any, error) {
		b, err := s.bookOf(r)
		if err != nil {
			return nil, err
		}
		return map[string]any{"pictures": b.Pictures(), "own": b.Own.Cover, "file": b.Cover != ""}, nil
	})
	post(s, "/api/refine/cover", func(v struct {
		Book string `json:"b"`
		Data []byte `json:"data"`
		Path string `json:"path"`
		Art  string `json:"art"` // one of the novel's own pictures
	}) (any, error) {
		b, err := s.book(v.Book)
		if err != nil {
			return nil, err
		}
		if v.Art != "" {
			dir := s.St.BookDir(b.ID)
			if v.Data, err = os.ReadFile(art.Path(dir, v.Art)); err != nil {
				return nil, errors.New("this picture was deleted")
			}
			if a, err := art.Load(dir); err == nil {
				for _, p := range a.Pictures {
					if p.ID == v.Art && !p.Kept {
						p.Kept, p.Placed = true, false
						_, _ = art.Update(dir, p)
					}
				}
			}
		} else if v.Path != "" {
			if _, img := epub.SafeImage(v.Path); !img {
				return nil, errors.New("that is not a picture")
			}
			if v.Data, err = b.Read(v.Path); err != nil {
				return nil, err
			}
		}
		if len(v.Data) == 0 {
			v.Data = nil
		}
		return s.saveCover(b, v.Data)
	})
	s.handle("POST /api/about", func(r *http.Request) (any, error) { return s.describe(r.Context(), r.URL.Query().Get("b")) })
	s.get("/api/repeats", func(r *http.Request) (any, error) {
		b, err := s.bookOf(r)
		if err != nil {
			return nil, err
		}
		return s.repeats(b), nil
	})
	post(s, "/api/cut/preview", s.previewCut)
	post(s, "/api/translation", s.dropTranslation)
	post(s, "/api/translation/back", func(v ref) (any, error) { return ok{}, s.St.Undrop(v.Book) })
}
