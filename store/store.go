// Package store keeps the library, reading progress, edits and word rules as
// small JSON files. The original EPUB files are never modified.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tezreader/epub"
	"tezreader/rules"
)

type Progress struct {
	Ch    int     `json:"ch"`
	Block int     `json:"block"`
	Frac  float64 `json:"frac"` // whole-book fraction, for the library view
}

type Entry struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Author   string   `json:"author"`
	Lang     string   `json:"lang"`
	Path     string   `json:"path"`             // where it was first opened from
	Folder   string   `json:"folder,omitempty"` // its folder in the library
	File     string   `json:"file,omitempty"`   // the copy of the book in that folder
	Chapters int      `json:"chapters"`
	Opened   int64    `json:"opened"`
	Cover    bool     `json:"cover"`
	Progress Progress `json:"progress"`

	Status      string   `json:"status"`
	Rating      int      `json:"rating"`
	Note        string   `json:"note"`
	Collections []string `json:"collections"`
	Hidden      bool     `json:"hidden,omitempty"`
}

type Store struct {
	Dir string
	mu  sync.Mutex
	lib map[string]*Entry
	// Edits per book and chapter, loaded on demand.
	edits map[string]map[int]map[int]epub.Edit
	rules map[string][]rules.Rule // "" holds the global rules
	names map[string]map[string]string
	cols  []string
	marks map[string][]Mark
	rev   int // counts changes to the visible text
}

var idRE = regexp.MustCompile(`^[0-9a-f]{16}$`)

func ValidID(id string) bool { return idRE.MatchString(id) }

func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{Dir: dir, lib: map[string]*Entry{}, edits: map[string]map[int]map[int]epub.Edit{}, rules: map[string][]rules.Rule{}, names: map[string]map[string]string{}, marks: map[string][]Mark{}}
	if err := Load(filepath.Join(dir, "library.json"), &s.lib); err != nil {
		return nil, err
	}
	if err := Load(filepath.Join(dir, "collections.json"), &s.cols); err != nil {
		return nil, err
	}
	if s.lib == nil {
		s.lib = map[string]*Entry{}
	}
	s.findMoved()
	return s, nil
}

// Load reads JSON. A missing file is fine; a damaged one is set aside so the
// app still starts and nothing is silently overwritten.
func Load(p string, v any) error {
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if json.Unmarshal(b, v) != nil {
		return os.Rename(p, p+".damaged-"+strconv.FormatInt(time.Now().Unix(), 10))
	}
	return nil
}

// Save writes through a temporary file, so a crash cannot leave half a file.
func Save(p string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return SaveBytes(p, b)
}

// SaveBytes is Save for a file that is not JSON.
func SaveBytes(p string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(p+".tmp", b, 0o600); err != nil {
		return err
	}
	return rename(p+".tmp", p)
}

// rename waits a moment if a virus scanner or a sync program holds the file.
func rename(from, to string) error {
	err := os.Rename(from, to)
	for i := 0; err != nil && !errors.Is(err, os.ErrNotExist) && i < 8; i++ {
		time.Sleep(40 * time.Millisecond)
		err = os.Rename(from, to)
	}
	return err
}

func (s *Store) saveLib() error { return Save(filepath.Join(s.Dir, "library.json"), s.lib) }

func (s *Store) Library() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Entry, 0, len(s.lib))
	for _, e := range s.lib {
		if !e.Hidden {
			out = append(out, *e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Opened > out[j].Opened })
	return out
}

func (s *Store) Get(id string) (Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.lib[id]; e != nil {
		return *e, true
	}
	return Entry{}, false
}

func (s *Store) Touch(b *epub.Book, cover bool) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.lib[b.ID]
	if e == nil {
		e = &Entry{ID: b.ID}
		s.lib[b.ID] = e
	}
	if in := strings.HasPrefix(b.Path, s.Dir+string(filepath.Separator)); !in || e.Path == "" {
		e.Path = b.Path
	}
	e.Title, e.Author, e.Lang, e.Chapters, e.Cover = b.Title, b.Author, b.Lang, len(b.Spine), cover
	if err := s.giveFolder(e); err != nil {
		return *e, err
	}
	e.Hidden = false
	e.Opened = time.Now().UnixMilli()
	return *e, s.saveLib()
}

func (s *Store) SetProgress(id string, p Progress) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.lib[id]; e != nil {
		e.Progress = p
		return s.saveLib()
	}
	return nil
}

