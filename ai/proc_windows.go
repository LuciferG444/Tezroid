package ai

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

// killTree also ends the child that an npm .cmd launcher starts.
func killTree(c *exec.Cmd) error {
	k := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid))
	hide(k)
	if k.Run() != nil {
		return c.Process.Kill()
	}
	return nil
}

// Shell is what this system calls the place to type commands.
const Shell = "PowerShell"

func places() []string {
	home, _ := os.UserHomeDir()
	l := []string{filepath.Join(home, ".local", "bin")}
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		l = append(l, filepath.Join(d, "Programs", "OpenAI", "Codex", "bin"), filepath.Join(d, "agy", "bin"), filepath.Join(d, "Microsoft", "WinGet", "Links"), filepath.Join(d, "Microsoft", "WindowsApps"))
	}
	if d := os.Getenv("APPDATA"); d != "" {
		l = append(l, filepath.Join(d, "npm"))
	}
	return l
}

func fileNames(id string) []string { return []string{id + ".exe", id + ".cmd"} }

func toolPath(string) string { return os.Getenv("PATH") }
