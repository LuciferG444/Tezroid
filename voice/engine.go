//go:build !android

// Package voice reads text aloud with voices that run on this PC. The speech
// engine lives in its own process: a fault in it cannot close the reader, and
// its memory is returned when the narrator stops.
package voice

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
)

// These mirror sherpa-onnx/c-api/c-api.h at v1.13.8, the version in parts.
// Version 2 cannot pronounce names that are not in its word list.
type (
	cstr = *byte

	vitsConfig struct {
		model, lexicon, tokens, dataDir cstr
		noise, noiseW, length           float32
		dictDir                         cstr
	}
	matchaConfig struct {
		acoustic, vocoder, lexicon, tokens, dataDir cstr
		noise, length                               float32
		dictDir                                     cstr
	}
	kokoroConfig struct {
		model, voices, tokens, dataDir cstr
		length                         float32
		dictDir, lexicon, lang         cstr
	}
	kittenConfig struct {
		model, voices, tokens, dataDir cstr
		length                         float32
	}
	zipvoiceConfig struct {
		tokens, encoder, decoder, vocoder, dataDir, lexicon cstr
		featScale, tShift, targetRMS, guidance              float32
	}
	pocketConfig struct {
		lmFlow, lmMain, encoder, decoder, conditioner, vocab, scores cstr
		cache                                                        int32
	}
	supertonicConfig struct {
		duration, encoder, estimator, vocoder, json, indexer, style cstr
	}
	ttsConfig struct {
		vits           vitsConfig
		threads, debug int32
		provider       cstr
		matcha         matchaConfig
		kokoro         kokoroConfig
		kitten         kittenConfig
		zipvoice       zipvoiceConfig
		pocket         pocketConfig
		supertonic     supertonicConfig
		ruleFsts       cstr
		maxSentences   int32
		ruleFars       cstr
		silence        float32
	}
	sayConfig struct {
		silence, speed  float32
		sid             int32
		ref             *float32
		refLen, refRate int32
		refText         cstr
		steps           int32
		extra           cstr
	}
	audio struct {
		samples *float32
		n, rate int32
	}
)

func c(s string) cstr { return unsafe.StringData(s + "\x00") }

type engine struct {
	tts  uintptr
	say  func(tts uintptr, text cstr, cfg *sayConfig, callback, arg uintptr) *audio
	free func(*audio)
}

func threads() int32 {
	// Half of the logical processors is about the number of real cores.
	return int32(min(max(runtime.NumCPU()/2, 2), 6))
}

// load prepares one language. English has its own word list; the others, and
// names that are not in the list, are spelled out by rules.
func load(dir, lang string) (*engine, error) {
	lib, err := openLibrary(dir)
	if err != nil {
		return nil, err
	}
	m := func(n string) string { return filepath.Join(dir, "model", n) }
	cfg := ttsConfig{threads: threads(), provider: c("cpu"), maxSentences: 1, silence: 1}
	cfg.kokoro = kokoroConfig{model: c(m("model.onnx")), voices: c(m("voices.bin")), tokens: c(m("tokens.txt")), dataDir: c(m("espeak-ng-data")), length: 1}
	if lang == "en" {
		cfg.kokoro.lexicon = c(m("lexicon-us-en.txt"))
	} else {
		cfg.kokoro.lang = c(lang)
	}
	var create func(*ttsConfig) uintptr
	e := &engine{}
	purego.RegisterLibFunc(&create, lib, "SherpaOnnxCreateOfflineTts")
	purego.RegisterLibFunc(&e.say, lib, "SherpaOnnxOfflineTtsGenerateWithConfig")
	purego.RegisterLibFunc(&e.free, lib, "SherpaOnnxDestroyOfflineTtsGeneratedAudio")
	if e.tts = create(&cfg); e.tts == 0 {
		return nil, errors.New("the voice files could not be loaded. Remove them in Voices and download them again")
	}
	runtime.KeepAlive(&cfg)
	return e, nil
}

// wav speaks the text as 16-bit mono audio.
func (e *engine) wav(text string, sid int) ([]byte, error) {
	cfg := sayConfig{silence: 1, speed: 1, sid: int32(sid), steps: 5}
	a := e.say(e.tts, c(text), &cfg, 0, 0)
	if a == nil {
		return nil, errors.New("this text could not be read aloud")
	}
	defer e.free(a)
	n := int(a.n)
	b := make([]byte, 44+2*n)
	copy(b, "RIFF")
	le := binary.LittleEndian
	le.PutUint32(b[4:], uint32(36+2*n))
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], 1)
	le.PutUint16(b[22:], 1)
	le.PutUint32(b[24:], uint32(a.rate))
	le.PutUint32(b[28:], uint32(a.rate)*2)
	le.PutUint16(b[32:], 2)
	le.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	le.PutUint32(b[40:], uint32(2*n))
	if n > 0 {
		for i, x := range unsafe.Slice(a.samples, n) {
			le.PutUint16(b[44+2*i:], uint16(int16(max(-1, min(1, x))*32767)))
		}
	}
	return b, nil
}

type request struct {
	Text string `json:"text"`
	SID  int    `json:"sid"`
	Lang string `json:"lang"`
}

// Flag starts the program as the speech engine instead of the reader.
const Flag = "--speech-engine"

// Main runs the speech engine if the program was started for that, and reports
// whether it did. Requests are JSON lines. A reply is a status byte, a length
// and either audio or an error message.
func Main() bool {
	if len(os.Args) != 3 || os.Args[1] != Flag {
		return false
	}
	runtime.LockOSThread()
	out := bufio.NewWriter(os.Stdout)
	reply := func(b []byte, err error) {
		status := byte(0)
		if err != nil {
			status, b = 1, []byte(err.Error())
		}
		_ = out.WriteByte(status)
		_ = binary.Write(out, binary.LittleEndian, uint32(len(b)))
		_, _ = out.Write(b)
		_ = out.Flush()
	}
	engines := map[string]*engine{}
	in := json.NewDecoder(os.Stdin)
	for {
		var q request
		if err := in.Decode(&q); err != nil {
			return true // the reader closed
		}
		e, err := engines[q.Lang], error(nil)
		if e == nil {
			if e, err = load(os.Args[2], q.Lang); err != nil {
				reply(nil, err)
				continue
			}
			engines[q.Lang] = e
		}
		reply(e.wav(strings.ToValidUTF8(q.Text, ""), q.SID))
	}
}

func readReply(r io.Reader) ([]byte, error) {
	var h [5]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, err
	}
	n := binary.LittleEndian.Uint32(h[1:])
	if n > 512<<20 {
		return nil, errors.New("bad reply from the speech engine")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, err
	}
	if h[0] != 0 {
		return nil, spokenError(b)
	}
	return b, nil
}

// spokenError is a problem the engine reported, as opposed to its process dying.
type spokenError string

func (e spokenError) Error() string { return string(e) }
