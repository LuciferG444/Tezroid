package ai

import (
	"slices"
	"time"
)

// Phone is set while the app runs on a phone. The command line tools cannot
// run inside an Android app, and local models run on a computer nearby.
var Phone bool

var wait = 400 * time.Millisecond

// UsePhone leaves the tools that work on a phone.
func UsePhone() {
	Phone, wait = true, 1500*time.Millisecond
	tools = slices.DeleteFunc(tools, func(t Tool) bool { return t.Kind == "cli" })
	for i := range tools {
		if tools[i].Kind == "local" {
			tools[i].Note = "Free, runs on your PC. The phone and the PC must be on the same Wi-Fi"
		}
	}
}
