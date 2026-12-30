package server

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goregular"
)

func TestOwnFonts(t *testing.T) {
	d := t.TempDir()
	c := webServer(t, filepath.Join(d, "data"), filepath.Join(d, "lib"))
	add := func(name string, data []byte) (f Font, err error) {
		err = c.call("/api/fonts/add", M{"name": name, "data": base64.StdEncoding.EncodeToString(data)}, &f)
		return
	}
	a, err := add(`C:\x\..\whatever.ttf`, goregular.TTF)
	want(t, "regular", []any{a.Family, a.Bold, a.Italic, err}, []any{"Go", false, false, nil})
	b, err := add("b.ttf", gobolditalic.TTF)
	want(t, "bold italic", []any{b.Family, b.Bold, b.Italic, err}, []any{"Go", true, true, nil})
	w, err := add("../My_Hand-BoldItalic.woff2", []byte("wOF2 and some bytes"))
	want(t, "from the file name", []any{w.Family, w.Bold, w.Italic, w.File, err}, []any{"My Hand", true, true, "My Hand Bold Italic.woff2", nil})
	for _, bad := range []string{"", "hello, this is only text", "ttcf and some bytes", "OTTO and some bytes"} {
		if _, err := add("x.ttf", []byte(bad)); err == nil {
			t.Errorf("%q was taken as a font", bad)
		}
	}
	want(t, "kept", len(c.s.fonts()), 3)
	c.must("/api/fonts/delete", M{"family": "Go"}, nil)
	want(t, "left", len(c.s.fonts()), 1)
	if _, err := os.Stat(filepath.Join(d, "My Hand Bold Italic.woff2")); err == nil {
		t.Error("written outside of its folder")
	}
}
