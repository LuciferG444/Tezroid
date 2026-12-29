package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"tezreader/ai"
	"tezreader/epub"
	"tezreader/rules"
)

type jobReq struct {
	Book     string  `json:"b"`
	Chapters []int   `json:"chapters"`
	Blocks   []int   `json:"blocks"` // only with a single chapter
	Task     ai.Task `json:"task"`
	Redo     bool    `json:"redo"`
}

type jobState struct {
	ID       int64  `json:"id"`
	Book     string `json:"book"`
	Status   string `json:"status"` // running, paused, done, cancelled
	Mode     string `json:"mode"`
	Total    int    `json:"total"` // chapters
	Done     int    `json:"done"`
	Skipped  int    `json:"skipped"` // paragraphs the AI did not return
	Error    string `json:"error"`
	Tool     string `json:"tool"`
	Started  int64  `json:"started"`
	Changed  []int  `json:"changed"` // chapters touched so far
	Sections int    `json:"sections"`
}

type job struct {
	mu     sync.Mutex
	req    jobReq
	st     jobState
	cancel context.CancelFunc
	left   []int
	wg     *sync.WaitGroup // of the latest run
}

const groupSize = 9000

func sig(t ai.Task) string { return t.Mode + "|" + t.Lang + "|" + t.Extra }

func (s *Server) startJob(r jobReq) error {
	b, err := s.book(r.Book)
	if err != nil {
		return err
	}
	if len(r.Chapters) == 0 {
		return errors.New("choose at least one chapter")
	}
	if len(r.Blocks) > 0 && len(r.Chapters) != 1 {
		return errors.New("a selection must be inside one chapter")
	}
	for _, c := range r.Chapters {
		if c < 0 || c >= len(b.Spine) {
			return errors.New("that chapter does not exist")
		}
	}
	if r.Task.Mode == "translate" && r.Task.Lang == "" {
		return errors.New("choose a language to translate into")
	}
	if r.Task.Mode == "custom" && r.Task.Extra == "" {
		return errors.New("write what the AI should change")
	}
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	if s.job != nil {
		s.job.mu.Lock()
		busy := s.job.st.Status == "running" || s.job.st.Status == "paused"
		s.job.mu.Unlock()
		if busy {
			return errors.New("another AI task is still open. Cancel it or let it finish first")
		}
	}
	j := &job{req: r, left: append([]int{}, r.Chapters...)}
	j.st = jobState{ID: time.Now().UnixMilli(), Book: r.Book, Mode: r.Task.Mode, Total: len(r.Chapters), Changed: []int{}}
	s.job = j
	s.run(j)
	return nil
}

// run starts or resumes a job. Every finished part is already on disk, so
// stopping at any moment loses at most the parts in flight.
func (s *Server) run(j *job) {
	cfg, workers := s.aiConfig("")
	ctx, cancel := context.WithCancel(context.Background())
	j.mu.Lock()
	j.st.Status, j.st.Error, j.st.Tool, j.st.Started = "running", "", cfg.Provider, time.Now().UnixMilli()
	// A group of its own: the end of the last run may still be waiting on the old one.
	wg := &sync.WaitGroup{}
	j.cancel, j.wg = cancel, wg
	j.mu.Unlock()
	queue := make(chan int)
	var failOnce sync.Once
	fail := func(err error) {
		failOnce.Do(func() {
			j.mu.Lock()
			if j.st.Status == "running" {
				j.st.Status, j.st.Error = "paused", err.Error()
			}
			j.mu.Unlock()
			cancel()
		})
	}
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ch := range queue {
				if err := s.doChapter(ctx, j, cfg, ch); err != nil {
					if ctx.Err() == nil {
						fail(err)
					}
					continue
				}
				j.mu.Lock()
				for i, c := range j.left {
					if c == ch {
						j.left = append(j.left[:i:i], j.left[i+1:]...)
						break
					}
				}
				j.st.Done++
				j.mu.Unlock()
			}
		}()
	}
	j.mu.Lock()
	todo := append([]int{}, j.left...)
	j.mu.Unlock()
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(queue)
		for _, ch := range todo {
			select {
			case queue <- ch:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		wg.Wait()
		cancel()
		j.mu.Lock()
		if j.st.Status == "running" && len(j.left) == 0 {
			j.st.Status = "done"
		}
		j.mu.Unlock()
	}()
}

