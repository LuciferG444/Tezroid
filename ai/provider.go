// Package ai talks to the reader's own AI tools. Command line tools use the
// subscription the person is already signed in to; this app never sees or
// stores those sign-ins.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

type Config struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Key      string `json:"-"`
	URL      string `json:"url"`
}

type Tool struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"` // cli, local, api, manual
	Note    string `json:"note"`
	Install string `json:"install,omitempty"`
	SignIn  string `json:"signin,omitempty"`
	Found   bool   `json:"found"`
	URL     string `json:"url,omitempty"`
	Model   string `json:"model,omitempty"`
}

var tools = []Tool{
	{ID: "claude", Name: "Claude (Claude Code)", Kind: "cli", Note: "Uses your Claude subscription", Install: "irm https://claude.ai/install.ps1 | iex", SignIn: "claude"},
	{ID: "codex", Name: "ChatGPT (Codex)", Kind: "cli", Note: "Uses your ChatGPT subscription", Install: `powershell -ExecutionPolicy ByPass -c "irm https://chatgpt.com/codex/install.ps1 | iex"`, SignIn: "codex login"},
	{ID: "agy", Name: "Gemini (Antigravity)", Kind: "cli", Note: "Uses your Google account", Install: "irm https://antigravity.google/cli/install.ps1 | iex", SignIn: "agy"},
	{ID: "manual", Name: "Any chat app (copy and paste)", Kind: "manual", Note: "Works with the Claude, ChatGPT or Gemini app, one part at a time", Found: true},
	{ID: "ollama", Name: "Ollama", Kind: "local", Note: "Free, runs on this computer", URL: "http://localhost:11434/v1"},
	{ID: "lmstudio", Name: "LM Studio", Kind: "local", Note: "Free, runs on this computer", URL: "http://localhost:1234/v1"},
	{ID: "anthropic", Name: "Claude API key", Kind: "api", Note: "Pay per use", Model: "claude-opus-5-6", Found: true},
	{ID: "openai", Name: "OpenAI API key", Kind: "api", Note: "Pay per use", URL: "https://api.openai.com/v1", Found: true},
	{ID: "gemini", Name: "Gemini API key", Kind: "api", Note: "Pay per use", URL: "https://generativelanguage.googleapis.com/v1beta/openai", Found: true},
}

// Tools lists the AI tools. The addresses are those the person set for tools
// that run on another computer.
func Tools(urls map[string]string) []Tool {
	out := append([]Tool{}, tools...)
	for i := range out {
		switch out[i].Kind {
		case "cli":
			out[i].Found = locate(out[i].ID) != ""
		case "local":
			if Phone && urls[out[i].ID] == "" {
				continue // there is nothing to look for on the phone itself
			}
			ctx, cancel := context.WithTimeout(context.Background(), wait)
			_, err := Models(ctx, Config{Provider: out[i].ID, URL: urls[out[i].ID]})
			cancel()
			out[i].Found = err == nil
		}
	}
	return out
}

func spec(id string) Tool {
	for _, t := range tools {
		if t.ID == id {
			return t
		}
	}
	return Tool{}
}

