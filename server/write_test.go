package server

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"tezreader/ai"
	"tezreader/art"
	"tezreader/write"
)

func TestWriting(t *testing.T) {
	c, _ := setup(t, 1, 1)
	defer c.s.Stop()
	var n write.Novel
	must(t, c.call("/api/w/new", M{"title": "Tale"}, &n))
	id, ch := n.ID, n.Chapters[0].ID
	must(t, c.call("/api/w/text", M{"w": id, "c": ch, "html": "<p>He go home.</p><p>Fine.</p>"}, &n))
	if n.Words() != 4 {
		t.Fatal(n.Words())
	}
	reply, fail := "", error(nil)
	var asked string
	c.s.Complete = func(_ context.Context, _ ai.Config, sys, user string) (string, error) {
		asked = sys + user
		return reply, fail
	}
	must(t, c.call("/api/settings", M{"provider": "ollama"}, nil))
	must(t, c.call("/api/w/character", M{"w": id, "character": M{"name": "Lin Feng", "looks": "a scar", "role": "hero"}}, &n))
	run := func(mode string, texts ...string) (st editState, r review) {
		t.Helper()
		must(t, c.call("/api/w/edit", M{"w": id, "c": ch, "texts": texts, "edit": M{"mode": mode}}, nil))
		for range 300 {
			must(t, c.call("/api/w/edit", nil, &st))
			if st.Status != "working" {
				break
			}
			time.Sleep(3 * time.Millisecond)
		}
		must(t, c.call("/api/w/review?w="+id+"&c="+ch, nil, &r))
		return
	}
	// A dropped footnote mark returns, an unchanged paragraph is no suggestion.
	reply = "[[1]] He went home.\n\n[[2]] Fine.\n\n[[9]] Made up."
	st, r := run("fix", "He go{{1}} home.", "Fine.")
	if st.Status != "done" || len(r.List) != 1 || r.List[0].New != "He went home.{{1}}" || !strings.Contains(asked, "Lin Feng: hero") {
		t.Fatalf("%+v %+v", st, r)
	}
	reply = "Good start."
	if _, r = run("feedback", "He go home."); r.Feedback != "Good start." || len(r.List) != 1 {
		t.Fatalf("%+v", r)
	}
	fail = errors.New("offline")
	if st, r = run("fix", "x y"); st.Status != "failed" || st.Error != "offline" || len(r.List) != 1 {
		t.Fatalf("%+v %+v", st, r)
	}
	fail = nil
	must(t, c.call("/api/w/review", M{"w": id, "c": ch, "drop": []string{"He go{{1}} home."}, "feedback": true}, &r))
	p, _ := c.s.reviewFile(id, ch)
	if _, err := os.Stat(p); len(r.List) != 0 || err == nil {
		t.Fatal("decided suggestions stay")
	}
	if c.call("/api/w/edit/apply", M{"w": id, "c": ch, "texts": []string{"a b"}, "reply": "Sure, here you go"}, nil) == nil {
		t.Fatal("a reply without paragraphs was accepted")
	}

	// Pictures use the character's looks and live in the novel's folder.
	var pr struct{ Prompt string }
	must(t, c.call("/api/art/prompt", M{"b": id, "scene": "Lin Feng opens the gate."}, &pr))
	if !strings.Contains(pr.Prompt, "How Lin Feng looks: a scar") {
		t.Fatal(pr.Prompt)
	}
	ed := n.Characters[0]
	ed.Name = "Lin Fan"
	must(t, c.call("/api/w/character", M{"w": id, "character": ed}, &n))
	var a art.Album
	must(t, c.call("/api/art?b="+id, nil, &a))
	if len(a.Looks) != 1 || a.Looks["Lin Fan"] != "a scar" {
		t.Fatal(a.Looks)
	}
	reply = "1. Su Lan = quiet orchid\nHere you go\n- **Mo Ye** = dark blade"
	var ideas []nameIdea
	must(t, c.call("/api/w/names?w="+id+"&q=a+healer", M{}, &ideas))
	if len(ideas) != 2 || ideas[0].Name != "Su Lan" || ideas[1].Name != "Mo Ye" {
		t.Fatalf("%+v", ideas)
	}
}
