//go:build !windows

package server

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/zalando/go-keyring"
)

// API keys are encrypted with one random secret. It is kept in the Mac's
// keychain, or in the password store of the Linux desktop. A Linux system
// without one gets a file that only this person can read. The first letters
// of an encrypted key say which it was.
const inStore, inFile = "s1:", "f1:"

var (
	secretMu sync.Mutex
	secrets  = map[string][]byte{}
	// Changed by tests.
	secretFile = func() string {
		d, _ := os.UserConfigDir()
		return filepath.Join(d, "TezReader", "secret")
	}
)

// PhoneSecret replaces the password store on a phone.
var PhoneSecret []byte

const secretApp, secretName = "Tez Reader", "api-keys"

func newSecret() (string, []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b), b
}

func goodSecret(s string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err == nil && len(b) != 32 {
		err = errors.New("the saved secret is damaged")
	}
	return b, err
}

// secret returns the secret kept in one place. With make, it is created if
// that place works but has none yet.
func secret(where string, make bool) ([]byte, error) {
	if PhoneSecret != nil { // Android's key store guards it, and the app hands it over at the start
		return PhoneSecret, nil
	}
	if b := secrets[where]; b != nil {
		return b, nil
	}
	var b []byte
	var err error
	if where == inStore {
		var s string
		s, err = keyring.Get(secretApp, secretName)
		if err == nil {
			b, err = goodSecret(s)
		} else if make && errors.Is(err, keyring.ErrNotFound) {
			s, b = newSecret()
			err = keyring.Set(secretApp, secretName, s)
		}
	} else {
		var f []byte
		f, err = os.ReadFile(secretFile())
		if err == nil {
			b, err = goodSecret(string(f))
		} else if make && errors.Is(err, os.ErrNotExist) {
			var s string
			s, b = newSecret()
			if err = os.MkdirAll(filepath.Dir(secretFile()), 0o700); err == nil {
				err = os.WriteFile(secretFile(), []byte(s), 0o600)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	secrets[where] = b
	return b, nil
}

func box(b []byte) (cipher.AEAD, error) {
	c, err := aes.NewCipher(b)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(c)
}

func seal(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	secretMu.Lock()
	defer secretMu.Unlock()
	where := inStore
	b, err := secret(where, true)
	if err != nil {
		where = inFile
		if b, err = secret(where, true); err != nil {
			return "", err
		}
	}
	g, err := box(b)
	if err != nil {
		return "", err
	}
	return where + base64.StdEncoding.EncodeToString(g.Seal(nil, nil, []byte(s), nil)), nil
}

func unseal(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	if len(s) < 3 {
		return "", errors.New("the saved key is damaged")
	}
	where, s := s[:3], s[3:]
	if where != inStore && where != inFile {
		return "", errors.New("the saved key is from another system")
	}
	secretMu.Lock()
	defer secretMu.Unlock()
	b, err := secret(where, false)
	if err != nil {
		return "", err
	}
	g, err := box(b)
	if err != nil {
		return "", err
	}
	d, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return "", err
	}
	out, err := g.Open(nil, nil, d, nil)
	return string(out), err
}
