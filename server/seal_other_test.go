//go:build !windows

package server

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestSeal(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a", "secret")
	old := secretFile
	secretFile = func() string { return file }
	t.Cleanup(func() { secretFile = old; clear(secrets) })
	for _, where := range []string{inStore, inFile} {
		if where == inStore {
			keyring.MockInit()
		} else {
			keyring.MockInitWithError(errors.New("no password store"))
		}
		clear(secrets)
		a, err := seal("sk-test")
		if err != nil || !strings.HasPrefix(a, where) || strings.Contains(a, "sk-") {
			t.Fatal(a, err)
		}
		clear(secrets) // a fresh start of the app
		if s, err := unseal(a); err != nil || s != "sk-test" {
			t.Fatal(s, err)
		}
		if _, err := unseal(a[:len(a)-8] + "AAAAAAA="); err == nil {
			t.Error("a changed key was accepted")
		}
	}
	if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0o600 {
		t.Error(st, err)
	}
	if s, err := seal(""); s != "" || err != nil {
		t.Error(s, err)
	}
	if _, err := unseal("plain"); err == nil {
		t.Error("an unknown form was accepted")
	}
}
