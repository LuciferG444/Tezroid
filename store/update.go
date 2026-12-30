package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"tezreader/epub"
)

// Everything the reader made for a novel is kept by chapter number. When chapters
// are added before others, all of it moves along.

const beforeDir = "before-update"

// Shift says where the chapters of a novel have gone.
type Shift struct {
	Index    []int      // new place of each old chapter, or -1 when it is gone
	Chapters int        // how many there are now
	TOC      []epub.TOC // lines for the added ones
}

func (h Shift) At(ch int) int {
	if ch < 0 || ch >= len(h.Index) {
		return -1
	}
	return h.Index[ch]
}

// Same reports whether every old chapter is where it was.
func (h Shift) Same() bool {
	for i, x := range h.Index {
		if i != x {
			return false
		}
	}
	return true
}

// Before is what is needed to take an update back.
type Before struct {
	Chapters int   `json:"chapters"`
	Index    []int `json:"index"`
	Swapped  []int `json:"swapped,omitempty"` // old chapters whose text was replaced
	Added    int   `json:"added"`
	Time     int64 `json:"time"`
}

func (s *Store) beforePath(id, name string) string {
	return filepath.Join(s.bookDir(id), beforeDir, name)
}

// BeforeDir holds the old book and its link.
func (s *Store) BeforeDir(id string) string { return s.beforeDirOf(id) }

func (s *Store) beforeDirOf(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.beforePath(id, "")
}

// Before returns what is known of the last update from a file, or nil.
func (s *Store) Before(id string) *Before {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.before(id)
}

func (s *Store) before(id string) *Before {
	b := &Before{}
	if Load(s.beforePath(id, "update.json"), b) != nil || b.Chapters == 0 || !exists(s.beforePath(id, "book.epub")) {
		return nil
	}
	return b
}

// Forget removes the version from before an update.
func (s *Store) Forget(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forget(id)
}

func (s *Store) forget(id string) {
	if d := filepath.Join(s.bookDir(id), beforeDir); s.lib[id] != nil && exists(d) {
		_ = os.RemoveAll(d)
	}
}

// Update puts file in the place of a novel's book and moves everything that
// belongs to its chapters. With undo set, the old book is kept, and so are the
// files named in also.
func (s *Store) Update(id, file string, h Shift, undo *Before, also []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.lib[id]
	if e == nil {
		return errors.New("this book is not in your library")
	}
	dst := s.copyPath(e)
	if dst == "" || !exists(dst) {
		return errors.New("the novel's file is no longer in the library folder")
	}
	s.forget(id)
	if undo != nil {
		if err := os.MkdirAll(s.beforePath(id, ""), 0o700); err != nil {
			return err
		}
		if err := copyFile(dst, s.beforePath(id, "book.epub")); err != nil {
			s.forget(id)
			return err
		}
		for _, n := range also {
			if p := filepath.Join(s.bookDir(id), n); exists(p) {
				if err := copyFile(p, s.beforePath(id, n)); err != nil {
					s.forget(id)
					return err
				}
			}
		}
		if err := Save(s.beforePath(id, "update.json"), undo); err != nil {
			s.forget(id)
			return err
		}
	}
	if err := rename(file, dst); err != nil {
		s.forget(id)
		return err
	}
	return s.shift(id, h)
}

// Undo puts the old book back. What was made in the added chapters goes.
func (s *Store) Undo(id string) (Shift, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.before(id)
	e := s.lib[id]
	if e == nil || b == nil {
		return Shift{}, errors.New("there is no version from before an update")
	}
	h := Shift{Index: make([]int, e.Chapters), Chapters: b.Chapters}
	for i := range h.Index {
		h.Index[i] = -1
	}
	for old, now := range b.Index {
		if now >= 0 && now < len(h.Index) && !slices.Contains(b.Swapped, old) {
			h.Index[now] = old
		}
	}
	// The reader's place: the last old chapter up to it.
	if p := &e.Progress; h.At(p.Ch) < 0 {
		k := p.Ch
		for k > 0 && !slices.Contains(b.Index, k) {
			k--
		}
		if to := slices.Index(b.Index, k); to >= 0 {
			p.Ch, p.Block = to, 0
			p.Frac = float64(to) / float64(max(b.Chapters, 1))
		} else {
			*p = Progress{}
		}
	} else {
		moveProgress(p, h, e.Chapters)
	}
	at := e.Progress
	if err := rename(s.beforePath(id, "book.epub"), s.copyPath(e)); err != nil {
		return Shift{}, err
	}
	err := s.shift(id, h)
	e.Progress = at
	return h, errors.Join(err, s.saveLib())
}

func moveProgress(p *Progress, h Shift, was int) {
	if *p == (Progress{}) {
		return // not started: it starts at the new first chapter
	}
	in := min(max(p.Frac*float64(was)-float64(p.Ch), 0), 1)
	if to := h.At(p.Ch); to >= 0 {
		p.Ch = to
		p.Frac = min((float64(to)+in)/float64(max(h.Chapters, 1)), 1)
	}
}