// Unhide puts a book back on the shelf.
func (s *Store) Unhide(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.lib[id]; e != nil {
		e.Hidden, e.Opened = false, time.Now().UnixMilli()
	}
	return s.saveLib()
}

// Remove takes a book off the shelf. Everything about it is kept, so opening
// the same file again brings back its progress, rating, notes and edits.
func (s *Store) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.lib[id]; e != nil {
		e.Hidden = true
	}
	return s.saveLib()
}

func (s *Store) editPath(id string, ch int) string {
	return filepath.Join(s.bookDir(id), "edits", strconv.Itoa(ch)+".json")
}

// has lists the edited chapters from file names alone, so opening a fully
// translated 2000-chapter novel does not read 2000 files.
func (s *Store) has(id string) map[int]map[int]epub.Edit {
	if m := s.edits[id]; m != nil {
		return m
	}
	m := map[int]map[int]epub.Edit{}
	fs, _ := os.ReadDir(filepath.Join(s.bookDir(id), "edits"))
	for _, f := range fs {
		if ch, err := strconv.Atoi(strings.TrimSuffix(f.Name(), ".json")); err == nil {
			m[ch] = nil
		}
	}
	s.edits[id] = m
	return m
}

func (s *Store) chapterEdits(id string, ch int) map[int]epub.Edit {
	m := s.has(id)
	e, listed := m[ch]
	if listed && e == nil {
		_ = Load(s.editPath(id, ch), &e)
		if e == nil {
			e = map[int]epub.Edit{}
		}
		m[ch] = e
	}
	return e
}

// Edits returns a copy, safe to use while a translation is writing.
func (s *Store) Edits(id string, ch int) map[int]epub.Edit {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.chapterEdits(id, ch)
	out := make(map[int]epub.Edit, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

// Edited returns the chapters that have edits, in order.
func (s *Store) Edited(id string) []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []int{}
	for ch := range s.has(id) {
		out = append(out, ch)
	}
	sort.Ints(out)
	return out
}

func (s *Store) PutEdits(id string, ch int, set map[int]epub.Edit) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rev++
	old := s.chapterEdits(id, ch)
	next := make(map[int]epub.Edit, len(old)+len(set))
	for k, v := range old {
		next[k] = v
	}
	for k, v := range set {
		if o, ok := old[k]; ok {
			v.Tr = v.Tr || Translated(o)
		}
		next[k] = v
	}
	if err := Save(s.editPath(id, ch), next); err != nil {
		return err
	}
	s.has(id)[ch] = next
	return nil
}

