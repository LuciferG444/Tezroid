package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"tezreader/epub"
)

func (s *Store) refinePath(id string) string { return filepath.Join(s.bookDir(id), "refine.json") }

// Refined returns what the reader changed about the book itself.
func (s *Store) Refined(id string) (r epub.Refined) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lib[id] != nil {
		_ = Load(s.refinePath(id), &r)
	}
	return
}

func (s *Store) SetRefined(id string, r epub.Refined) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lib[id] == nil {
		return errors.New("this book is not in your library")
	}
	s.rev++
	if r.Empty() {
		if err := os.Remove(s.refinePath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return Save(s.refinePath(id), r)
}

// Translated reports whether a text is a translation or was made from one.
func Translated(e epub.Edit) bool { return e.Tr || strings.HasPrefix(e.Sig, "translate|") }

// Removed is a translation that was taken out. It can be put back.
type Removed map[int]map[int]epub.Edit

func (s *Store) removedPath(id string) string {
	return filepath.Join(s.bookDir(id), "removed-translation.json")
}

// Drop takes out the edits that match and keeps them aside.
func (s *Store) Drop(id string, chs []int, match func(ch, block int, e epub.Edit) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out, left := Removed{}, map[int]map[int]epub.Edit{}
	for _, ch := range chs {
		keep, gone := map[int]epub.Edit{}, map[int]epub.Edit{}
		for k, e := range s.chapterEdits(id, ch) {
			if match(ch, k, e) {
				gone[k] = e
			} else {
				keep[k] = e
			}
		}
		if len(gone) > 0 {
			out[ch], left[ch] = gone, keep
		}
	}
	if len(out) == 0 {
		return nil
	}
	if err := Save(s.removedPath(id), out); err != nil {
		return err
	}
	for ch, keep := range left {
		if err := s.putChapter(id, ch, keep); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) putChapter(id string, ch int, e map[int]epub.Edit) error {
	s.rev++
	if len(e) == 0 {
		if err := os.Remove(s.editPath(id, ch)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		delete(s.has(id), ch)
		return nil
	}
	if err := Save(s.editPath(id, ch), e); err != nil {
		return err
	}
	s.has(id)[ch] = e
	return nil
}

// HasDropped reports whether a removed translation can be put back.
func (s *Store) HasDropped(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := os.Stat(s.removedPath(id))
	return err == nil
}

// Undrop puts it back where no newer text is.
func (s *Store) Undrop(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var r Removed
	if err := Load(s.removedPath(id), &r); err != nil {
		return err
	}
	for ch, set := range r {
		next := map[int]epub.Edit{}
		for k, e := range set {
			next[k] = e
		}
		for k, e := range s.chapterEdits(id, ch) {
			next[k] = e
		}
		if err := s.putChapter(id, ch, next); err != nil {
			return err
		}
	}
	return os.Remove(s.removedPath(id))
}
