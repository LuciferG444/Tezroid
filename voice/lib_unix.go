//go:build !windows && !android

package voice

import (
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/ebitengine/purego"
)

func openLibrary(dir string) (h uintptr, err error) {
	// The second file needs the first one, which is not on the search path.
	for _, n := range []string{"libonnxruntime", "libsherpa-onnx-c-api"} {
		if h, err = purego.Dlopen(filepath.Join(dir, "engine", n+libSuffix), purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return 0, errors.New("the speech engine could not start on this computer: " + err.Error())
		}
	}
	return h, nil
}

func hide(*exec.Cmd) {}

// The engine is sherpa-onnx (Apache 2.0). This build includes espeak-ng (GPL 3)
// to pronounce unknown words, so it is downloaded and not part of this program.
var enginePart = func() part {
	p := part{name: "engine", into: "engine", keep: map[string]bool{"libonnxruntime" + libSuffix: true, "libsherpa-onnx-c-api" + libSuffix: true}}
	n := map[string]string{"darwin": "darwin", "linux": "linux"}[runtime.GOOS] + "-" + map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	p.url = "https://registry.npmjs.org/sherpa-onnx-" + n + "/-/sherpa-onnx-" + n + "-1.13.8.tgz"
	switch n {
	case "darwin-arm64":
		p.size, p.sha512 = 10047754, "FPNgJMgnWVl/KhRTIhG3KL3A4Om63Rn4YKXc9/uHY7SzLcvqLJLc/h7UBWJwduXvv7K18t5NpxHR6XgXn4sjWw=="
	case "darwin-x64":
		p.size, p.sha512 = 11191481, "7BLRpjM6w4f9W46/nmkmq8lEKUayhebvcpslCVQ+6QN2uReYlZEMDZlSpXMjme+hUFrPfRz8P3UNq8ep/4d19g=="
	case "linux-x64":
		p.size, p.sha512 = 11089653, "6plnhjagsSeTntCgnlag86hWbs/uZE9Crms1LgOb68/1nKsIQjMd+WG519m+aPwT6TrsBOiEMzrx41t8sL5L5g=="
	case "linux-arm64":
		p.size, p.sha512 = 13910679, "Tlg7a70b/Wge3OF8IgTHF9jhSVCsLyKQKhwc4BsJ5A+dL/SrFtGBjzuHp4XeLhiiOT7afCxX5PdSn/D4c8Lnuw=="
	}
	return p
}()
