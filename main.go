// Tezroid's engine: the reader's backend as a program of its own. The Android
// app starts it and shows the interface that it serves in a web view.
//
// It listens on this phone only, and answers nobody who does not know the
// secret that the app made for this start. The first line of the input holds
// the settings. After that, both sides talk in short lines: the engine asks
// Android for the address of a site, and tells it when work is going on. When
// the input ends, the app is gone and the engine saves and stops.
package main

import (
	"bufio"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"tezreader/ai"
	"tezreader/server"
)

//go:embed all:frontend
var assets embed.FS

type config struct {
	Data   string `json:"data"`
	Cache  string `json:"cache"`
	Token  string `json:"token"`
	Secret string `json:"secret"`
	Port   int    `json:"port"` // the one used last time, so the page keeps its storage
	Zone   string `json:"zone"`
	DNS    bool   `json:"dns"` // ask Android for addresses
}

var outMu sync.Mutex

func say(f string, a ...any) {
	outMu.Lock()
	defer outMu.Unlock()
	fmt.Printf(f+"\n", a...)
}

func main() {
	log.SetFlags(0)
	in := bufio.NewReader(os.Stdin)
	first, err := in.ReadBytes('\n')
	if err != nil {
		log.Fatal("no settings: ", err)
	}
	var c config
	if err := json.Unmarshal(first, &c); err != nil || len(c.Token) < 32 {
		log.Fatal("bad settings: ", err)
	}
	if z, err := time.LoadLocation(c.Zone); err == nil && c.Zone != "" {
		time.Local = z
	}
	if b, err := base64.StdEncoding.DecodeString(c.Secret); err == nil && len(b) == 32 {
		server.PhoneSecret = b
	}
	ai.UsePhone()
	if c.DNS {
		askAndroid()
	}

	ui, _ := fs.Sub(assets, "frontend")
	s, err := server.New(filepath.Join(c.Data, "app"), filepath.Join(c.Data, "Tez Reader Library"), ui)
	if err != nil {
		log.Fatal(err)
	}
	out := filepath.Join(c.Cache, "export")
	save := func(name, _ string) (string, error) {
		// Android copies it to where the person wants it, or shares it.
		_ = os.RemoveAll(out)
		return filepath.Join(out, name), os.MkdirAll(out, 0o700)
	}
	none := func() (string, error) { return "", nil }
	s.PickOpen, s.PickDir, s.PickSave = none, none, save
	s.Show, s.Browse, s.Startup = func(string) {}, func(string) {}, func() string { return "" }
	s.PhoneRoutes()
	s.CopyAll()
	s.StartWeb(15 * time.Second)

	l, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", c.Port))
	if err != nil {
		if l, err = net.Listen("tcp4", "127.0.0.1:0"); err != nil {
			log.Fatal(err)
		}
	}
	h := &http.Server{Handler: guard(c.Token, s), ReadHeaderTimeout: 10 * time.Second}
	go func() { log.Fatal(h.Serve(l)) }()
	say("READY %d", l.Addr().(*net.TCPAddr).Port)
	go tellWork(s)

	for {
		line, err := in.ReadString('\n')
		if err != nil {
			break
		}
		if a, ok := strings.CutPrefix(strings.TrimSpace(line), "DNS "); ok {
			answer(a)
		}
	}
	s.Stop()
}

// guard keeps other apps on the phone out.
func guard(token string, next http.Handler) http.Handler {
	want := []byte(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Tez")
		if k, err := r.Cookie("tez"); got == "" && err == nil {
			got = k.Value
		}
		if subtle.ConstantTimeCompare([]byte(got), want) != 1 {
			http.Error(w, "not allowed", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// tellWork reports what is running, so that Android does not stop it.
func tellWork(s *server.Server) {
	var was server.Work
	for range time.Tick(time.Second) {
		if w := s.Work(); w != was {
			was = w
			b, _ := json.Marshal(w)
			say("WORK %s", b)
		}
	}
}
