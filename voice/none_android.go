package voice

import (
	"errors"
	"io"
	"os/exec"
)

// The phone's own voices read aloud, so the offline engine of the desktop apps
// is left out here.

var Voices = []Voice{}

const Flag = "--speech-engine"

var errNone = errors.New("the phone's own voices read aloud here")

type request struct {
	Text string `json:"text"`
	SID  int    `json:"sid"`
	Lang string `json:"lang"`
}

type spokenError string

func (e spokenError) Error() string { return string(e) }

func Main() bool { return false }

func hide(*exec.Cmd) {}

func readReply(io.Reader) ([]byte, error) { return nil, errNone }

var enginePart part
