package server

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"tezreader/epub"
	"tezreader/store"
)

const libraryName = "Tez Reader Library"

// openLibrary finds the library folder. If the chosen one is gone, for example
// on an unplugged drive, the app still starts and says so.
func (s *Server) openLibrary(lib string) error {
	root := s.set.Library
	if root == "" { // the first start, or the first one since the library folder was added
		if err := store.Migrate(s.dir, lib); err != nil {
			return errors.New("your novels could not be moved to " + lib + ": " + err.Error())
		}
		root = lib
	} else if !store.IsLibrary(root) {
		if _, err := os.Stat(root); err != nil {
			s.lost = root
			root = lib
		}
	}
	st, err := store.Open(root)
	if err != nil {
		return err
	}
	s.St = st
	if s.lost != "" {
		return nil // the choice is kept, so it works again when the drive is back
	}
	return s.setLibrary(root)
}

func (s *Server) setLibrary(root string) error {
	s.setMu.Lock()
	defer s.setMu.Unlock()
	if s.set.Library == root {
		return nil
	}
	s.set.Library = root
	return store.Save(s.setPath(), &s.set)
}

// CopyAll brings novels from the older hidden folder into the library folder.
func (s *Server) CopyAll() {
	s.copies.Go(func() {
		for _, e := range s.St.Uncopied() {
			b, err := epub.Open(e.Path)
			if err != nil {
				continue // it is copied when it is next opened
			}
			if b.ID == e.ID {
				_ = s.St.Keep(b)
			}
			b.Close()
		}
	})
}

func (s *Server) closeBooks() {
	s.mu.Lock()
	for id, b := range s.open {
		b.Close()
		delete(s.open, id)
		delete(s.text, id)
	}
	s.mu.Unlock()
	s.castMu.Lock()
	clear(s.casts)
	s.castMu.Unlock()
}

func (s *Server) libraryRoutes() {
	s.get("/api/folder", func(*http.Request) (any, error) {
		return map[string]string{"path": s.St.Root(), "lost": s.lost}, nil
	})
	// Opens the library folder, or the folder of one novel.
	post(s, "/api/folder/show", func(v ref) (any, error) {
		dir := s.St.Root()
		if v.Book != "" {
			if _, found := s.St.Get(v.Book); !found {
				return nil, errors.New("this book is not in your library")
			}
			dir = s.St.BookDir(v.Book)
		}
		if _, err := os.Stat(dir); err != nil {
			return nil, errors.New("that folder no longer exists: " + dir)
		}
		s.Show(dir)
		return ok{}, nil
	})
	post(s, "/api/folder/pick", func(ok) (any, error) {
		dir, err := s.PickDir()
		if err != nil || dir == "" {
			return nil, err
		}
		if store.IsLibrary(dir) {
			return map[string]any{"path": dir, "found": true}, nil
		}
		if l, err := os.ReadDir(dir); err != nil {
			return nil, err
		} else if len(l) > 0 {
			dir = filepath.Join(dir, libraryName)
		}
		return map[string]any{"path": dir, "found": store.IsLibrary(dir)}, nil
	})
	post(s, "/api/folder/change", func(v struct{ Path string }) (any, error) {
		if j := s.jobStatus(); j != nil && (j.Status == "running" || j.Status == "paused") {
			return nil, errors.New("wait for the AI work to finish first, or stop it")
		}
		if s.webBusy() {
			return nil, errors.New("chapters are still being fetched. Wait until that is done, or stop it")
		}
		s.copies.Wait()
		var err error
		if store.IsLibrary(v.Path) {
			err = s.St.Use(v.Path)
		} else {
			err = s.St.MoveTo(v.Path)
		}
		if err != nil {
			return nil, err
		}
		s.closeBooks()
		s.lost = ""
		return ok{}, s.setLibrary(v.Path)
	})
}
