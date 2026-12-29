package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"tezreader/ai"
	"tezreader/epub"
)

func novel(t testing.TB, p string, n, paras int) {
	f, _ := os.Create(p)
	z := zip.NewWriter(f)
	w := func(n, c string) { x, _ := z.Create(n); io.WriteString(x, c) }
	w("META-INF/container.xml", `<container><rootfiles><rootfile full-path="c.opf"/></rootfiles></container>`)
	var man, sp, nav strings.Builder
	for i := range n {
		fmt.Fprintf(&man, `<item id="c%d" href="c%d.xhtml" media-type="application/xhtml+xml"/>`, i, i)
		fmt.Fprintf(&sp, `<itemref idref="c%d"/>`, i)
		fmt.Fprintf(&nav, `<navPoint><navLabel><text>第%d章</text></navLabel><content src="c%d.xhtml"/></navPoint>`, i+1, i)
		var b strings.Builder
		fmt.Fprintf(&b, `<html xmlns="http://www.w3.org/1999/xhtml"><head><title>x</title></head><body><h1>第%d章</h1>`, i+1)
		for k := range paras {
			fmt.Fprintf(&b, `<p>In chapter %d, line %d, young master Xiao Yen looked at <i>Elder Gu</i> and then Xiao Yan smiled at the elder.</p>`, i+1, k)
		}
		w(fmt.Sprintf("c%d.xhtml", i), b.String()+"</body></html>")
	}
	w("c.opf", `<package><metadata><title>Novel</title></metadata><manifest><item id="n" href="t.ncx" media-type="application/x-dtbncx+xml"/>`+man.String()+`</manifest><spine toc="n">`+sp.String()+`</spine></package>`)
	w("t.ncx", `<ncx><navMap>`+nav.String()+`</navMap></ncx>`)
	z.Close()
	f.Close()
}

type tc struct {
	t testing.TB
	s *Server
}

func (c tc) call(path string, body any, out any) error {
	r := httptest.NewRequest("GET", path, nil)
	if body != nil {
		b, _ := json.Marshal(body)
		r = httptest.NewRequest("POST", path, bytes.NewReader(b))
	}
	w := httptest.NewRecorder()
	c.s.ServeHTTP(w, r)
	if w.Code != 200 {
		return fmt.Errorf("%d %s", w.Code, w.Body)
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			c.t.Fatal(err)
		}
	}
	return nil
}

type M = map[string]any

func setup(t testing.TB, n, paras int) (tc, string) {
	d := t.TempDir()
	p := filepath.Join(d, "n.epub")
	novel(t, p, n, paras)
	s, err := New(filepath.Join(d, "data"), filepath.Join(d, "lib"), fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	c := tc{t, s}
	var v struct{ Book struct{ ID string } }
	if err := c.call("/api/open", M{"path": p}, &v); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, b := range s.open {
			b.Close()
		}
	})
	return c, v.Book.ID
}

var para = regexp.MustCompile(`(?m)^\[\[(\d+)\]\] (.*)$`)

func echo(user string, drop string) string {
	var b strings.Builder
	b.WriteString("Sure!\n")
	for _, m := range para.FindAllStringSubmatch(user, -1) {
		if m[1] != drop {
			fmt.Fprintf(&b, "[[%s]] EN %s\n\n", m[1], m[2])
		}
	}
	return b.String() + "[[names]]\nElder Gu = Old Gu\nnot there = x\n"
}

