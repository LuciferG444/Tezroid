package voice

import (
	"archive/tar"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type part struct {
	name, url string
	size      int64
	sha512    string          // the engine is code, so it must match exactly
	into      string          // folder below Dir
	keep      map[string]bool // files and folders to unpack; nil keeps all
}

var modelPart = part{
	name: "voices", url: "https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/kokoro-multi-lang-v1_0.tar.bz2",
	size: 349894751, into: "model",
	keep: map[string]bool{"model.onnx": true, "voices.bin": true, "tokens.txt": true, "lexicon-us-en.txt": true, "espeak-ng-data": true, "LICENSE": true},
}

type fetch struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	done   int64
	total  int64
	phase  string // "download", "unpack" or empty
	err    string
}

type Status struct {
	Ready bool   `json:"ready"`
	Phase string `json:"phase"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	Error string `json:"error"`
}

func (h *Host) marker() string { return filepath.Join(h.Dir, "ready") }

func (h *Host) Ready() bool { _, err := os.Stat(h.marker()); return err == nil }

func (h *Host) Status() Status {
	f := &h.fetch
	f.mu.Lock()
	defer f.mu.Unlock()
	return Status{h.Ready(), f.phase, f.done, f.total, f.err}
}

// Download gets the engine and the voices in the background.
func (h *Host) Download(parts ...part) {
	if len(parts) == 0 {
		parts = []part{enginePart, modelPart}
	}
	f := &h.fetch
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.phase != "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel, f.err, f.phase, f.done, f.total = cancel, "", "download", 0, 0
	for _, p := range parts {
		f.total += p.size
	}
	go func() {
		err := h.get(ctx, parts)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.phase = ""
		if err != nil && ctx.Err() == nil {
			f.err = err.Error()
		}
		cancel()
	}()
}

// Cancel stops a download. What arrived is kept for the next try.
func (h *Host) Cancel() {
	h.fetch.mu.Lock()
	defer h.fetch.mu.Unlock()
	if h.fetch.cancel != nil {
		h.fetch.cancel()
	}
}

// Remove deletes the downloaded voices.
func (h *Host) Remove() error {
	h.Cancel()
	h.Stop()
	_ = os.Remove(h.marker())
	for _, n := range []string{"engine", "model", "engine.part", "voices.part"} {
		if err := os.RemoveAll(filepath.Join(h.Dir, n)); err != nil {
			return err
		}
	}
	return nil
}

func (h *Host) get(ctx context.Context, parts []part) error {
	if err := os.MkdirAll(h.Dir, 0o755); err != nil {
		return err
	}
	var before int64
	for _, p := range parts {
		file := filepath.Join(h.Dir, p.name+".part")
		err := errors.New("")
		for try := 0; err != nil; try++ {
			if try == 4 {
				return errors.New("the download stopped: " + err.Error() + ". Try again and it will continue from there")
			}
			if try > 0 {
				select {
				case <-ctx.Done():
				case <-time.After(time.Duration(try*2) * time.Second):
				}
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			err = h.download(ctx, p, file, before)
		}
		before += p.size
	}
	h.fetch.mu.Lock()
	h.fetch.phase = "unpack"
	h.fetch.mu.Unlock()
	h.Stop()
	for _, p := range parts {
		file := filepath.Join(h.Dir, p.name+".part")
		if err := h.unpack(ctx, p, file); err != nil {
			if ctx.Err() == nil {
				_ = os.Remove(file) // damaged, so it must not be continued
			}
			return fmt.Errorf("the %s could not be unpacked: %w", p.name, err)
		}
	}
	if err := os.WriteFile(h.marker(), nil, 0o644); err != nil {
		return err
	}
	for _, p := range parts {
		_ = os.Remove(filepath.Join(h.Dir, p.name+".part"))
	}
	return nil
}

func (h *Host) download(ctx context.Context, p part, file string, before int64) error {
	out, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	have, err := out.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	q, err := http.NewRequestWithContext(ctx, "GET", p.url, nil)
	if err != nil {
		return err
	}
	if have > 0 {
		q.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		return errors.New("no connection")
	}
	defer r.Body.Close()
	switch r.StatusCode {
	case http.StatusRequestedRangeNotSatisfiable:
		return nil // it was already complete
	case http.StatusPartialContent:
	case http.StatusOK:
		have = 0
		if err := out.Truncate(0); err != nil {
			return err
		}
		if _, err := out.Seek(0, io.SeekStart); err != nil {
			return err
		}
	default:
		return fmt.Errorf("the server answered %d", r.StatusCode)
	}
	b := make([]byte, 256<<10)
	for {
		n, err := r.Body.Read(b)
		if n > 0 {
			if _, err := out.Write(b[:n]); err != nil {
				return err
			}
			have += int64(n)
			h.fetch.mu.Lock()
			h.fetch.done = before + have
			h.fetch.mu.Unlock()
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return errors.New("the connection was lost")
		}
	}
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(b)
}

func (h *Host) unpack(ctx context.Context, p part, file string) error {
	in, err := os.Open(file)
	if err != nil {
		return err
	}
	defer in.Close()
	if p.sha512 != "" {
		s := sha512.New()
		if _, err := io.Copy(s, in); err != nil {
			return err
		}
		if base64.StdEncoding.EncodeToString(s.Sum(nil)) != p.sha512 {
			return errors.New("the file is not the expected one")
		}
		if _, err := in.Seek(0, io.SeekStart); err != nil {
			return err
		}
	}
	var r io.Reader = ctxReader{ctx, in}
	if strings.HasSuffix(p.url, ".bz2") {
		r = bzip2.NewReader(r)
	} else if r, err = gzip.NewReader(r); err != nil {
		return err
	}
	dir := filepath.Join(h.Dir, p.into)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	t := tar.NewReader(r)
	files := 0
	for {
		e, err := t.Next()
		if err == io.EOF {
			if files == 0 {
				return errors.New("it is empty")
			}
			return nil
		}
		if err != nil {
			return err
		}
		// The first folder is the archive's own name.
		_, name, _ := strings.Cut(path.Clean(e.Name), "/")
		top, _, _ := strings.Cut(name, "/")
		if e.Typeflag != tar.TypeReg || !filepath.IsLocal(filepath.FromSlash(name)) || p.keep != nil && !p.keep[top] {
			continue
		}
		dst := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		o, err := os.Create(dst)
		if err != nil {
			return err
		}
		_, err = io.Copy(o, t)
		if e := o.Close(); err == nil {
			err = e
		}
		if err != nil {
			return err
		}
		files++
	}
}
