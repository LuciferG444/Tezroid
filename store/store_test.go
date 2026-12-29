package store

import (
	"testing"

	"tezreader/rules"
)

const id = "0123456789abcdef"

func apply(s *Store, book, in string) string {
	out, _ := rules.New(s.Rules(book)).Apply(in)
	return out
}

func put(t *testing.T, s *Store, find, rep string, global bool) {
	t.Helper()
	if err := s.PutRule(id, rules.Rule{Find: find, Replace: rep, Whole: true, Case: true, Global: global}); err != nil {
		t.Fatal(err)
	}
}

func TestRulesFollowWhatTheReaderSees(t *testing.T) {
	s, _ := Open(t.TempDir())
	put(t, s, "Yen", "Yan", false)
	put(t, s, "Yan", "Yann", false)
	if g := apply(s, id, "Yen Yan"); g != "Yann Yann" {
		t.Fatal(g)
	}
	put(t, s, "Yann", "Yen", false) // back to the start
	if g := apply(s, id, "Yen Yan"); g != "Yen Yen" {
		t.Fatal(g, s.Rules(id))
	}
}

func TestNovelOnlyChangeLeavesGlobalAlone(t *testing.T) {
	s, _ := Open(t.TempDir())
	put(t, s, "Yen", "Yan", true)
	put(t, s, "Yan", "Rock", false)
	if g := apply(s, id, "Yen Yan"); g != "Rock Rock" {
		t.Fatal(g)
	}
	if g := apply(s, "fedcba9876543210", "Yen Yan"); g != "Yan Yan" {
		t.Fatal(g)
	}
	s2, _ := Open(s.Dir)
	if g := apply(s2, id, "Yen Yan"); g != "Rock Rock" {
		t.Fatal("after restart:", g)
	}
}
