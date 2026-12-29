package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestGuard(t *testing.T) {
	tok := strings.Repeat("a", 40)
	h := guard(tok, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	try := func(f func(*http.Request)) int {
		r := httptest.NewRequest("GET", "/api/library", nil)
		f(r)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if c := try(func(*http.Request) {}); c != 403 {
		t.Fatal(c)
	}
	if c := try(func(r *http.Request) { r.Header.Set("X-Tez", tok[1:]) }); c != 403 {
		t.Fatal(c)
	}
	if c := try(func(r *http.Request) { r.Header.Set("X-Tez", tok) }); c != 200 {
		t.Fatal(c)
	}
	if c := try(func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "tez", Value: tok}) }); c != 200 {
		t.Fatal(c)
	}
}

func TestDNS(t *testing.T) {
	was, res := os.Stdout, net.DefaultResolver
	r, w, _ := os.Pipe()
	os.Stdout = w
	defer func() { os.Stdout, net.DefaultResolver = was, res; w.Close() }()
	go func() { // Android's part
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			if err != nil {
				return
			}
			for _, l := range strings.Split(strings.TrimSpace(string(buf[:n])), "\n") {
				var id, host string
				fmt.Sscanf(l, "DNS %s %s", &id, &host)
				if host == "novel.example" {
					answer(id + " 93.184.216.34,2606:2800::1,bad")
				} else {
					answer(id + " ")
				}
			}
		}
	}()
	askAndroid()
	ctx, stop := context.WithTimeout(context.Background(), 8*time.Second)
	defer stop()
	l, err := net.DefaultResolver.LookupHost(ctx, "novel.example")
	if s := strings.Join(l, " "); err != nil || !strings.Contains(s, "93.184.216.34") || !strings.Contains(s, "2606:2800::1") {
		t.Fatal(l, err)
	}
	if l, err := net.DefaultResolver.LookupHost(ctx, "nowhere.example"); err == nil {
		t.Fatal(l)
	}
}
