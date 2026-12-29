package ai

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDrawWithCodex(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in tool is a shell script")
	}
	bin, home := t.TempDir(), t.TempDir()
	script := `#!/bin/sh
cat > "$CODEX_HOME/stdin"; echo "$@" > "$CODEX_HOME/args"
echo '{"type":"thread.started","thread_id":"0199-aaaa-bbbb"}'
case "$MODE" in
fail) echo '{"type":"error","message":"You have hit your usage limit"}'; exit 1;;
talk) while [ $# -gt 0 ]; do [ "$1" = -o ] && echo "I cannot draw that" > "$2"; shift; done; exit 0;;
esac
mkdir -p "$CODEX_HOME/generated_images/0199-aaaa-bbbb"; printf pic > "$CODEX_HOME/generated_images/0199-aaaa-bbbb/ig_1.png"
`
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("CODEX_HOME", home)
	// A picture from another conversation must never be taken.
	other := filepath.Join(home, "generated_images", "0199-other")
	_ = os.MkdirAll(other, 0o755)
	_ = os.WriteFile(filepath.Join(other, "x.png"), []byte("wrong"), 0o600)
	_ = os.Chtimes(filepath.Join(other, "x.png"), time.Now().Add(time.Hour), time.Now().Add(time.Hour))

	d := Drawing{Prompt: "a quiet lake", Refs: [][]byte{{1}}}
	b, err := Draw(context.Background(), Config{Provider: "codex"}, d)
	if err != nil || string(b) != "pic" {
		t.Fatal(string(b), err)
	}
	in, _ := os.ReadFile(filepath.Join(home, "stdin"))
	args, _ := os.ReadFile(filepath.Join(home, "args"))
	if !strings.HasPrefix(string(in), "$imagegen") || !strings.Contains(string(in), "a quiet lake") || strings.Contains(string(args), "lake") || !strings.Contains(string(args), "reference1.jpg --json") {
		t.Fatalf("%s\n%s", in, args)
	}
	_ = os.RemoveAll(filepath.Join(home, "generated_images", "0199-aaaa-bbbb"))
	t.Setenv("MODE", "talk")
	if _, err = Draw(context.Background(), Config{Provider: "codex"}, d); err == nil || !strings.Contains(err.Error(), "I cannot draw that") {
		t.Fatal(err)
	}
	t.Setenv("MODE", "fail")
	if _, err = Draw(context.Background(), Config{Provider: "codex"}, d); err == nil || !strings.Contains(err.Error(), "usage limit") {
		t.Fatal(err)
	}
}

func TestDrawingModel(t *testing.T) {
	if m := drawingModel([]string{"gpt-5", "gpt-image-2.5-sunburst", "gpt-image-2.5-flare", "gpt-image-2.6-flare", "gpt-image-2"}); m != "gpt-image-2.6-flare" {
		t.Fatal(m)
	}
}
