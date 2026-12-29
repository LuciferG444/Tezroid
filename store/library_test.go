package store

import "testing"

func TestFileName(t *testing.T) {
	for in, want := range map[string]string{"My Demons": "My Demons", `A/B: "C"?`: "AB C", " ... ": "Novel", "con": "_con", "Com1.x": "_Com1.x", "End.": "End", "我的恶魔\n2": "我的恶魔 2"} {
		if g := FileName(in); g != want {
			t.Errorf("%q: %q", in, g)
		}
	}
}
