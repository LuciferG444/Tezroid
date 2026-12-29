package voice

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"
)

// Host starts the speech engine when it is needed and stops it when idle.
type Host struct {
	Dir string

	turn  chan struct{} // held by the request being spoken
	round atomic.Int64

	mu   sync.Mutex // guards the fields below
	cmd  *exec.Cmd
	in   io.WriteCloser
	out  io.Reader
	idle *time.Timer

	fetch fetch
}

func NewHost(dir string) *Host { return &Host{Dir: dir, turn: make(chan struct{}, 1)} }

// ErrStale answers a request made before the listener moved elsewhere.
var ErrStale = errors.New("no longer needed")

const idleTime = 3 * time.Minute

// Say returns WAV audio. A higher round drops requests still waiting from
// earlier rounds, so skipping ahead is not held up by them.
func (h *Host) Say(ctx context.Context, text, lang string, sid int, round int64) ([]byte, error) {
	for {
		r := h.round.Load()
		if round <= r || h.round.CompareAndSwap(r, round) {
			break
		}
	}
	select {
	case h.turn <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-h.turn }()
	if round < h.round.Load() {
		return nil, ErrStale
	}
	b, err := h.say(text, lang, sid)
	var told spokenError
	if err != nil && !errors.As(err, &told) {
		h.Stop() // the process died: one fresh start
		b, err = h.say(text, lang, sid)
		if err != nil && !errors.As(err, &told) {
			h.Stop()
			err = errors.New("the speech engine stopped working on this computer. Choose another voice")
		}
	}
	return b, err
}

func (h *Host) say(text, lang string, sid int) ([]byte, error) {
	in, out, err := h.start()
	if err != nil {
		return nil, err
	}
	if err := json.NewEncoder(in).Encode(request{text, sid, lang}); err != nil {
		return nil, err
	}
	return readReply(out)
}

func (h *Host) start() (io.Writer, io.Reader, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.idle != nil {
		h.idle.Stop()
	}
	h.idle = time.AfterFunc(idleTime, func() {
		select {
		case h.turn <- struct{}{}:
			h.Stop()
			<-h.turn
		default: // speaking right now
		}
	})
	if h.cmd != nil {
		return h.in, h.out, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	c := exec.Command(exe, Flag, h.Dir)
	hide(c)
	in, err := c.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	if err := c.Start(); err != nil {
		return nil, nil, err
	}
	h.cmd, h.in, h.out = c, in, out
	return in, out, nil
}

// Stop ends the speech engine and frees its memory.
func (h *Host) Stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.idle != nil {
		h.idle.Stop()
	}
	if h.cmd != nil {
		_ = h.in.Close()
		_ = h.cmd.Process.Kill()
		_ = h.cmd.Wait()
		h.cmd = nil
	}
}
