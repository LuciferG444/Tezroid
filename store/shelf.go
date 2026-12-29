package store

import (
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Mark is a bookmark, or a note when Note is set. It belongs to the words Quote
// in a paragraph, about At characters from its start. Block -1 is the whole chapter.
type Mark struct {
	ID      string `json:"id"`
	Ch      int    `json:"ch"`
	Block   int    `json:"block"`
	Quote   string `json:"quote"`
	At      int    `json:"at,omitempty"`
	Note    string `json:"note"`
	Created int64  `json:"created"`
}

// Statuses a reader can choose. Empty means "work it out from the progress".
var statuses = map[string]bool{"": true, "plan": true, "reading": true, "finished": true, "hold": true, "dropped": true}

type Details struct {
	Status      *string   `json:"status"`
	Rating      *int      `json:"rating"`
	Note        *string   `json:"note"`
	Collections *[]string `json:"collections"`
}

func (s *Store) SetDetails(id string, d Details) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.lib[id]
	if e == nil {
		return errors.New("this book is not in your library")
	}
	if d.Status != nil {
		if !statuses[*d.Status] {
			return errors.New("that status does not exist")
		}
		e.Status = *d.Status
	}
	if d.Rating != nil {
		e.Rating = min(max(*d.Rating, 0), 5)
	}
	if d.Note != nil {
		e.Note = strings.TrimSpace(*d.Note)
	}
	if d.Collections != nil {
		e.Collections = nil
		for _, c := range *d.Collections {
			if name := s.addCollection(c); name != "" && !has(e.Collections, name) {
				e.Collections = append(e.Collections, name)
			}
		}
		if err := s.saveCollections(); err != nil {
			return err
		}
	}
	return s.saveLib()
}

func has(l []string, x string) bool {
	for _, y := range l {
		if strings.EqualFold(x, y) {
			return true
		}
	}
	return false
}

func (s *Store) saveCollections() error {
	return Save(filepath.Join(s.Dir, "collections.json"), s.cols)
}

// addCollection returns the stored spelling of a collection, adding it if new.
func (s *Store) addCollection(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return ""
	}
	for _, c := range s.cols {
		if strings.EqualFold(c, name) {
			return c
		}
	}
	s.cols = append(s.cols, name)
	sort.Slice(s.cols, func(i, j int) bool { return strings.ToLower(s.cols[i]) < strings.ToLower(s.cols[j]) })
	return name
}

func (s *Store) Collections() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.cols...)
}

// ChangeCollection adds (old empty), renames, or deletes (name empty) a
// collection. Deleting one never removes its novels.
func (s *Store) ChangeCollection(old, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	name = strings.Join(strings.Fields(name), " ")
	if old == "" {
		if name == "" {
			return errors.New("type a name for the collection")
		}
		if has(s.cols, name) {
			return errors.New("you already have a collection with that name")
		}
		s.addCollection(name)
		return s.saveCollections()
	}
	if name != "" && !strings.EqualFold(old, name) && has(s.cols, name) {
		return errors.New("you already have a collection with that name")
	}
	var keep []string
	for _, c := range s.cols {
		if c != old {
			keep = append(keep, c)
		}
	}
	s.cols = keep
	if name != "" {
		s.addCollection(name)
	}
	for _, e := range s.lib {
		var l []string
		for _, c := range e.Collections {
			if c != old {
				l = append(l, c)
			} else if name != "" {
				l = append(l, name)
			}
		}
		e.Collections = l
	}
	if err := s.saveCollections(); err != nil {
		return err
	}
	return s.saveLib()
}

func (s *Store) loadMarks(id string) []Mark {
	if m, ok := s.marks[id]; ok {
		return m
	}
	m := []Mark{}
	_ = Load(filepath.Join(s.bookDir(id), "marks.json"), &m)
	s.marks[id] = m
	return m
}

func (s *Store) setMarks(id string, m []Mark) error {
	sort.SliceStable(m, func(i, j int) bool {
		if m[i].Ch != m[j].Ch {
			return m[i].Ch < m[j].Ch
		}
		return m[i].Block < m[j].Block
	})
	if err := Save(filepath.Join(s.bookDir(id), "marks.json"), m); err != nil {
		return err
	}
	s.marks[id] = m
	return nil
}

// Marks returns bookmarks and notes in reading order.
func (s *Store) Marks(id string) []Mark {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Mark{}, s.loadMarks(id)...)
}

func (s *Store) PutMark(id string, m Mark) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m.Note = strings.TrimSpace(m.Note)
	if r := []rune(m.Quote); len(r) > 300 {
		m.Quote = string(r[:300]) + "…"
	}
	next := []Mark{}
	for _, o := range s.loadMarks(id) {
		if o.ID == m.ID {
			m.Created = o.Created
			continue
		}
		next = append(next, o)
	}
	if m.ID == "" {
		m.ID, m.Created = newID(), time.Now().UnixMilli()
	}
	return s.setMarks(id, append(next, m))
}

func (s *Store) DeleteMark(id, mark string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := []Mark{}
	for _, o := range s.loadMarks(id) {
		if o.ID != mark {
			next = append(next, o)
		}
	}
	return s.setMarks(id, next)
}
