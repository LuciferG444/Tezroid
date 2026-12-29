//go:build !windows

package ai

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
)

// hide gives the tool its own process group, so that killTree can end it
// together with everything it starts.
func hide(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func killTree(c *exec.Cmd) error {
	if syscall.Kill(-c.Process.Pid, syscall.SIGKILL) != nil {
		return c.Process.Kill()
	}
	return nil
}

// Shell is what this system calls the place to type commands.
const Shell = "Terminal"

func init() {
	for i := range tools {
		if c := map[string]string{
			"claude": "curl -fsSL https://claude.ai/install.sh | bash",
			"codex":  "curl -fsSL https://chatgpt.com/codex/install.sh | sh",
			"agy":    "curl -fsSL https://antigravity.google/cli/install.sh | bash",
		}[tools[i].ID]; c != "" {
			tools[i].Install = c
		}
	}
}

// places are the folders that installers use. An app started from the Dock or
// a menu does not get the PATH that a terminal has.
func places() []string {
	home, _ := os.UserHomeDir()
	l := []string{filepath.Join(home, ".local", "bin"), "/usr/local/bin"}
	if runtime.GOOS == "darwin" {
		l = append(l, "/opt/homebrew/bin")
	} else {
		l = append(l, "/home/linuxbrew/.linuxbrew/bin", "/snap/bin")
	}
	for _, d := range []string{".claude/local", ".npm-global/bin", ".bun/bin", ".volta/bin"} {
		l = append(l, filepath.Join(home, d))
	}
	nvm, _ := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin"))
	return append(l, nvm...)
}

func fileNames(id string) []string { return []string{id} }

// toolPath is the PATH for a tool in the folder bin. A tool installed with npm
// has to find node, which is usually beside it.
func toolPath(bin string) string {
	p := os.Getenv("PATH")
	for _, d := range append([]string{bin}, places()...) {
		if _, err := os.Stat(d); err == nil {
			p += string(os.PathListSeparator) + d
		}
	}
	return p
}