func (c tc) waitJob(want string) jobState {
	for range 500 {
		var j jobState
		c.call("/api/job", nil, &j)
		if j.Status == want {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.t.Fatalf("job never reached %s: %+v", want, *c.s.jobStatus())
	return jobState{}
}

func TestJob(t *testing.T) {
	c, id := setup(t, 12, 5)
	var calls, broke atomic.Int32
	c.s.Complete = func(_ context.Context, _ ai.Config, _, user string) (string, error) {
		n := calls.Add(1)
		if n == 5 && broke.Add(1) == 1 {
			return "", ai.Fatal{Err: fmt.Errorf("usage limit")}
		}
		if n == 1 {
			return echo(user, "2"), nil // forgets a paragraph; must be asked again
		}
		return echo(user, ""), nil
	}
	c.call("/api/settings", M{"parallel": 3}, nil)
	all := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}
	req := M{"b": id, "chapters": all, "task": M{"mode": "translate", "lang": "English"}}
	if err := c.call("/api/job", req, nil); err != nil {
		t.Fatal(err)
	}
	j := c.waitJob("paused")
	if j.Error != "usage limit" || j.Done == 12 {
		t.Fatalf("%+v", j)
	}
	if err := c.call("/api/job", req, nil); err == nil {
		t.Fatal("second task was allowed to start")
	}
	c.call("/api/job/control", M{"act": "resume"}, nil)
	if j = c.waitJob("done"); j.Done != 12 || j.Skipped != 0 {
		t.Fatalf("%+v", j)
	}
	for ch := range 12 {
		if e := c.s.St.Edits(id, ch); len(e) != 6 || !strings.HasPrefix(e[2].Text, "EN ") {
			t.Fatal(ch, e)
		}
	}
	if n := c.s.St.Names(id); n["Elder Gu"] != "Old Gu" || len(n) != 1 {
		t.Fatal(n)
	}
	var v struct{ TOC []epub.TOC }
	c.call("/api/toc?b="+id, nil, &v)
	if v.TOC[3].Title != "EN 第4章" {
		t.Fatal(v.TOC[3])
	}
	before := calls.Load()
	c.call("/api/job", req, nil) // everything is done: nothing to send
	c.waitJob("done")
	if calls.Load() != before {
		t.Fatal("finished chapters were sent again")
	}
}

func TestManualAndEditAndExport(t *testing.T) {
	c, id := setup(t, 2, 200)
	req := M{"b": id, "chapters": []int{0}, "task": M{"mode": "fix"}}
	rounds := 0
	for {
		var p struct {
			Left   int
			Prompt string
		}
		if err := c.call("/api/manual/prompt", req, &p); err != nil {
			t.Fatal(err)
		}
		if p.Left == 0 {
			break
		}
		rounds++
		req["reply"] = echo(p.Prompt[strings.Index(p.Prompt, "Paragraphs:"):], "")
		if err := c.call("/api/manual/apply", req, nil); err != nil {
			t.Fatal(err)
		}
	}
	if rounds < 2 || len(c.s.St.Edits(id, 0)) != 201 {
		t.Fatal(rounds, len(c.s.St.Edits(id, 0)))
	}
	req["reply"] = "hello"
	req["redo"] = true
	if err := c.call("/api/manual/apply", req, nil); err == nil {
		t.Fatal("junk accepted")
	}
	c.call("/api/edit", M{"b": id, "ch": 1, "block": 1, "text": "By hand <b>Xiao Yen</b>"}, nil)
	c.call("/api/rules", M{"b": id, "rule": M{"find": "Xiao Yen", "replace": "Xiao Yan", "whole": true, "case": true}}, nil)
	out := filepath.Join(t.TempDir(), "o.epub")
	c.s.PickSave = func(string, string) (string, error) { return out, nil }
	if err := c.call("/api/export", M{"b": id}, nil); err != nil {
		t.Fatal(err)
	}
	b, err := epub.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	p, _ := b.Paragraphs(1)
	if p[1] != "By hand <b>Xiao Yan</b>" || strings.Contains(strings.Join(p, ""), "Yen") {
		t.Fatal(p[:3])
	}
	c.call("/api/revert", M{"b": id, "ch": 1, "block": -1}, nil)
	if len(c.s.St.Edits(id, 1)) != 0 {
		t.Fatal("not reverted")
	}
	var names struct{ Found []nameOut }
	c.call("/api/names?b="+id, nil, &names)
	t.Logf("%+v", names.Found)
}

// TestBig prints timings for a very long novel.
func TestBig(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "n.epub")
	novel(t, p, 3000, 90)
	s, _ := New(filepath.Join(d, "data"), filepath.Join(d, "lib"), fstest.MapFS{})
	c := tc{t, s}
	tick := func(n string, path string, body any, out any) {
		a := time.Now()
		if err := c.call(path, body, out); err != nil {
			t.Fatal(n, err)
		}
		t.Logf("%-28s %v", n, time.Since(a).Round(100*time.Microsecond))
	}
	st, _ := os.Stat(p)
	t.Logf("3000 chapters, %d MB zipped", st.Size()>>20)
	var v struct{ Book struct{ ID string } }
	tick("open book", "/api/open", M{"path": p}, &v)
	id := v.Book.ID
	tick("chapter 1", "/api/chapter?ch=0&b="+id, nil, nil)
	tick("chapter 2500", "/api/chapter?ch=2499&b="+id, nil, nil)
	tick("first search, whole novel", "/api/search?q=line+77&b="+id, nil, nil)
	tick("next search", "/api/search?q=Elder&b="+id, nil, nil)
	tick("add word fix", "/api/rules", M{"b": id, "rule": M{"find": "Xiao Yen", "replace": "Xiao Yan", "whole": true}}, nil)
	tick("chapter with fix", "/api/chapter?ch=100&b="+id, nil, nil)
	tick("names", "/api/names?b="+id, nil, nil)
	for _, b := range s.open {
		b.Close()
	}
}
