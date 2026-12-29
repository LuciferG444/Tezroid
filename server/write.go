package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"tezreader/ai"
	"tezreader/art"
	"tezreader/store"
	"tezreader/write"
)

// suggestion is a changed paragraph the writer has not decided on yet.
type suggestion struct {
	Old string `json:"old"`
	New string `json:"new"`
}

// review is what the AI editor said about one chapter. It is kept on disk, so
// closing the app loses nothing.
type review struct {
	List     []suggestion `json:"list"`
	Feedback string       `json:"feedback"`
	At       int64        `json:"at"`
}

type editReq struct {
	Novel string   `json:"w"`
	Ch    string   `json:"c"`
	Texts []string `json:"texts"` // paragraphs with simple tags
	Edit  ai.Edit  `json:"edit"`
	Part  int      `json:"part"`
	Reply string   `json:"reply"`
}

type editState struct {
	Novel  string `json:"w"`
	Ch     string `json:"c"`
	Status string `json:"status"` // working, done, failed, cancelled
	Error  string `json:"error"`
	Done   int    `json:"done"`
	Total  int    `json:"total"`
	Found  int    `json:"found"`
}

type editJob struct {
	mu     sync.Mutex
	st     editState
	cancel context.CancelFunc
	end    chan struct{}
}

func (j *editJob) state() editState {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.st
}

func (s *Server) reviewFile(novel, ch string) (string, error) {
	dir, err := s.Desk.Dir(novel)
	if err != nil {
		return "", err
	}
	if !write.ValidID(ch) {
		return "", errors.New("that chapter does not exist")
	}
	return filepath.Join(dir, "suggestions", ch+".json"), nil
}

func (s *Server) review(novel, ch string) (review, error) {
	r := review{}
	p, err := s.reviewFile(novel, ch)
	if err == nil {
		err = store.Load(p, &r)
	}
	if r.List == nil {
		r.List = []suggestion{}
	}
	return r, err
}

