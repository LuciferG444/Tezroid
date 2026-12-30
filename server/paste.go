package server

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"tezreader/epub"
	"tezreader/web"
)

/* Chapters that the reader pastes: new ones go to their place by number, and
   one that is there can get other text. */

type pasteRow struct {
	Ch     int     `json:"ch"`
	Title  string  `json:"title"`
	Num    float64 `json:"num"`
	HasNum bool    `json:"hasNum"`
	Empty  bool    `json:"empty,omitempty"` // a chapter whose text could not be fetched
	Made   bool    `json:"made,omitempty"`  // it holds notes or changes
	No     string  `json:"no,omitempty"`    // why its text can't be replaced
}

type pasteView struct {
	Numbered bool       `json:"numbered"`
	Missing  [][2]int   `json:"missing"`
	Next     int        `json:"next"` // the number after the last one
	List     []pasteRow `json:"list"`
	At       int        `json:"at"` // the chapter that was added, or -1
	Shift    int        `json:"shift"`
	units    []epub.Unit
}

func (s *Server) pasteView(id string, old *epub.Book) pasteView {
	units := old.Chapters()
	bad := map[int]bool{}
	if i := s.webInfo(id); i != nil {
		for k, c := range i.Chapters {
			if c.Bad && i.Grown {
				bad[c.At-1] = true
			} else if c.Bad {
				bad[k] = true
			}
		}
	}
	names, split := map[int]string{}, map[int]bool{}
	for _, t := range s.St.Refined(id).TOC {
		if _, have := names[t.Ch]; !have {
			names[t.Ch] = t.Title
		}
		split[t.Ch] = split[t.Ch] || t.Block > 0
	}
	touched := s.St.Touched(id)
	v := pasteView{Missing: [][2]int{}, List: []pasteRow{}, At: -1, units: units}
	for k, u := range units {
		if t := names[u.Ch]; t != "" && !u.Part {
			u.Title, u.Named = t, true
			if vol, n, ok := epub.ChapterNumber(t); ok {
				u.Vol, u.Num, u.HasNum = vol, n, true
			}
			units[k] = u
		}
		n := len(v.List)
		if !u.Named && !u.HasNum && n > 0 {
			v.List[n-1].No = "This chapter is spread over several files of the book, so its text can't be replaced as a whole."
			continue
		}
		r := pasteRow{Ch: u.Ch, Title: u.Title, Num: u.Num, HasNum: u.HasNum, Empty: bad[u.Ch], Made: touched(u.Ch)}
		if r.Title == "" {
			r.Title = fmt.Sprintf("Section %d", u.Ch+1)
		}
		if u.Part || split[u.Ch] {
			r.No = "This chapter shares one file with others, so its text can't be replaced as a whole. Select a paragraph while you read and choose Edit instead."
		}
		v.List = append(v.List, r)
	}
	runs, next, ok := epub.Missing(units, func(u epub.Unit) bool { return !bad[u.Ch] })
	if v.Numbered = ok; ok {
		v.Next = next
		if runs != nil {
			v.Missing = runs
		}
	}
	return v
}

func (s *Server) pasteList(id string, at int) (any, error) {
	b, err := s.whole(id)
	if err != nil {
		return nil, err
	}
	defer b.Close()
	v := s.pasteView(id, b)
	v.At, v.Shift = at, s.shiftOf(id)
	return v, nil
}

// pasted cleans what the person sees in the box once more and checks it.
func pasted(markup string) (string, error) {
	title, body := web.Paste(markup, "")
	if title != "" { // it was left in the text on purpose
		body = "<p>" + epub.Escape(title) + "</p>\n" + body
	}
	if len([]rune(epub.Squash(epub.PlainText("<p>"+body+"</p>")))) < 2 {
		return "", errors.New("paste the text of the chapter first")
	}
	return body, nil
}

type pasteReq struct {
	Book  string   `json:"b"`
	Num   *float64 `json:"num"`
	Title string   `json:"title"`
	HTML  string   `json:"html"`
	After *int     `json:"after"` // for a chapter without a number: the file it follows
	Ch    int      `json:"ch"`    // for a replacement
	Force bool     `json:"force"` // also when notes or changes in it are lost
}

