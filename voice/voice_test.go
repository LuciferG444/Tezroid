package voice

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if Main() {
		return
	}
	os.Exit(m.Run())
}

func TestDownload(t *testing.T) {
	var z bytes.Buffer
	g := gzip.NewWriter(&z)
	w := tar.NewWriter(g)
	for _, n := range []string{"package/a.dll", "package/skip.md", "package/data/x", "package/../../evil"} {
		w.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: 4})
		w.Write([]byte("data"))
	}
	w.Close()
	g.Close()
	sum := sha512.Sum512(z.Bytes())
	half, second := true, true
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if half { // the connection drops in the middle
			half = false
			w.Header().Set("Content-Length", "999999")
			w.Write(z.Bytes()[:50])
			return
		}
		if second && r.Header.Get("Range") != "bytes=50-" {
			t.Error("it did not continue")
		}
		second = false
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(z.Bytes()))
	}))
	defer s.Close()
	h := NewHost(filepath.Join(t.TempDir(), "voice"))
	p := part{name: "engine", url: s.URL + "/x.tgz", size: int64(z.Len()), into: "engine", sha512: base64.StdEncoding.EncodeToString(sum[:]), keep: map[string]bool{"a.dll": true, "data": true}}
	wait := func() Status {
		for h.Status().Phase != "" {
			time.Sleep(10 * time.Millisecond)
		}
		return h.Status()
	}
	h.Download(p)
	if v := wait(); !v.Ready || v.Error != "" || v.Done != v.Total {
		t.Fatalf("%+v", v)
	}
	var got []string
	filepath.Walk(filepath.Dir(h.Dir), func(p string, i os.FileInfo, _ error) error {
		if !i.IsDir() {
			got = append(got, filepath.Base(p))
		}
		return nil
	})
	if strings.Join(got, " ") != "a.dll x ready" {
		t.Fatal(got)
	}
	if err := h.Remove(); err != nil || h.Ready() {
		t.Fatal(err)
	}
	p.sha512 = "wrong"
	h.Download(p)
	if v := wait(); v.Ready || !strings.Contains(v.Error, "not the expected") {
		t.Fatalf("%+v", v)
	}
}

// TestSpeak needs the real voices, and downloads them if they are not in the
// folder: TEZ_VOICE=<folder> go test ./voice
func TestSpeak(t *testing.T) {
	d := os.Getenv("TEZ_VOICE")
	if d == "" {
		t.Skip("TEZ_VOICE is not set")
	}
	h := NewHost(d)
	defer h.Stop()
	if !h.Ready() {
		for h.Download(); h.Status().Phase != ""; {
			time.Sleep(time.Second)
		}
		if v := h.Status(); !v.Ready {
			t.Fatalf("%+v", v)
		}
	}
	for i, x := range []struct {
		lang, text string
		sid        int
	}{
		{"en", "Lin Feng tightened his grip on the sword. The elders of the Azure Cloud Sect had waited three hundred years.", 3},
		{"en", "“You dare?” Su Yue whispered.", 16},
		{"hi", "नमस्ते, यह एक छोटी कहानी है।", 31},
		{"en", "☆ … —", 3},
	} {
		b, err := h.Say(context.Background(), x.text, x.lang, x.sid, 1)
		t.Log(x.text, len(b), err)
		if i < 3 && (err != nil || len(b) < 40000) {
			t.Error("no speech")
		}
		if o := os.Getenv("TEZ_OUT"); o != "" {
			os.WriteFile(filepath.Join(o, string(rune('a'+i))+".wav"), b, 0o644)
		}
	}
	h.mu.Lock()
	h.cmd.Process.Kill()
	h.mu.Unlock()
	if _, err := h.Say(context.Background(), "Still here.", "en", 3, 1); err != nil {
		t.Error("no recovery after a crash:", err)
	}
	if _, err := h.Say(context.Background(), "Old.", "en", 3, 0); err != ErrStale {
		t.Error(err)
	}
}
