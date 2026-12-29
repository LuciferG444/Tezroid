package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tezreader/ai"
	"tezreader/art"
	"tezreader/epub"
)

func pngOf(w, h int) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

func TestPictures(t *testing.T) {
	c, id := setup(t, 3, 6)
	var got ai.Drawing
	var fails error
	c.s.Draw = func(_ context.Context, _ ai.Config, d ai.Drawing) ([]byte, error) {
		got = d
		return pngOf(30, 40), fails
	}
	wait := func(want string) artState {
		t.Helper()
		var st artState
		for range 200 {
			must(t, c.call("/api/art/job", nil, &st))
			if st.Status != "drawing" {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if st.Status != want {
			t.Fatalf("status %+v", st)
		}
		return st
	}
	text, err := func() (string, error) { b, err := c.s.book(id); return epub.Plain(c.s.visible(b)[1][2]), err }()
	must(t, err)
	name := strings.Fields(text)[0]
	must(t, c.call("/api/art/look", map[string]any{"b": id, "who": name, "text": "a red scarf"}, nil))

	// A scene carries its text, the looks of the people in it and its place.
	req := map[string]any{"b": id, "ch": 1, "blocks": []int{1, 2}, "style": "ink", "shape": "wide", "tool": "codex"}
	must(t, c.call("/api/art/draw", req, nil))
	st := wait("done")
	for _, w := range []string{text, "a red scarf", "Style: ink", "landscape"} {
		if !strings.Contains(got.Prompt, w) {
			t.Fatalf("no %q in %s", w, got.Prompt)
		}
	}
	var a art.Album
	must(t, c.call("/api/art?b="+id, nil, &a))
	if len(a.Pictures) != 1 || a.Pictures[0].ID != st.Picture || a.Pictures[0].Kept || a.Pictures[0].Block != 2 || a.Pictures[0].W != 30 || a.Style != "ink" {
		t.Fatalf("%+v", a)
	}
	b, _ := c.s.book(id)
	if len(c.s.placedPics(b)) != 0 {
		t.Fatal("a picture that was not kept is exported")
	}
	p := a.Pictures[0]
	p.Kept, p.Caption = true, "Dawn & <dusk>"
	must(t, c.call("/api/art/save", map[string]any{"b": id, "picture": p}, &a))

	// A kept portrait goes along with later pictures of that person.
	add := map[string]any{"b": id, "who": name, "tool": "manual", "data": base64.StdEncoding.EncodeToString(pngOf(4000, 3000))}
	var face art.Picture
	must(t, c.call("/api/art/add", add, &face))
	if face.W != 2048 || face.Placed {
		t.Fatalf("%+v", face)
	}
	face.Kept = true
	must(t, c.call("/api/art/save", map[string]any{"b": id, "picture": face}, nil))
	must(t, c.call("/api/art/draw", req, nil))
	wait("done")
	if len(got.Refs) != 1 || !strings.Contains(got.Prompt, "in order: "+name) {
		t.Fatal("the portrait was not attached")
	}

	fails = errors.New("no luck")
	must(t, c.call("/api/art/draw", req, nil))
	if st := wait("failed"); st.Error != "no luck" {
		t.Fatal(st)
	}
	if c.call("/api/art/add", map[string]any{"b": id, "ch": 0, "blocks": []int{0}, "data": "aGVsbG8="}, nil) == nil {
		t.Fatal("text was taken as a picture")
	}

	// The exported book holds the picture after its paragraph.
	out := filepath.Join(t.TempDir(), "x.epub")
	c.s.PickSave = func(string, string) (string, error) { return out, nil }
	must(t, c.call("/api/export", map[string]any{"b": id}, nil))
	zr, err := zip.OpenReader(out)
	must(t, err)
	defer zr.Close()
	n := 0
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, p.ID+".jpg") {
			n++
		}
	}
	e, err := epub.Open(out)
	must(t, err)
	defer e.Close()
	raw, _ := e.Read(e.Spine[1].Path)
	i, j, k := strings.Index(string(raw), "tez-pictures"), strings.Index(string(raw), "Dawn &amp; &lt;dusk&gt;"), 0
	h, _, err := e.View(1, nil, nil)
	must(t, err)
	if k = strings.Index(h, "/res/"); n != 1 || i < 0 || j < i || k < 0 {
		t.Fatal(n, i, j, k)
	}
	src := h[k+len("/res/")+len(e.ID)+1:]
	if src = src[:strings.IndexByte(src, '"')]; !e.Has(src) || e.Type(src) != "image/jpeg" {
		t.Fatalf("the picture link %q leads nowhere", src)
	}

	must(t, c.call("/api/art/delete", map[string]any{"b": id, "id": p.ID}, &a))
	if len(a.Pictures) != 2 {
		t.Fatal(len(a.Pictures))
	}
}
