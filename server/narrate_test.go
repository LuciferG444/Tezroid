package server

import (
	"strings"
	"testing"

	"tezreader/cast"
	"tezreader/epub"
)

func TestNarrate(t *testing.T) {
	c, id := setup(t, 3, 4)
	if err := c.call("/api/say", M{"voice": 3, "lang": "en", "text": "Hello."}, nil); err == nil || !strings.Contains(err.Error(), "not on this computer") {
		t.Fatal(err)
	}
	for i, x := range []string{`"Hello," said Lin Feng. He bowed.`, `"Who are you?" asked Su Yue.`} {
		if err := c.call("/api/edit", M{"b": id, "ch": 0, "block": i, "text": x}, nil); err != nil {
			t.Fatal(err)
		}
	}
	var ps []personOut
	if err := c.call("/api/cast?b="+id, nil, &ps); err != nil || len(ps) != 2 || ps[0].Name != "Lin Feng" || ps[0].Guess != "m" {
		t.Fatalf("%+v %v", ps, err)
	}
	if err := c.call("/api/cast", M{"b": id, "name": "Su Yue", "gender": "f", "voice": "pc:3"}, nil); err != nil {
		t.Fatal(err)
	}
	c.call("/api/cast/line", M{"b": id, "ch": 0, "block": 0, "who": "Su Yue"}, nil)
	var sp [][]struct{ T, W, G string }
	c.call("/api/speech?ch=0&b="+id, nil, &sp)
	if sp[0][0].W != "Su Yue" || sp[0][0].G != "f" || sp[1][0].W != "Su Yue" || sp[0][1].W != "" {
		t.Fatalf("%+v", sp)
	}

	// A translation keeps the voices, and the original can still be read.
	must(t, c.s.St.SetSpeaker(id, 0, 0, ""))
	must(t, c.s.St.Revert(id, 0, -1))
	src, _ := c.s.cast(id, true)
	src.text[1] = []string{`"Hello there, friend," said Lin Feng. He bowed.`}
	src.cast = cast.New(src.text)
	must(t, c.s.St.PutEdits(id, 1, map[int]epub.Edit{0: {Text: "“नमस्ते, मित्र।” लिन फेंग ने कहा।", Src: "ai", At: 1}}))
	c.call("/api/speech?ch=1&b="+id, nil, &sp)
	if len(sp[0]) != 2 || !strings.HasPrefix(sp[0][0].T, "नमस्ते") || sp[0][0].W != "Lin Feng" || sp[0][0].G != "m" || sp[0][1].W != "" {
		t.Fatalf("%+v", sp[0])
	}
	c.call("/api/speech?ch=1&orig=1&b="+id, nil, &sp)
	if !strings.HasPrefix(sp[0][0].T, "Hello") || sp[0][0].W != "Lin Feng" {
		t.Fatalf("%+v", sp[0])
	}
	ps = nil
	c.call("/api/cast?b="+id, nil, &ps)
	if len(ps) == 0 || ps[0].Name != "Lin Feng" {
		t.Fatalf("%+v", ps)
	}
}