func (s *Server) saveReview(novel, ch string, r review) error {
	p, err := s.reviewFile(novel, ch)
	if err != nil {
		return err
	}
	if len(r.List) == 0 && r.Feedback == "" {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return store.Save(p, r)
}

func (v editReq) groups() [][]ai.Para {
	var ps []ai.Para
	for i, t := range v.Texts {
		if t = strings.TrimSpace(t); t != "" {
			ps = append(ps, ai.Para{N: i + 1, Text: t})
		}
	}
	if v.Edit.Mode == "feedback" {
		return ai.Group(ps, 60000)
	}
	return ai.Group(ps, groupSize)
}

func (s *Server) editPrompt(v editReq, ps []ai.Para) (string, string, error) {
	n, err := s.Desk.Get(v.Novel)
	if err != nil {
		return "", "", err
	}
	if v.Edit.Mode == "custom" && strings.TrimSpace(v.Edit.Extra) == "" {
		return "", "", errors.New("write what the AI should do")
	}
	var people []string
	for _, c := range n.Characters {
		l := c.Name
		if c.Alias != "" {
			l += " (also " + c.Alias + ")"
		}
		if c.Role != "" {
			l += ": " + c.Role
		}
		people = append(people, l)
	}
	sys, user := ai.BuildEdit(v.Edit, n.Title, strings.Join(people, "\n"), ps)
	return sys, user, nil
}

var footmark = regexp.MustCompile(`\{\{\d+\}\}`)

// changes turns a reply into suggestions. A footnote mark the AI dropped goes
// back to the end of its paragraph, so accepting never deletes a footnote.
func changes(reply string, ps []ai.Para) []suggestion {
	texts, _ := ai.Parse(reply, ps)
	out := []suggestion{}
	for _, p := range ps {
		t, found := texts[p.N]
		if !found {
			continue
		}
		want := footmark.FindAllString(p.Text, -1)
		for _, m := range footmark.FindAllString(t, -1) {
			if !strings.Contains(p.Text, m) || strings.Count(t, m) > 1 {
				t = strings.Replace(t, m, "", 1)
			}
		}
		for _, m := range want {
			if !strings.Contains(t, m) {
				t += m
			}
		}
		if strings.Join(strings.Fields(t), " ") != strings.Join(strings.Fields(p.Text), " ") {
			out = append(out, suggestion{p.Text, t})
		}
	}
	return out
}

// merge puts new suggestions first and drops older ones for the same words.
func merge(old, add []suggestion) []suggestion {
	seen := map[string]bool{}
	out := []suggestion{}
	for _, l := range [][]suggestion{add, old} {
		for _, x := range l {
			if !seen[x.Old] {
				seen[x.Old] = true
				out = append(out, x)
			}
		}
	}
	return out
}

func (s *Server) addReview(v editReq, add []suggestion, feedback string) error {
	s.reviewMu.Lock()
	defer s.reviewMu.Unlock()
	r, err := s.review(v.Novel, v.Ch)
	if err != nil {
		return err
	}
	r.List, r.At = merge(r.List, add), time.Now().UnixMilli()
	if feedback != "" {
		r.Feedback = strings.TrimSpace(feedback)
	}
	return s.saveReview(v.Novel, v.Ch, r)
}

func (s *Server) startEdit(v editReq) (any, error) {
	s.editMu.Lock()
	defer s.editMu.Unlock()
	if s.edit != nil && s.edit.state().Status == "working" {
		return nil, errors.New("the AI is still working on another request")
	}
	if _, err := s.reviewFile(v.Novel, v.Ch); err != nil {
		return nil, err
	}
	g := v.groups()
	if len(g) == 0 {
		return nil, errors.New("there is no text here yet")
	}
	cfg, _ := s.aiConfig("")
	if cfg.Provider == "" || cfg.Provider == "manual" {
		return nil, errors.New("choose an AI tool first")
	}
	if _, _, err := s.editPrompt(v, g[0]); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &editJob{cancel: cancel, end: make(chan struct{}), st: editState{Novel: v.Novel, Ch: v.Ch, Status: "working", Total: len(g)}}
	s.edit = j
	go func() {
		defer close(j.end)
		defer cancel()
		var err error
		for _, ps := range g {
			var sys, user, reply string
			if sys, user, err = s.editPrompt(v, ps); err != nil {
				break
			}
			if reply, err = s.Complete(ctx, cfg, sys, user); err != nil {
				break
			}
			var add []suggestion
			note := ""
			if v.Edit.Mode == "feedback" {
				note = reply
			} else {
				add = changes(reply, ps)
			}
			if err = s.addReview(v, add, note); err != nil {
				break
			}
			j.mu.Lock()
			j.st.Done++
			j.st.Found += len(add)
			j.mu.Unlock()
		}
		j.mu.Lock()
		defer j.mu.Unlock()
		switch {
		case ctx.Err() != nil:
			j.st.Status = "cancelled"
		case err != nil:
			j.st.Status, j.st.Error = "failed", err.Error()
		default:
			j.st.Status = "done"
		}
	}()
	return j.state(), nil
}

func (s *Server) stopEdit() {
	s.editMu.Lock()
	j := s.edit
	s.editMu.Unlock()
	if j != nil {
		j.cancel()
		<-j.end
	}
}

const nameSystem = `You invent names for a novelist. Answer with the names only, one on each line, each as: name = its meaning or feel in at most eight words.
No numbering, no introduction. Do not use names of famous real people or of well-known fictional characters.`

var bullet = regexp.MustCompile(`^[\s\-*•]*(\d+[.)]\s*)?`)

type nameIdea struct {
	Name string `json:"name"`
	Note string `json:"note"`
}

func (s *Server) nameIdeas(ctx context.Context, novel, about string) ([]nameIdea, error) {
	n, err := s.Desk.Get(novel)
	if err != nil {
		return nil, err
	}
	if about = strings.TrimSpace(about); about == "" {
		return nil, errors.New("describe what the name is for")
	}
	cfg, _ := s.aiConfig("")
	if cfg.Provider == "" || cfg.Provider == "manual" {
		return nil, errors.New("this needs a connected AI tool. The other name lists work without one")
	}
	user := "Wanted: 16 names for: " + about + "\nNovel: " + n.Title + "\n"
	if n.About != "" {
		user += "What it is about: " + n.About + "\n"
	}
	var have []string
	for _, c := range n.Characters {
		have = append(have, c.Name)
	}
	if len(have) > 0 {
		user += "Names already used, so choose ones that look and sound different: " + strings.Join(have, ", ") + "\n"
	}
	reply, err := s.Complete(ctx, cfg, nameSystem, user)
	if err != nil {
		return nil, err
	}
	out := []nameIdea{}
	for _, l := range strings.Split(reply, "\n") {
		a, b, found := strings.Cut(bullet.ReplaceAllString(l, ""), "=")
		a = strings.Trim(strings.TrimSpace(a), "*\"")
		if found && a != "" && len([]rune(a)) <= 60 && len(out) < 30 {
			out = append(out, nameIdea{a, strings.TrimSpace(b)})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("the AI sent no names. Try again")
	}
	return out, nil
}

func (s *Server) exportNovel(id string) (any, error) {
	n, err := s.Desk.Get(id)
	if err != nil {
		return nil, err
	}
	dir, err := s.Desk.Dir(id)
	if err != nil {
		return nil, err
	}
	dst, err := s.PickSave(store.FileName(n.Title)+".epub", dir)
	if err != nil || dst == "" {
		return nil, err
	}
	if !strings.EqualFold(filepath.Ext(dst), ".epub") {
		dst += ".epub"
	}
	a, err := art.Load(dir)
	if err != nil {
		return nil, err
	}
	pics := map[string]write.Pic{}
	for _, p := range a.Pictures {
		if f := art.Path(dir, p.ID); f != "" {
			if _, err := os.Stat(f); err == nil {
				pics[p.ID] = write.Pic{File: f, Caption: p.Caption}
			}
		}
	}
	err = s.Desk.Export(id, dst, func(id string) (write.Pic, bool) { p, found := pics[id]; return p, found })
	return map[string]string{"path": dst}, err
}

type novelRef struct {
	Novel string `json:"w"`
	Ch    string `json:"c"`
	ID    string `json:"id"`
}

func (s *Server) writeRoutes() {
	q := func(r *http.Request, k string) string { return r.URL.Query().Get(k) }
	s.get("/api/w", func(*http.Request) (any, error) { return s.Desk.List(), nil })
	s.get("/api/w/novel", func(r *http.Request) (any, error) { return s.Desk.Get(q(r, "w")) })
	s.get("/api/w/text", func(r *http.Request) (any, error) {
		t, err := s.Desk.Text(q(r, "w"), q(r, "c"))
		return map[string]string{"html": t}, err
	})
	s.get("/api/w/versions", func(r *http.Request) (any, error) { return s.Desk.Versions(q(r, "w"), q(r, "c")) })
	s.get("/api/w/version", func(r *http.Request) (any, error) {
		t, err := s.Desk.Version(q(r, "w"), q(r, "c"), q(r, "id"))
		return map[string]string{"html": t}, err
	})
	s.get("/api/w/find", func(r *http.Request) (any, error) {
		return s.Desk.Find(q(r, "w"), strings.Split(q(r, "q"), ","))
	})
	post(s, "/api/w/new", func(v struct{ Title, Author string }) (any, error) { return s.Desk.Create(v.Title, v.Author) })
	post(s, "/api/w/details", func(v struct {
		novelRef
		write.Details
	}) (any, error) {
		return s.Desk.SetDetails(v.Novel, v.Details)
	})
	post(s, "/api/w/text", func(v struct {
		novelRef
		HTML string `json:"html"`
		Keep bool   `json:"keep"`
	}) (any, error) {
		return s.Desk.SetText(v.Novel, v.Ch, v.HTML, v.Keep)
	})
	post(s, "/api/w/chapter/add", func(v struct {
		novelRef
		After string `json:"after"`
	}) (any, error) {
		n, c, err := s.Desk.AddChapter(v.Novel, v.After)
		return map[string]any{"novel": n, "c": c}, err
	})
	post(s, "/api/w/chapter", func(v struct {
		novelRef
		Title   *string `json:"title"`
		Deleted *bool   `json:"deleted"`
	}) (any, error) {
		return s.Desk.SetChapter(v.Novel, v.Ch, v.Title, v.Deleted)
	})
	post(s, "/api/w/order", func(v struct {
		novelRef
		Order []string `json:"order"`
	}) (any, error) {
		return s.Desk.Order(v.Novel, v.Order)
	})
	post(s, "/api/w/character", func(v struct {
		novelRef
		Character write.Character `json:"character"`
	}) (any, error) {
		before, err := s.Desk.Get(v.Novel)
		if err != nil {
			return nil, err
		}
		n, err := s.Desk.PutCharacter(v.Novel, v.Character)
		if err != nil {
			return nil, err
		}
		// Pictures use the same description.
		dir, err := s.Desk.Dir(v.Novel)
		if err != nil {
			return nil, err
		}
		for _, c := range before.Characters {
			if c.ID == v.Character.ID && c.Name != v.Character.Name {
				if _, err := art.SetLook(dir, c.Name, ""); err != nil {
					return nil, err
				}
			}
		}
		_, err = art.SetLook(dir, v.Character.Name, v.Character.Looks)
		return n, err
	})
	post(s, "/api/w/character/delete", func(v novelRef) (any, error) { return s.Desk.DeleteCharacter(v.Novel, v.ID) })
	post(s, "/api/w/note", func(v struct {
		novelRef
		Note write.Note `json:"note"`
	}) (any, error) {
		return s.Desk.PutNote(v.Novel, v.Note)
	})
	post(s, "/api/w/note/delete", func(v novelRef) (any, error) { return s.Desk.DeleteNote(v.Novel, v.ID) })
	post(s, "/api/w/remove", func(v novelRef) (any, error) { return ok{}, s.Desk.Remove(v.Novel) })
	post(s, "/api/w/show", func(v novelRef) (any, error) {
		dir := s.Desk.Home()
		if v.Novel != "" {
			var err error
			if dir, err = s.Desk.Dir(v.Novel); err != nil {
				return nil, err
			}
		} else if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		s.Show(dir)
		return ok{}, nil
	})
	post(s, "/api/w/export", func(v novelRef) (any, error) { return s.exportNovel(v.Novel) })
	s.handle("POST /api/w/names", func(r *http.Request) (any, error) { return s.nameIdeas(r.Context(), q(r, "w"), q(r, "q")) })

	// The AI editor.
	s.get("/api/w/review", func(r *http.Request) (any, error) { return s.review(q(r, "w"), q(r, "c")) })
	post(s, "/api/w/review", func(v struct {
		novelRef
		Drop     []string `json:"drop"` // the old text of decided suggestions
		Feedback bool     `json:"feedback"`
	}) (any, error) {
		s.reviewMu.Lock()
		defer s.reviewMu.Unlock()
		r, err := s.review(v.Novel, v.Ch)
		if err != nil {
			return nil, err
		}
		gone := map[string]bool{}
		for _, t := range v.Drop {
			gone[t] = true
		}
		next := []suggestion{}
		for _, x := range r.List {
			if !gone[x.Old] {
				next = append(next, x)
			}
		}
		if r.List = next; v.Feedback {
			r.Feedback = ""
		}
		return r, s.saveReview(v.Novel, v.Ch, r)
	})
	s.get("/api/w/edit", func(*http.Request) (any, error) {
		s.editMu.Lock()
		defer s.editMu.Unlock()
		if s.edit == nil {
			return nil, nil
		}
		return s.edit.state(), nil
	})
	post(s, "/api/w/edit", func(v editReq) (any, error) { return s.startEdit(v) })
	post(s, "/api/w/edit/cancel", func(struct{}) (any, error) { s.stopEdit(); return ok{}, nil })
	post(s, "/api/w/edit/prompt", func(v editReq) (any, error) {
		g := v.groups()
		if v.Part < 0 || v.Part >= len(g) {
			return nil, errors.New("there is no text here yet")
		}
		sys, user, err := s.editPrompt(v, g[v.Part])
		return map[string]any{"prompt": sys + "\n\n" + user, "parts": len(g)}, err
	})
	post(s, "/api/w/edit/apply", func(v editReq) (any, error) {
		g := v.groups()
		if v.Part < 0 || v.Part >= len(g) || strings.TrimSpace(v.Reply) == "" {
			return nil, errors.New("paste the AI's whole reply first")
		}
		if v.Edit.Mode == "feedback" {
			return map[string]int{"found": 0}, s.addReview(v, nil, v.Reply)
		}
		add := changes(v.Reply, g[v.Part])
		if len(add) == 0 && !strings.Contains(v.Reply, "[[") && !containsFold(v.Reply, "no changes") {
			return nil, errors.New("no numbered paragraphs like [[12]] were found. Copy the AI's whole reply and paste it here")
		}
		return map[string]int{"found": len(add)}, s.addReview(v, add, "")
	})
}