// shift moves edits, notes and the rest to the new chapter numbers.
func (s *Store) shift(id string, h Shift) error {
	e := s.lib[id]
	var errs []error
	keep := func(err error) { errs = append(errs, err) }
	dir := s.bookDir(id)
	if !h.Same() {
		// Edits.
		from, to := filepath.Join(dir, "edits"), filepath.Join(dir, "edits.new")
		if fs, err := os.ReadDir(from); err == nil && len(fs) > 0 {
			keep(os.MkdirAll(to, 0o700))
			for _, f := range fs {
				ch, err := strconv.Atoi(strings.TrimSuffix(f.Name(), ".json"))
				if err != nil {
					continue
				}
				if n := h.At(ch); n >= 0 {
					keep(rename(filepath.Join(from, f.Name()), filepath.Join(to, strconv.Itoa(n)+".json")))
				}
			}
			keep(os.RemoveAll(from))
			keep(rename(to, from))
		}
		// A translation that was taken out.
		if p := s.removedPath(id); exists(p) {
			var r Removed
			keep(Load(p, &r))
			next := Removed{}
			for ch, set := range r {
				if n := h.At(ch); n >= 0 {
					next[n] = set
				}
			}
			keep(Save(p, next))
		}
		// Bookmarks and notes.
		if p := filepath.Join(dir, "marks.json"); exists(p) {
			var l []Mark
			keep(Load(p, &l))
			next := []Mark{}
			for _, m := range l {
				if m.Ch = h.At(m.Ch); m.Ch >= 0 {
					next = append(next, m)
				}
			}
			keep(Save(p, next))
		}
		// Who speaks.
		if v, err := s.loadVoices(id); err == nil && len(v.Lines) > 0 {
			next := map[string]string{}
			for k, who := range v.Lines {
				ch, block, _ := strings.Cut(k, ":")
				if c, err := strconv.Atoi(ch); err == nil && h.At(c) >= 0 {
					next[strconv.Itoa(h.At(c))+":"+block] = who
				}
			}
			v.Lines = next
			keep(Save(s.voicePath(id), v))
		}
	}
	// A list of chapters that the reader made needs the new ones as well.
	var r epub.Refined
	if Load(s.refinePath(id), &r) == nil && len(r.TOC) > 0 {
		next := []epub.TOC{}
		for _, t := range r.TOC {
			if t.Ch = h.At(t.Ch); t.Ch >= 0 {
				next = append(next, t)
			}
		}
		for _, t := range h.TOC {
			k := slices.IndexFunc(next, func(o epub.TOC) bool { return o.Ch > t.Ch })
			if k < 0 {
				k = len(next)
			}
			next = slices.Insert(next, k, t)
		}
		r.TOC = next
		keep(Save(s.refinePath(id), r))
	}
	moveProgress(&e.Progress, h, e.Chapters)
	e.Chapters = h.Chapters
	delete(s.edits, id)
	delete(s.marks, id)
	s.rev++
	keep(s.saveLib())
	return errors.Join(errs...)
}

// Touched reports whether the reader made anything in a chapter that needs its
// text to stay as it is.
func (s *Store) Touched(id string) func(ch int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	hit := map[int]bool{}
	for ch := range s.has(id) {
		hit[ch] = true
	}
	for _, m := range s.loadMarks(id) {
		hit[m.Ch] = hit[m.Ch] || m.Block >= 0
	}
	if v, err := s.loadVoices(id); err == nil {
		for k := range v.Lines {
			ch, _, _ := strings.Cut(k, ":")
			if c, err := strconv.Atoi(ch); err == nil {
				hit[c] = true
			}
		}
	}
	if r := (Removed{}); Load(s.removedPath(id), &r) == nil {
		for ch := range r {
			hit[ch] = true
		}
	}
	return func(ch int) bool { return hit[ch] }
}

func NewBefore(chapters int, index, swapped []int, added int) *Before {
	return &Before{chapters, index, swapped, added, time.Now().UnixMilli()}
}

// Replaced clears what belonged to the old text of a chapter. Notes stay, as
// notes on the whole chapter.
func (s *Store) Replaced(id string, ch int, title string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lib[id] == nil {
		return errors.New("this book is not in your library")
	}
	var errs []error
	keep := func(err error) { errs = append(errs, err) }
	keep(s.putChapter(id, ch, nil))
	if p := s.removedPath(id); exists(p) {
		var r Removed
		keep(Load(p, &r))
		if _, have := r[ch]; have {
			if delete(r, ch); len(r) == 0 {
				keep(os.Remove(p))
			} else {
				keep(Save(p, r))
			}
		}
	}
	if p := filepath.Join(s.bookDir(id), "marks.json"); exists(p) {
		var l []Mark
		keep(Load(p, &l))
		for i := range l {
			if m := &l[i]; m.Ch == ch && m.Block >= 0 {
				if m.Block, m.At = 0, 0; m.Note != "" {
					m.Block = -1
				}
			}
		}
		keep(Save(p, l))
		delete(s.marks, id)
	}
	if v, err := s.loadVoices(id); err == nil && len(v.Lines) > 0 {
		for k := range v.Lines {
			if strings.HasPrefix(k, strconv.Itoa(ch)+":") {
				delete(v.Lines, k)
			}
		}
		keep(Save(s.voicePath(id), v))
	}
	var r epub.Refined
	if Load(s.refinePath(id), &r) == nil {
		for i := range r.TOC {
			if r.TOC[i].Ch == ch {
				r.TOC[i].Title = title
			}
		}
		if !r.Empty() {
			keep(Save(s.refinePath(id), r))
		}
	}
	s.rev++
	return errors.Join(errs...)
}
