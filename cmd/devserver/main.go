// devserver runs the same app in a normal browser, for tests only.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"tezreader/ai"
	"tezreader/server"
	"tezreader/voice"
	"tezreader/web/webtest"
)

func main() {
	if voice.Main() {
		return
	}
	addr := flag.String("addr", "127.0.0.1:8765", "")
	dir := flag.String("data", "", "")
	pick := flag.String("pick", "", "")
	save := flag.String("save", "", "")
	start := flag.String("start", "", "")
	lib := flag.String("lib", "", "")
	dst := flag.String("dir", "", "")
	site := flag.String("site", "", "serve stand-in novel websites here")
	flag.Parse()
	ai.UsePhone()
	if *lib == "" {
		*lib = filepath.Join(*dir, "library")
	}
	s, err := server.New(*dir, *lib, os.DirFS("frontend"))
	if err != nil {
		log.Fatal(err)
	}
	s.PickOpen = func() (string, error) { return *pick, nil }
	s.PickSave = func(string, string) (string, error) { return *save, nil }
	s.PickDir = func() (string, error) { return *dst, nil }
	s.Show = func(d string) { log.Println("show", d) }
	s.CopyAll()
	s.PhoneRoutes()
	s.Browse = func(u string) { log.Println("browse", u) }
	s.Startup = func() string { v := *start; *start = ""; return v }
	if *site != "" {
		w := webtest.New(60)
		s.Web.Local, s.Web.Gap = true, 60*time.Millisecond
		go func() { log.Fatal(http.ListenAndServe(*site, w)) }()
		http.HandleFunc("/more", func(http.ResponseWriter, *http.Request) { w.N.Add(12) })
		go func() { log.Fatal(http.ListenAndServe("127.0.0.1:8799", nil)) }()
	}
	log.Fatal(http.ListenAndServe(*addr, s))
}