// locate also checks the installers' own folders, because an app started from
// the Start menu keeps the PATH from before the tool was installed.
func locate(id string) string {
	dirs := places()
	for _, n := range fileNames(id) {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
		for _, d := range dirs {
			p := filepath.Join(d, n)
			if st, err := os.Lstat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

// Fatal errors will fail the same way for every chapter, so the job stops.
type Fatal struct{ Err error }

func (f Fatal) Error() string { return f.Err.Error() }

func fatal(f string, a ...any) error { return Fatal{Err: fmt.Errorf(f, a...)} }

func Complete(ctx context.Context, c Config, system, user string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	switch c.Provider {
	case "claude", "codex", "agy":
		reply, _, err := runCLI(ctx, c, system, user, nil)
		return reply, err
	case "anthropic":
		return runAnthropic(ctx, c, system, user)
	case "ollama", "lmstudio", "openai", "gemini":
		return runOpenAI(ctx, c, system, user)
	}
	return "", fatal("choose an AI tool in Settings first")
}

// cliEnv drops API keys, which would otherwise make the tools bill per use
// instead of using the subscription.
func cliEnv() []string {
	var out []string
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(strings.ToUpper(e), "=")
		switch k {
		case "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "OPENAI_API_KEY", "CODEX_API_KEY", "GEMINI_API_KEY", "GOOGLE_API_KEY":
		default:
			out = append(out, e)
		}
	}
	return out
}

func safeModel(m string) bool {
	for _, r := range m {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-._:/", r)) {
			return false
		}
	}
	return !strings.HasPrefix(m, "-")
}

// runCLI returns the reply and everything the tool printed. With pic set, the
// tool is asked for a picture and may answer without words.
func runCLI(ctx context.Context, c Config, system, user string, pic *Drawing) (string, string, error) {
	bin := locate(c.Provider)
	t := spec(c.Provider)
	if bin == "" {
		return "", "", fatal("%s is not installed on this computer. Open Settings for the install command", t.Name)
	}
	if !safeModel(c.Model) {
		return "", "", fatal("the model name %q is not valid", c.Model)
	}
	// An empty folder: the tool has no files of the person's to look at.
	dir, err := os.MkdirTemp("", "tezreader-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(dir)
	// All novel text goes through stdin or files, never the command line.
	stdin := system + "\n\n" + user
	var args []string
	switch c.Provider {
	case "claude":
		sys := filepath.Join(dir, "system.txt")
		if err := os.WriteFile(sys, []byte(system), 0o600); err != nil {
			return "", "", err
		}
		stdin = user
		args = []string{"-p", "--output-format", "json", "--tools", "", "--strict-mcp-config", "--no-session-persistence", "--system-prompt-file", sys}
	case "codex":
		args = []string{"exec"}
		if pic != nil {
			for i, r := range pic.Refs {
				p := filepath.Join(dir, fmt.Sprintf("reference%d.jpg", i+1))
				if err := os.WriteFile(p, r, 0o600); err != nil {
					return "", "", err
				}
				args = append(args, "-i", p)
			}
			// The printed events name the folder that the picture is saved in.
			args = append(args, "--json")
		} else {
			args = append(args, "--ephemeral")
		}
		args = append(args, "--skip-git-repo-check", "--sandbox", "read-only", "-o", filepath.Join(dir, "reply.txt"))
	case "agy":
		b, _ := json.Marshal(map[string]any{"event": "user", "message": map[string]string{"content": stdin}})
		stdin = string(b) + "\n"
		args = []string{"--input-format", "stream-json", "--output-format", "stream-json"}
	}
	if c.Model != "" {
		args = append(args, "--model", c.Model)
	}
	if c.Provider == "codex" {
		args = append(args, "-")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir, cmd.Env, cmd.Stdin = dir, append(cliEnv(), "PATH="+toolPath(filepath.Dir(bin))), strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	hide(cmd)
	cmd.Cancel = func() error { return killTree(cmd) }
	cmd.WaitDelay = 3 * time.Second
	err = cmd.Run()
	if ctx.Err() != nil {
		return "", "", ctx.Err()
	}
	reply, msg := "", ""
	switch c.Provider {
	case "claude":
		var r struct {
			Result  string `json:"result"`
			IsError bool   `json:"is_error"`
		}
		if json.Unmarshal(stdout.Bytes(), &r) != nil {
			msg = stdout.String()
		} else if r.IsError {
			msg = r.Result
		} else {
			reply = r.Result
		}
	case "codex":
		b, _ := os.ReadFile(filepath.Join(dir, "reply.txt"))
		if reply = string(b); reply == "" && pic == nil {
			reply = stdout.String()
		}
		if err != nil && pic != nil { // with --json the reason is an event
			for _, l := range bytes.Split(stdout.Bytes(), []byte("\n")) {
				var ev struct {
					Message string `json:"message"`
					Error   struct {
						Message string `json:"message"`
					} `json:"error"`
				}
				if json.Unmarshal(l, &ev) == nil && ev.Message+ev.Error.Message != "" {
					msg = ev.Message + ev.Error.Message
				}
			}
		}
	case "agy":
		for _, l := range bytes.Split(stdout.Bytes(), []byte("\n")) {
			var ev struct {
				Event  string `json:"event"`
				Result struct {
					Response string `json:"response"`
					Error    any    `json:"error"`
				} `json:"result"`
			}
			if json.Unmarshal(l, &ev) == nil && ev.Event == "result" {
				reply = ev.Result.Response
				if ev.Result.Error != nil {
					msg = fmt.Sprint(ev.Result.Error)
				}
			}
		}
	}
	if err == nil && msg == "" && (strings.TrimSpace(reply) != "" || pic != nil) {
		return reply, stdout.String(), nil
	}
	if msg == "" {
		msg = tail(stderr.String())
	}
	if msg == "" && err != nil {
		msg = err.Error()
	}
	return "", "", explain(t, msg)
}

func tail(s string) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	if len(l) > 4 {
		l = l[len(l)-4:]
	}
	s = strings.Join(l, " ")
	if len(s) > 500 {
		s = strings.ToValidUTF8(s[len(s)-500:], "")
	}
	return s
}

func explain(t Tool, msg string) error {
	low := strings.ToLower(msg)
	has := func(xs ...string) bool {
		for _, x := range xs {
			if strings.Contains(low, x) {
				return true
			}
		}
		return false
	}
	switch {
	case has("log in", "login", "not logged", "authenticat", "unauthorized", "401", "sign in", "oauth", "invalid api key"):
		if t.SignIn != "" {
			return fatal("%s is not signed in. Open %s, run: %s   and sign in, then press Resume. (%s)", t.Name, Shell, t.SignIn, tail(msg))
		}
		return fatal("%s refused the key. Check it in Settings. (%s)", t.Name, tail(msg))
	case has("usage limit", "rate limit", "limit reached", "hit your", "quota", "429", "too many requests", "credit"):
		return fatal("%s has reached its usage limit. Finished parts are saved. Press Resume when the limit resets. (%s)", t.Name, tail(msg))
	}
	return fmt.Errorf("%s: %s", t.Name, tail(msg))
}

func runAnthropic(ctx context.Context, c Config, system, user string) (string, error) {
	if c.Key == "" {
		return "", fatal("add your Claude API key in Settings first")
	}
	model := c.Model
	if model == "" {
		model = spec("anthropic").Model
	}
	client := anthropic.NewClient(option.WithAPIKey(c.Key))
	stream := client.Messages.NewStreaming(ctx, anthropic.MessageNewParams{
		Model:     model,
		MaxTokens: 64000,
		System:    []anthropic.TextBlockParam{{Text: system}},
		Messages:  []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(user))},
	})
	defer stream.Close()
	msg := anthropic.Message{}
	for stream.Next() {
		if err := msg.Accumulate(stream.Current()); err != nil {
			return "", err
		}
	}
	if err := stream.Err(); err != nil {
		var api *anthropic.Error
		if errors.As(err, &api) {
			return "", explain(spec("anthropic"), fmt.Sprintf("%d %s", api.StatusCode, api.Error()))
		}
		return "", err
	}
	if msg.StopReason == "refusal" {
		return "", errors.New("Claude declined to work on this part")
	}
	var b strings.Builder
	for _, bl := range msg.Content {
		if t, ok := bl.AsAny().(anthropic.TextBlock); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String(), nil
}

func baseURL(c Config) string {
	u := c.URL
	if u == "" {
		u = spec(c.Provider).URL
	}
	return strings.TrimRight(u, "/")
}

func call(ctx context.Context, c Config, method, p string, body any) ([]byte, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, baseURL(c)+p, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode/100 != 2 {
		return nil, explain(spec(c.Provider), fmt.Sprintf("%d %s", res.StatusCode, b))
	}
	return b, nil
}

func runOpenAI(ctx context.Context, c Config, system, user string) (string, error) {
	t := spec(c.Provider)
	if c.Model == "" {
		return "", fatal("choose a model for %s in Settings first", t.Name)
	}
	if t.Kind == "api" && c.Key == "" {
		return "", fatal("add your %s in Settings first", t.Name)
	}
	b, err := call(ctx, c, "POST", "/chat/completions", map[string]any{
		"model":    c.Model,
		"messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": user}},
	})
	if err != nil {
		return "", err
	}
	var r struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(b, &r); err != nil || len(r.Choices) == 0 {
		return "", fmt.Errorf("%s sent a reply that could not be read", t.Name)
	}
	s := r.Choices[0].Message.Content
	// Local reasoning models put their thoughts in the reply.
	if i := strings.Index(s, "</think>"); i >= 0 {
		s = s[i+8:]
	}
	return s, nil
}

// Models lists what an OpenAI-compatible server offers.
func Models(ctx context.Context, c Config) ([]string, error) {
	b, err := call(ctx, c, "GET", "/models", nil)
	if err != nil {
		return nil, err
	}
	var r struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	out := []string{}
	for _, m := range r.Data {
		out = append(out, strings.TrimPrefix(m.ID, "models/"))
	}
	return out, nil
}
