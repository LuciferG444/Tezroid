package voice

import (
	"errors"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

func openLibrary(dir string) (uintptr, error) {
	// The second file needs the first one, which is not on the search path.
	var h windows.Handle
	for _, n := range []string{"onnxruntime.dll", "sherpa-onnx-c-api.dll"} {
		var err error
		if h, err = windows.LoadLibraryEx(filepath.Join(dir, "engine", n), 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH); err != nil {
			return 0, errors.New("the speech engine could not start on this computer: " + err.Error())
		}
	}
	return uintptr(h), nil
}

func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.BELOW_NORMAL_PRIORITY_CLASS}
}

// The engine is sherpa-onnx (Apache 2.0). This build includes espeak-ng (GPL 3)
// to pronounce unknown words, so it is downloaded and not part of this program.
var enginePart = part{
	name: "engine", url: "https://registry.npmjs.org/sherpa-onnx-win-x64/-/sherpa-onnx-win-x64-1.13.8.tgz", size: 8894875, into: "engine",
	sha512: "oZF1c9VPOKtMwn83Bboc5XSWL+76BRoyB3eUuVnCknBKxwSULZU2Foia9VHWzU+n4I12rPsP6z6H9Rp1hD9o8g==",
	keep:   map[string]bool{"onnxruntime.dll": true, "sherpa-onnx-c-api.dll": true},
}
