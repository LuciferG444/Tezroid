package store

import (
	"strings"
	"testing"

	"tezreader/epub"
)

func TestShelf(t *testing.T) {
	s, _ := Open(t.TempDir())
	b := &epub.Book{ID: id, Title: "N", Spine: make([]epub.Item, 9)}
	s.Touch(b, false)
	s.SetProgress(id, Progress{Ch: 4, Frac: .5})
	st, r, n, c := "hold", 9, " good ", []string{"Xianxia", "xianxia ", "Best"}
	if err := s.SetDetails(id, Details{&st, &r, &n, &c}); err != nil {
		t.Fatal(err)
	}
	bad := "x"
	if s.SetDetails(id, Details{Status: &bad}) == nil {
		t.Fatal("unknown status accepted")
	}
	s.PutMark(id, Mark{Ch: 3, Block: 1, Quote: "b"})
	s.PutMark(id, Mark{Ch: 1, Block: 7, Quote: "a", Note: "why?"})
	if err := s.ChangeCollection("Xianxia", "Cultivation"); err != nil {
		t.Fatal(err)
	}
	if s.ChangeCollection("", "BEST") == nil || s.ChangeCollection("Best", "cultivation") == nil {
		t.Fatal("duplicate collection accepted")
	}
	s.ChangeCollection("Best", "")
	s.Remove(id)
	if len(s.Library()) != 0 {
		t.Fatal("still listed")
	}
	s, _ = Open(s.Dir) // restart, then the same file is opened again
	e, _ := s.Touch(b, false)
	if len(s.Library()) != 1 || e.Status != "hold" || e.Rating != 5 || e.Note != "good" || strings.Join(e.Collections, ",") != "Cultivation" || e.Progress.Ch != 4 {
		t.Fatalf("%+v", e)
	}
	m := s.Marks(id)
	if len(m) != 2 || m[0].Note != "why?" || strings.Join(s.Collections(), ",") != "Cultivation" {
		t.Fatal(m, s.Collections())
	}
	m[0].Note = "ok"
	s.PutMark(id, m[0])
	s.DeleteMark(id, m[1].ID)
	if m = s.Marks(id); len(m) != 1 || m[0].Note != "ok" || m[0].Created == 0 {
		t.Fatal(m)
	}
}