// Revert drops edits; block < 0 means the whole chapter.
func (s *Store) Revert(id string, ch, block int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rev++
	all := s.has(id)
	next := map[int]epub.Edit{}
	if block >= 0 {
		for k, v := range s.chapterEdits(id, ch) {
			if k != block {
				next[k] = v
			}
		}
	}
	if len(next) == 0 {
		if err := os.Remove(s.editPath(id, ch)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		delete(all, ch)
		return nil
	}
	if err := Save(s.editPath(id, ch), next); err != nil {
		return err
	}
	all[ch] = next
	return nil
}

func (s *Store) rulePath(book string) string {
	if book == "" {
		return filepath.Join(s.Dir, "rules.json")
	}
	return filepath.Join(s.bookDir(book), "rules.json")
}

func (s *Store) loadRules(book string) []rules.Rule {
	if r, ok := s.rules[book]; ok {
		return r
	}
	var r []rules.Rule
	_ = Load(s.rulePath(book), &r)
	for i := range r {
		r[i].Global = book == ""
	}
	s.rules[book] = r
	return r
}

// Rules returns the book's own rules followed by the global ones.
func (s *Store) Rules(book string) []rules.Rule {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.allRules(book)
}

func (s *Store) allRules(book string) []rules.Rule {
	out := []rules.Rule{}
	if book != "" {
		out = append(out, s.loadRules(book)...)
	}
	return append(out, s.loadRules("")...)
}

func (s *Store) setRules(book string, r []rules.Rule) error {
	s.rev++
	if err := Save(s.rulePath(book), r); err != nil {
		return err
	}
	s.rules[book] = r
	return nil
}

var lastID atomic.Int64

// newID is the time, or a little more: clocks can stand still between two calls.
func newID() string {
	for {
		old := lastID.Load()
		n := max(time.Now().UnixNano(), old+1)
		if lastID.CompareAndSwap(old, n) {
			return strconv.FormatInt(n, 36)
		}
	}
}

// PutRule adds or updates a rule. A new rule describes a change to the text as
// the reader sees it, so rules whose output contains the new Find are updated
// too: after "Yen"->"Yan", asking for "Yan"->"Yann" also turns "Yen" into "Yann".
func (s *Store) PutRule(book string, r rules.Rule) error {
	if strings.TrimSpace(r.Find) == "" {
		return errors.New("type the word to look for")
	}
	if !r.Global && book == "" {
		return errors.New("open a book first, or choose all novels")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	r.Updated = now
	fresh := r.ID == ""
	if fresh {
		r.ID = newID()
	} else if err := s.dropRule(book, r.ID); err != nil {
		return err
	}
	home := book
	if r.Global {
		home = ""
	}
	if r.Cut {
		if rules.New([]rules.Rule{{Find: r.Find, Cut: true}}).Empty() {
			return errors.New("that is too short to remove safely")
		}
		r.Replace = ""
	}
	if fresh && !r.Off && !r.Cut {
		m := rules.New([]rules.Rule{r})
		chain := func(list []rules.Rule) (kept, changed []rules.Rule) {
			for _, o := range list {
				// The same search text again replaces the older rule.
				if !o.Cut && strings.EqualFold(strings.TrimSpace(o.Find), strings.TrimSpace(r.Find)) && o.Case == r.Case && o.Global == r.Global {
					continue
				}
				if t, n := m.Apply(o.Replace); n > 0 && !o.Off {
					c := o
					c.Replace, c.Updated = t, now
					changed = append(changed, c)
					if o.Global == r.Global || r.Global {
						if strings.TrimSpace(t) != strings.TrimSpace(o.Find) {
							kept = append(kept, c)
						}
						continue
					}
				}
				kept = append(kept, o)
			}
			return
		}
		if home != "" {
			mine, _ := chain(s.loadRules(home))
			// A novel-only change must not alter a global rule: shadow it instead.
			_, ch := chain(s.loadRules(""))
			for _, c := range ch {
				c.ID, c.Global = newID()+"s", false
				mine = append(mine, c)
			}
			return s.setRules(home, append(mine, r))
		}
		all, _ := chain(s.loadRules(""))
		if book != "" {
			mine, ch := chain(s.loadRules(book))
			if len(ch) > 0 {
				if err := s.setRules(book, mine); err != nil {
					return err
				}
			}
		}
		return s.setRules("", append(all, r))
	}
	list := slices.Clone(s.loadRules(home))
	if r.Cut && fresh {
		list = slices.DeleteFunc(list, func(o rules.Rule) bool { return o.Cut && rules.Bare(o.Find) == rules.Bare(r.Find) })
	}
	return s.setRules(home, append(list, r))
}

func (s *Store) dropRule(book, id string) error {
	for _, home := range []string{book, ""} {
		old := s.loadRules(home)
		next := make([]rules.Rule, 0, len(old))
		for _, r := range old {
			if r.ID != id {
				next = append(next, r)
			}
		}
		if len(next) != len(old) {
			if err := s.setRules(home, next); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) DeleteRule(book, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dropRule(book, id)
}

func (s *Store) loadNames(id string) map[string]string {
	if s.names[id] == nil {
		m := map[string]string{}
		_ = Load(filepath.Join(s.bookDir(id), "names.json"), &m)
		if m == nil {
			m = map[string]string{}
		}
		s.names[id] = m
	}
	return s.names[id]
}

// Names is the per-book name list the AI builds while translating, which keeps
// each character's name the same from the first chapter to the last.
func (s *Store) Names(id string) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for k, v := range s.loadNames(id) {
		out[k] = v
	}
	return out
}

func (s *Store) AddNames(id string, add map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.loadNames(id)
	n := 0
	for k, v := range add {
		if _, ok := m[k]; !ok && len(m) < 5000 {
			m[k] = v
			n++
		}
	}
	if n == 0 {
		return nil
	}
	return Save(filepath.Join(s.bookDir(id), "names.json"), m)
}

// SetName changes one entry; an empty target removes it.
func (s *Store) SetName(id, src, dst string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.loadNames(id)
	if dst == "" {
		delete(m, src)
	} else {
		m[src] = dst
	}
	return Save(filepath.Join(s.bookDir(id), "names.json"), m)
}
