package store

import (
	"errors"
	"os"
	"path/filepath"

	"tezreader/epub"
)

// Replace puts a longer version of a novel in the place of its file. Chapters
// are only ever added at the end, so progress, edits and notes still fit.
func (s *Store) Replace(id string, data []byte, titles []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.lib[id]
	if e == nil {
		return errors.New("this book is not in your library")
	}
	if e.File == "" {
		e.File = FileName(e.Title) + ".epub"
	}
	dst := filepath.Join(s.bookDir(id), e.File)
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := rename(tmp, dst); err != nil {
		return err
	}
	if was := e.Chapters; was < len(titles) {
		s.forget(id)
		if was > 0 {
			e.Progress.Frac = e.Progress.Frac * float64(was) / float64(len(titles))
		}
		// A list of chapters that the reader made needs the new ones as well.
		var r epub.Refined
		if Load(s.refinePath(id), &r) == nil && len(r.TOC) > 0 {
			for i := was; i < len(titles); i++ {
				r.TOC = append(r.TOC, epub.TOC{Title: titles[i], Ch: i})
			}
			if err := Save(s.refinePath(id), r); err != nil {
				return err
			}
		}
		e.Chapters = len(titles)
	}
	s.rev++
	return s.saveLib()
}
