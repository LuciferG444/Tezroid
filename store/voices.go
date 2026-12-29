package store

import (
	"errors"
	"path/filepath"
	"strconv"
)

// Role is what the reader chose for one character. Empty means automatic.
type Role struct {
	Voice  string `json:"voice"`
	Gender string `json:"gender"`
}

// Voices holds the reader's narration choices for one novel.
type Voices struct {
	Roles map[string]Role   `json:"roles"`
	Lines map[string]string `json:"lines"` // "chapter:paragraph" to speaker
}

func (s *Store) voicePath(id string) string { return filepath.Join(s.bookDir(id), "voices.json") }

func (s *Store) loadVoices(id string) (Voices, error) {
	var v Voices
	err := Load(s.voicePath(id), &v)
	if v.Roles == nil {
		v.Roles = map[string]Role{}
	}
	if v.Lines == nil {
		v.Lines = map[string]string{}
	}
	return v, err
}

func (s *Store) Voices(id string) (Voices, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadVoices(id)
}

func (s *Store) changeVoices(id string, f func(*Voices)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lib[id] == nil {
		return errors.New("this book is not in your library")
	}
	v, err := s.loadVoices(id)
	if err != nil {
		return err
	}
	f(&v)
	return Save(s.voicePath(id), v)
}

func (s *Store) SetRole(id, name string, r Role) error {
	if name == "" || r.Gender != "" && r.Gender != "m" && r.Gender != "f" {
		return errors.New("choose a character and man or woman")
	}
	return s.changeVoices(id, func(v *Voices) {
		if r == (Role{}) {
			delete(v.Roles, name)
		} else {
			v.Roles[name] = r
		}
	})
}

// SetSpeaker fixes who speaks in a paragraph. An empty name undoes the choice.
func (s *Store) SetSpeaker(id string, ch, block int, who string) error {
	return s.changeVoices(id, func(v *Voices) {
		k := strconv.Itoa(ch) + ":" + strconv.Itoa(block)
		if who == "" {
			delete(v.Lines, k)
		} else {
			v.Lines[k] = who
		}
	})
}

// Revision changes whenever the text of any novel may have changed.
func (s *Store) Revision() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rev
}
