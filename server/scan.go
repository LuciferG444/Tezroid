package server

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"tezreader/epub"
)

/* The Android app looks through the phone for books. Here each file it found
   gets its title, and the ones that are already in the library are marked. */

type found struct {
	ID     string `json:"id,omitempty"`
	Title  string `json:"title,omitempty"`
	Author string `json:"author,omitempty"`
	Have   bool   `json:"have,omitempty"`
	Err    string `json:"err,omitempty"`    // this file cannot be opened
	Denied bool   `json:"denied,omitempty"` // Android keeps this program out
}

// pdfSizes lists the sizes of the PDFs whose novels are in the library, so
// that only a file of the same size has to be read and compared.
func (s *Server) pdfSizes() map[int64]bool {
	out := map[int64]bool{}
	l, _ := filepath.Glob(filepath.Join(s.St.Root(), "*", "*.pdf"))
	for _, p := range l {
		if st, err := os.Stat(p); err == nil {
			out[st.Size()] = true
		}
	}
	return out
}

func (s *Server) onShelf(id string) bool {
	e, ok := s.St.Get(id)
	return ok && !e.Hidden
}

func (s *Server) peek(p string, pdfs map[int64]bool) (f found) {
	st, err := os.Stat(p)
	if err != nil {
		return found{Err: "This file is gone.", Denied: errors.Is(err, os.ErrPermission)}
	}
	if !strings.EqualFold(filepath.Ext(p), ".epub") {
		if pdfs[st.Size()] {
			f.ID = s.St.FromPDF(p)
			f.Have = f.ID != "" && s.onShelf(f.ID)
		}
		return f
	}
	b, err := epub.Open(p)
	if errors.Is(err, os.ErrPermission) {
		return found{Denied: true}
	}
	var many *epub.Many
	if errors.As(err, &many) {
		return found{}
	}
	if err != nil {
		return found{Err: err.Error()}
	}
	defer b.Close()
	return found{ID: b.ID, Title: b.Title, Author: b.Author, Have: s.onShelf(b.ID)}
}

func (s *Server) scanRoutes() {
	post(s, "/api/peek", func(v struct{ Paths []string }) (any, error) {
		out, pdfs := make([]found, len(v.Paths)), s.pdfSizes()
		for i, p := range v.Paths {
			out[i] = s.peek(p, pdfs)
		}
		return out, nil
	})
}
