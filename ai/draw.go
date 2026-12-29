package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Drawing is one picture to make.
type Drawing struct {
	Prompt string
	Shape  string
	Refs   [][]byte // JPEG pictures of characters to keep alike
}

// CanDraw reports whether a tool can make pictures itself.
func CanDraw(id string) bool {
	return id == "codex" || id == "agy" || id == "openai" || id == "gemini"
}

// TakesRefs reports whether earlier pictures can be attached to a request.
func TakesRefs(id string) bool { return id == "codex" }

// Draw makes one picture and returns the file's bytes.
func Draw(ctx context.Context, c Config, d Drawing) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	switch c.Provider {
	case "codex", "agy":
		return drawCLI(ctx, c, d)
	case "openai", "gemini":
		return drawAPI(ctx, c, d)
	}
	return nil, fatal("this tool cannot make pictures. Choose another one, or copy the request into a chat app")
}

const drawSystem = `Use your built-in image generation tool exactly once to make the picture described below. Do not draw it with code, do not run commands, do not search the web and do not ask questions. When the picture is made, reply with the single word done. If you cannot make it, reply with one short sentence that says why.`

var threadRE = regexp.MustCompile(`"(?:thread_id|conversation_id|conversationId|session_id)"\s*:\s*"([A-Za-z0-9_-]{8,})"`)

func drawCLI(ctx context.Context, c Config, d Drawing) ([]byte, error) {
	system := drawSystem
	if c.Provider == "codex" {
		system = "$imagegen\n" + system
	}
	start := time.Now().Add(-2 * time.Second)
	reply, out, err := runCLI(ctx, c, system, d.Prompt, &d)
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, m := range threadRE.FindAllStringSubmatch(out, -1) {
		ids[m[1]] = true
	}
	if p := newest(pictureDir(c.Provider), ids, start, c.Provider == "codex" && len(ids) > 0); p != "" {
		return os.ReadFile(p)
	}
	t := spec(c.Provider)
	if s := strings.TrimSpace(reply); s != "" && !strings.EqualFold(strings.Trim(s, ".!"), "done") {
		return nil, explainDraw(t, s)
	}
	return nil, fmt.Errorf("%s finished without a picture. Your plan may not include pictures. You can still copy the request into its chat app", t.Name)
}

func explainDraw(t Tool, s string) error {
	if err := explain(t, s); errors.As(err, new(Fatal)) {
		return err
	}
	return fmt.Errorf("%s did not make a picture. It said: %s", t.Name, tail(s))
}

// pictureDir is where a tool saves what it draws: one folder per conversation.
func pictureDir(id string) string {
	home, _ := os.UserHomeDir()
	if id == "codex" {
		if h := os.Getenv("CODEX_HOME"); h != "" {
			home = h
		} else {
			home = filepath.Join(home, ".codex")
		}
		return filepath.Join(home, "generated_images")
	}
	return filepath.Join(home, ".gemini", "antigravity-cli", "brain")
}

// newest finds the last picture made since start. When the tool named its
// conversation, only that folder counts, so pictures the person is making in
// the tool at the same time are never taken.
func newest(root string, ids map[string]bool, start time.Time, known bool) string {
	dirs, _ := os.ReadDir(root)
	for _, d := range dirs {
		known = known || ids[d.Name()]
	}
	best, at := "", start
	for _, d := range dirs {
		if !d.IsDir() || known && !ids[d.Name()] {
			continue
		}
		if i, err := d.Info(); !known && (err != nil || i.ModTime().Before(start)) {
			continue
		}
		_ = filepath.WalkDir(filepath.Join(root, d.Name()), func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil
			}
			switch strings.ToLower(filepath.Ext(p)) {
			case ".png", ".jpg", ".jpeg", ".webp":
				if i, err := e.Info(); err == nil && !i.ModTime().Before(at) {
					best, at = p, i.ModTime()
				}
			}
			return nil
		})
	}
	return best
}

func drawAPI(ctx context.Context, c Config, d Drawing) ([]byte, error) {
	t := spec(c.Provider)
	if c.Key == "" {
		return nil, fatal("add your %s in AI tools first", t.Name)
	}
	body := map[string]any{"prompt": d.Prompt, "n": 1}
	if c.Provider == "gemini" {
		body["model"], body["response_format"] = "gemini-nano-banana-2.1", "b64_json"
	} else {
		l, err := Models(ctx, c)
		if err != nil {
			return nil, err
		}
		m := drawingModel(l)
		if m == "" {
			return nil, fatal("this OpenAI account has no picture model")
		}
		size := map[string]string{"wide": "1536x1024", "square": "1024x1024"}[d.Shape]
		if size == "" {
			size = "1024x1536"
		}
		body["model"], body["size"] = m, size
	}
	b, err := call(ctx, c, "POST", "/images/generations", body)
	if err != nil {
		return nil, err
	}
	var r struct {
		Data []struct {
			B64 string `json:"b64_json"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &r); err != nil || len(r.Data) == 0 || r.Data[0].B64 == "" {
		return nil, fmt.Errorf("%s sent no picture", t.Name)
	}
	return base64.StdEncoding.DecodeString(r.Data[0].B64)
}

// drawingModel picks the newest everyday picture model the account offers.
func drawingModel(l []string) string {
	best := ""
	for _, m := range l {
		if !strings.HasPrefix(m, "gpt-image-") {
			continue
		}
		a, b := strings.HasSuffix(m, "-flare"), strings.HasSuffix(best, "-flare")
		if best == "" || a && !b || a == b && m > best {
			best = m
		}
	}
	return best
}