// source returns the paragraphs a task should send for one chapter.
func (s *Server) source(b *epub.Book, r jobReq, ch int) ([]ai.Para, error) {
	orig, err := b.Paragraphs(ch)
	if err != nil {
		return nil, err
	}
	edits := s.St.Edits(r.Book, ch)
	m := rules.New(s.St.Rules(r.Book))
	pick := map[int]bool{}
	for _, i := range r.Blocks {
		pick[i] = true
	}
	var out []ai.Para
	for i, t := range orig {
		if len(pick) > 0 && !pick[i] {
			continue
		}
		if m.Wipes(t) {
			continue
		}
		mm := m
		if e, ok := edits[i]; ok {
			if !r.Redo && (e.Src == "manual" || e.Sig == sig(r.Task)) {
				continue
			}
			// Translating starts from the author's text; the other tasks improve
			// what is on screen now.
			if r.Task.Mode != "translate" || e.Src == "manual" {
				t, mm = e.Text, m.Since(e.At)
			}
		}
		t, _ = mm.Apply(t)
		if strings.TrimSpace(epub.Plain(t)) != "" {
			out = append(out, ai.Para{N: i, Text: t})
		}
	}
	return out, nil
}

func (s *Server) names(book string, ps []ai.Para) map[string]string {
	all := s.St.Names(book)
	text := ""
	for _, p := range ps {
		text += p.Text + "\n"
	}
	out := map[string]string{}
	for k, v := range all {
		if containsFold(text, k) {
			out[k] = v
		}
	}
	return out
}

func (s *Server) store(r jobReq, ch int, names map[string]string, texts map[int]string) error {
	if r.Task.Mode == "translate" && len(names) > 0 {
		if err := s.St.AddNames(r.Book, names); err != nil {
			return err
		}
	}
	if len(texts) == 0 {
		return nil
	}
	set := map[int]epub.Edit{}
	now := time.Now().UnixMilli()
	for n, t := range texts {
		set[n] = epub.Edit{Text: t, Src: "ai", Sig: sig(r.Task), At: now}
	}
	return s.St.PutEdits(r.Book, ch, set)
}

func (s *Server) doChapter(ctx context.Context, j *job, cfg ai.Config, ch int) error {
	b, err := s.book(j.req.Book)
	if err != nil {
		return err
	}
	ps, err := s.source(b, j.req, ch)
	if err != nil {
		return fmt.Errorf("chapter %d: %w", ch+1, err)
	}
	for _, g := range ai.Group(ps, groupSize) {
		todo := g
		for try := 0; len(todo) > 0 && try < 3; try++ {
			if try > 0 {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Duration(try) * 2 * time.Second):
				}
			}
			names := s.names(j.req.Book, todo)
			sys, user := ai.Build(j.req.Task, b.Title, names, todo)
			reply, e := s.Complete(ctx, cfg, sys, user)
			if e != nil {
				var f ai.Fatal
				if ctx.Err() != nil || errors.As(e, &f) || try == 2 {
					return e
				}
				continue
			}
			texts, found := ai.Parse(reply, todo)
			if err := s.store(j.req, ch, found, texts); err != nil {
				return err
			}
			if len(texts) > 0 {
				j.mu.Lock()
				if n := len(j.st.Changed); n == 0 || j.st.Changed[n-1] != ch {
					j.st.Changed = append(j.st.Changed, ch)
				}
				j.st.Sections++
				j.mu.Unlock()
			}
			var miss []ai.Para
			for _, p := range todo {
				if _, ok := texts[p.N]; !ok {
					miss = append(miss, p)
				}
			}
			if len(miss) == len(todo) && try == 2 {
				return fmt.Errorf("the AI's reply for chapter %d did not contain the paragraphs that were asked for. Try another model", ch+1)
			}
			todo = miss
		}
		if len(todo) > 0 {
			j.mu.Lock()
			j.st.Skipped += len(todo)
			j.mu.Unlock()
		}
	}
	return nil
}

func (s *Server) jobStatus() *jobState {
	s.jobMu.Lock()
	j := s.job
	s.jobMu.Unlock()
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	st := j.st
	st.Changed = append([]int{}, st.Changed...)
	return &st
}

func (s *Server) controlJob(act string) error {
	s.jobMu.Lock()
	defer s.jobMu.Unlock()
	j := s.job
	if j == nil {
		return errors.New("no AI task is running")
	}
	j.mu.Lock()
	st := j.st.Status
	switch {
	case act == "pause" && st == "running":
		j.st.Status = "paused"
		j.cancel()
	case act == "cancel" && (st == "running" || st == "paused"):
		j.st.Status = "cancelled"
		j.cancel()
	case act == "resume" && st == "paused":
		wg := j.wg
		j.mu.Unlock()
		wg.Wait() // parts still stopping
		s.run(j)
		return nil
	}
	j.mu.Unlock()
	return nil
}

// Stop ends any running AI process when the window closes. Finished parts are
// already saved.
func (s *Server) Stop() {
	s.Voice.Stop()
	s.stopDrawing()
	s.stopEdit()
	s.stopWeb()
	defer s.copies.Wait()
	_ = s.controlJob("cancel")
	s.jobMu.Lock()
	j := s.job
	s.jobMu.Unlock()
	if j != nil {
		j.mu.Lock()
		wg := j.wg
		j.mu.Unlock()
		wg.Wait()
	}
}
