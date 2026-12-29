package rules

import "testing"

func TestApply(t *testing.T) {
	w := func(f, r string) Rule { return Rule{ID: f, Find: f, Replace: r, Whole: true} }
	cs := func(f, r string) Rule { x := w(f, r); x.Case = true; return x }
	g := func(r Rule) Rule { r.Global = true; r.ID += "g"; return r }
	for _, c := range []struct {
		name  string
		rules []Rule
		in    string
		want  string
	}{
		{"whole word", []Rule{w("Yen", "Yan")}, "Yen's Yenta, yen. (Yen)", "Yan's Yenta, Yan. (Yan)"},
		{"longest first", []Rule{w("Yan", "Y"), w("Xiao Yan", "XY")}, "Xiao Yan and Yan", "XY and Y"},
		{"book beats global", []Rule{g(w("Yen", "G")), w("Yen", "B")}, "Yen", "B"},
		{"swap in one pass", []Rule{w("he", "she"), w("she", "he")}, "He saw she", "She saw he"},
		{"case kept", []Rule{cs("Long", "Dragon")}, "Long ago, a long road", "Dragon ago, a long road"},
		{"upper", []Rule{w("Xiao Yen", "Xiao Yan")}, "XIAO YEN!", "XIAO YAN!"},
		{"spaces", []Rule{w("Xiao Yen", "Xiao Yan")}, "Xiao\n \u00a0Yen", "Xiao Yan"},
		{"already full", []Rule{w("Yan", "Xiao Yan")}, "Yan met Xiao Yan", "Xiao Yan met Xiao Yan"},
		{"cjk", []Rule{w("萧炎", "Xiao Yan")}, "是萧炎说", "是Xiao Yan说"},
		{"hindi marks", []Rule{w("राम", "श्याम")}, "रामा राम", "रामा श्याम"},
		{"apostrophe", []Rule{w("Ma'er", "Maer")}, "Ma’er", "Maer"},
		{"delete", []Rule{{ID: "x", Find: "[ad]"}}, "a [ad]b", "a b"},
	} {
		if got, _ := New(c.rules).Apply(c.in); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestSince(t *testing.T) {
	m := New([]Rule{{ID: "1", Find: "he", Replace: "she", Whole: true, Updated: 5}, {ID: "2", Find: "she", Replace: "he", Whole: true, Updated: 5}, {ID: "3", Find: "Yen", Replace: "Yan", Whole: true, Updated: 5}})
	if s, _ := m.Since(9).Apply("he Yen"); s != "he Yan" {
		t.Fatal(s)
	}
	if s, _ := m.Since(1).Apply("he Yen"); s != "she Yan" {
		t.Fatal(s)
	}
}