func (s *Server) pasteAdd(v pasteReq) (any, error) {
	body, err := pasted(v.HTML)
	if err != nil {
		return nil, err
	}
	title := epub.Squash(v.Title)
	if v.Num == nil && title == "" {
		return nil, errors.New("give the chapter a number or a title")
	}
	if v.Num != nil {
		if *v.Num < 0 || *v.Num > 100000 {
			return nil, errors.New("that is not a chapter number")
		}
		if _, n, ok := epub.ChapterNumber(title); title == "" {
			title = name(*v.Num)
		} else if !ok || !epub.HasChapterWord(title) && n != *v.Num {
			title = name(*v.Num) + ": " + title
		} else if n != *v.Num {
			return nil, fmt.Errorf("the title says chapter %s, but the number is %s. Change one of them", num(n), num(*v.Num))
		}
	}
	if err := s.free(v.Book); err != nil {
		return nil, err
	}
	old, err := s.whole(v.Book)
	if err != nil {
		return nil, err
	}
	defer old.Close()
	view := s.pasteView(v.Book, old)
	a := web.Part{HTML: body}.Insert(0, title)
	a.After = len(old.Spine) - 1
	if v.Num != nil && view.Numbered {
		ok := false
		for _, r := range view.List {
			if r.HasNum && r.Num == *v.Num {
				if r.Empty && r.No == "" {
					a.Rename = true
					return s.pasteSwap(old, r.Ch, a)
				}
				return nil, fmt.Errorf("the novel already has chapter %s. To give it other text, choose Replace a chapter", num(*v.Num))
			}
		}
		to := 0
		if to, _, ok = epub.Where(view.units, name(*v.Num)); ok && to < len(old.Spine)-1 {
			a.After = to
		}
		// It follows all files of the chapter before it.
		if k := slices.IndexFunc(view.List, func(r pasteRow) bool { return r.Ch > a.After }); k >= 0 && a.After >= 0 {
			a.After = view.List[k].Ch - 1
		}
	} else if v.After != nil {
		if a.After = *v.After; a.After < -1 || a.After >= len(old.Spine) {
			return nil, errors.New("that chapter does not exist")
		}
	}
	info := s.webInfo(v.Book)
	g, err := s.grow(old, []epub.Insert{a}, nil, 1)
	if err != nil {
		return nil, err
	}
	if err := s.byHand(v.Book, info, g); err != nil {
		return nil, err
	}
	return s.pasteList(v.Book, g.Added[0])
}

func name(n float64) string { return "Chapter " + num(n) }

func (s *Server) pasteSwap(old *epub.Book, ch int, a epub.Insert) (any, error) {
	id := old.ID
	info := s.webInfo(id)
	g, err := s.grow(old, nil, map[int]epub.Insert{ch: a}, 0)
	if err != nil {
		return nil, err
	}
	if info != nil {
		for k := range info.Chapters {
			if at := info.Chapters[k].At - 1; at == ch || !info.Grown && k == ch {
				info.Chapters = slices.Clone(info.Chapters)
				info.Chapters[k].Bad = false
			}
		}
	}
	if err := s.byHand(id, info, g); err != nil {
		return nil, err
	}
	if err := s.St.Replaced(id, ch, a.Title); err != nil {
		return nil, err
	}
	s.mu.Lock()
	if b := s.open[id]; b != nil { // opened again before the new title was there
		delete(s.open, id)
		b.Close()
	}
	s.mu.Unlock()
	return s.pasteList(id, ch)
}

func (s *Server) pasteReplace(v pasteReq) (any, error) {
	body, err := pasted(v.HTML)
	if err != nil {
		return nil, err
	}
	if err := s.free(v.Book); err != nil {
		return nil, err
	}
	old, err := s.whole(v.Book)
	if err != nil {
		return nil, err
	}
	defer old.Close()
	view := s.pasteView(v.Book, old)
	k := slices.IndexFunc(view.List, func(r pasteRow) bool { return r.Ch == v.Ch })
	if k < 0 {
		return nil, errors.New("that chapter does not exist")
	}
	r := view.List[k]
	if r.No != "" {
		return nil, errors.New(r.No)
	}
	if r.Made && !v.Force {
		return nil, errors.New("you made notes or changes in this chapter. Confirm that it can be replaced")
	}
	title := epub.Squash(v.Title)
	if title == "" {
		title = r.Title
	}
	a := web.Part{HTML: body}.Insert(0, title)
	a.Rename = title != r.Title
	return s.pasteSwap(old, v.Ch, a)
}

// byHand notes that chapters are added to this book from now on, and that it is
// not built anew from its website.
func (s *Server) byHand(id string, info *web.Info, g epub.Grown) error {
	if info == nil {
		return nil
	}
	info.Chapters = slices.Clone(info.Chapters)
	for k := range info.Chapters {
		if !info.Grown {
			info.Chapters[k].At = k + 1
		}
	}
	info.Grown, info.Going, info.New, info.Wait = true, false, false, nil
	shiftInfo(info, g.Index)
	return s.setWeb(id, info)
}

func (s *Server) pasteRoutes() {
	s.get("/api/chapters", func(r *http.Request) (any, error) { return s.pasteList(r.URL.Query().Get("b"), -1) })
	post(s, "/api/chapters/read", func(v struct {
		HTML string `json:"html"`
		Text string `json:"text"`
	}) (any, error) {
		title, body := web.Paste(v.HTML, v.Text)
		if strings.TrimSpace(body) == "" && title == "" {
			return nil, errors.New("there was no text to paste")
		}
		_, n, ok := epub.ChapterNumber(title)
		return map[string]any{"title": title, "num": n, "hasNum": ok && title != "", "html": body}, nil
	})
	post(s, "/api/chapters/add", s.pasteAdd)
	post(s, "/api/chapters/replace", s.pasteReplace)
}
