package server

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"tezreader/store"
)

/* What only the Android app needs: a backup as one file, and what is going on,
   so that Android lets the work finish while the screen is off. */

// Work describes what runs in the background, for the notification.
type Work struct {
	Text  string `json:"text"` // empty when nothing runs
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

func (s *Server) Work() Work {
	if j := s.jobStatus(); j != nil && j.Status == "running" {
		return Work{"Working on your novel with AI", j.Done, j.Total}
	}
	s.webMu.Lock()
	n := s.web.now
	var w Work
	if n != nil {
		w = Work{n.Title, n.Done, n.Total}
		if n.State == "look" {
			w = Work{"Looking for new chapters: " + n.Title, 0, 0}
		}
	}
	s.webMu.Unlock()
	if n != nil {
		return w
	}
	s.artMu.Lock()
	a := s.art
	s.artMu.Unlock()
	if a != nil && a.state().Status == "drawing" {
		return Work{"Making a picture", 0, 0}
	}
	s.editMu.Lock()
	e := s.edit
	s.editMu.Unlock()
	if e != nil {
		if st := e.state(); st.Status == "working" {
			return Work{"The AI editor is reading your chapter", st.Done, st.Total}
		}
	}
	return Work{}
}

type news struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	N     int    `json:"n"`
}

func (s *Server) quiet() error {
	if j := s.jobStatus(); j != nil && (j.Status == "running" || j.Status == "paused") {
		return errors.New("wait for the AI work to finish first, or stop it")
	}
	if s.webBusy() {
		return errors.New("chapters are still being fetched. Wait until that is done, or stop it")
	}
	return nil
}

// Restore adds the novels of a backup to the library.
func (s *Server) Restore(r io.Reader) (any, error) {
	if err := s.quiet(); err != nil {
		return nil, err
	}
	s.copies.Wait()
	// Beside the library, so that moving a novel's folder is instant.
	tmp, err := os.MkdirTemp(filepath.Dir(s.St.Root()), "restore-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	file := filepath.Join(tmp, "backup.zip")
	f, err := os.Create(file)
	if err != nil {
		return nil, err
	}
	_, err = io.Copy(f, r)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return nil, fmt.Errorf("the backup could not be read: %w", err)
	}
	dir := filepath.Join(tmp, "library")
	if err := store.Unpack(file, dir); err != nil {
		return nil, err
	}
	_ = os.Remove(file)
	s.closeBooks()
	m, err := s.St.Merge(dir)
	if err == nil {
		m.Writing, err = s.Desk.Merge(dir)
	}
	s.webMu.Lock()
	clear(s.web.infos)
	s.web.rev++
	s.webMu.Unlock()
	return m, err
}

// PhoneRoutes adds the requests that the Android side makes.
func (s *Server) PhoneRoutes() {
	s.scanRoutes()
	s.mux.HandleFunc("GET /phone/backup", func(w http.ResponseWriter, r *http.Request) {
		s.copies.Wait()
		w.Header().Set("Content-Type", "application/zip")
		if err := store.Backup(s.St.Root(), w); err != nil {
			panic(http.ErrAbortHandler) // the receiver must not take half a file for a whole one
		}
	})
	s.handle("POST /phone/restore", func(r *http.Request) (any, error) { return s.Restore(r.Body) })
	// Looks for new chapters now, as the app does by itself while it is open.
	s.handle("POST /phone/check", func(*http.Request) (any, error) { s.webAuto(); return ok{}, nil })
	s.get("/phone/state", func(*http.Request) (any, error) {
		l := []news{}
		if s.webMode() != "off" {
			for _, e := range s.St.Library() {
				if i := s.webInfo(e.ID); i != nil {
					n := i.Fresh
					if n == 0 && !i.Going && !i.Paused && i.Err == "" {
						n = len(i.Wait) // it only tells
					}
					if n > 0 {
						l = append(l, news{e.ID, e.Title, n})
					}
				}
			}
		}
		return map[string]any{"work": s.Work(), "news": l}, nil
	})
}
