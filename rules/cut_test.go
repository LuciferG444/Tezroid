package rules

import "testing"

func TestCut(t *testing.T) {
	near := func(find string, line bool) *Matcher {
		return New([]Rule{{ID: "1", Find: find, Cut: true, Near: true, Line: line}})
	}
	words := near("Read latest chapters at freewebnovel.com", false)
	for in, want := range map[string]string{
		"He bowed. Read latest chapters at freewebnovel.com She left.":                        "He bowed. She left.",
		"He bowed. (Read the latest chapter at fr𝐞ewebn𝚘vel.com)":                             "He bowed.",
		"R ead latest chap ters at f r e e w e b n o v e l . c o m":                           "",
		"<i>Read latest chapters at freewebnovel.com/a/b?c=1</i>":                             "",
		"He read the latest news at home.":                                                    "He read the latest news at home.",
		"Read latest chapters at freewebnovel.com. Read latest chapters at freewebnovel.com!": "",
		"": "",
	} {
		if got, _ := words.Apply(in); got != want {
			t.Errorf("%q: got %q", in, got)
		}
	}
	line := near("read it on", true)
	for in, want := range map[string]string{
		"Read it on NovelFull dot com, thanks!": "",
		"They spread it on bread.":              "They spread it on bread.",
	} {
		if got, _ := line.Apply(in); got != want {
			t.Errorf("%q: got %q", in, got)
		}
	}
	keep := New([]Rule{{ID: "1", Find: "read it on", Cut: true, Line: true, Keep: []string{"I read it on the train."}}, {ID: "2", Find: "train", Replace: "bus", Whole: true}})
	if got, _ := keep.Apply("I read it on the train."); got != "I read it on the bus." {
		t.Error(got)
	}
	if !keep.Wipes("Read it on X") || keep.Wipes("") || keep.Wipes("Story") {
		t.Error("wipes")
	}
	hi := New([]Rule{{ID: "1", Find: "इसे साइट पर पढ़ें", Cut: true, Near: true}})
	if got, _ := hi.Apply("वह गया। इसे साइट पर पढ़ें।"); got != "वह गया।।" && got != "वह गया।" {
		t.Errorf("%q", got)
	}
	if !New([]Rule{{Find: "a.", Cut: true}}).Empty() {
		t.Error("too short")
	}
}

func BenchmarkCut(b *testing.B) {
	m := New([]Rule{{ID: "1", Find: "Read latest chapters at freewebnovel.com", Cut: true, Near: true}})
	s := []rune("The old man looked at the sword for a long while, and then he shook his head slowly, as if he had seen a ghost from a chapter of his past.")
	b.SetBytes(int64(len(s)))
	for b.Loop() {
		m.Find(s)
	}
}
