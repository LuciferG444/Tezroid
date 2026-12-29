package store

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"tezreader/epub"
)

// The library is one ordinary folder. Each novel has a folder of its own in it,
// named after the novel, with a copy of the book and everything made for it:
//
//	Tez Reader Library/
//	  library.json  collections.json  rules.json (words fixed in all novels)
//	  My Demons/
//	    My Demons.epub  book.json  marks.json  rules.json  edits/  ...

// tag lets a novel's folder be found again after someone renames it.
type tag struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Author string `json:"author"`
}

var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)`)

// FileName turns a title into a name Windows accepts.
func FileName(title string) string {
	n := strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case strings.ContainsRune(`<>:"/\|?*`, r) || unicode.IsControl(r) || r == unicode.ReplacementChar:
			return -1
		}
		return r
	}, title)
	n = strings.Join(strings.Fields(n), " ")
	if r := []rune(n); len(r) > 80 {
		n = string(r[:80])
	}
	n = strings.Trim(n, " .")
	if n == "" {
		return "Novel"
	}
	if reserved.MatchString(n) {
		n = "_" + n
	}
	return n
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func (s *Store) bookDir(id string) string {
	if e := s.lib[id]; e != nil && e.Folder != "" {
		return filepath.Join(s.Dir, e.Folder)
	}
	return filepath.Join(s.Dir, "books", id)
}

// BookDir is the folder that belongs to a novel.
func (s *Store) BookDir(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.bookDir(id)
}

// Root is the library folder.
func (s *Store) Root() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Dir
}

// giveFolder picks a folder for a novel. Two novels never share one.
func (s *Store) giveFolder(e *Entry) error {
	if e.Folder != "" {
		return nil
	}
	taken := map[string]bool{}
	for _, o := range s.lib {
		taken[strings.ToLower(o.Folder)] = true
	}
	base := FileName(e.Title)
	name := base
	for i := 2; taken[strings.ToLower(name)] || exists(filepath.Join(s.Dir, name)); i++ {
		name = fmt.Sprintf("%s (%d)", base, i)
	}
	if err := Save(filepath.Join(s.Dir, name, "book.json"), tag{e.ID, e.Title, e.Author}); err != nil {
		return err
	}
	e.Folder = name
	return nil
}

// findMoved looks for folders that were renamed outside the app.
func (s *Store) findMoved() {
	lost := false
	for _, e := range s.lib {
		lost = lost || e.Folder != "" && !exists(filepath.Join(s.Dir, e.Folder))
	}
	if !lost {
		return
	}
	dirs, _ := os.ReadDir(s.Dir)
	for _, d := range dirs {
		var t tag
		if !d.IsDir() || Load(filepath.Join(s.Dir, d.Name(), "book.json"), &t) != nil {
			continue
		}
		if e := s.lib[t.ID]; e != nil && !exists(filepath.Join(s.Dir, e.Folder)) {
			e.Folder = d.Name()
		}
	}
	_ = s.saveLib()
}

// BookPath is where to open a novel from: its copy in the library, or the place
// it was first opened from while there is no copy.
func (s *Store) BookPath(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.lib[id]
	if e == nil {
		return ""
	}
	if p := s.copyPath(e); p != "" && exists(p) {
		return p
	}
	return e.Path
}

func (s *Store) copyPath(e *Entry) string {
	if e.File == "" || e.Folder == "" {
		return ""
	}
	return filepath.Join(s.Dir, e.Folder, e.File)
}

// FromPDF finds the copy made when this PDF was opened before.
func (s *Store) FromPDF(file string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	id := hex.EncodeToString(h.Sum(nil))[:16]
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.lib[id]; e != nil {
		if p := s.copyPath(e); p != "" && exists(p) {
			return id
		}
	}
	return ""
}

// Keep stores a copy of the book in its folder, once.
func (s *Store) Keep(b *epub.Book) error {
	s.mu.Lock()
	e := s.lib[b.ID]
	if e == nil {
		s.mu.Unlock()
		return errors.New("this book is not in your library")
	}
	have := s.copyPath(e)
	root, dir, name := s.Dir, s.bookDir(b.ID), FileName(e.Title)+b.Ext()
	s.mu.Unlock()
	if have != "" && exists(have) {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if b.Original != nil { // the PDF it was made from stays beside it
		if err := os.WriteFile(filepath.Join(dir, FileName(b.Title)+".pdf"), b.Original, 0o600); err != nil {
			return err
		}
		b.Original = nil
	}
	tmp := filepath.Join(dir, name+".tmp")
	if err := b.CopyTo(tmp); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := rename(tmp, filepath.Join(dir, name)); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.lib[b.ID]; e != nil && s.Dir == root {
		e.File = name
		return s.saveLib()
	}
	return nil
}

// Uncopied lists the novels on the shelf that have no copy in the library yet.
func (s *Store) Uncopied() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Entry
	for _, e := range s.lib {
		if p := s.copyPath(e); !e.Hidden && (p == "" || !exists(p)) {
			out = append(out, *e)
		}
	}
	return out
}

// IsLibrary reports whether a folder already holds a library.
func IsLibrary(dir string) bool { return exists(filepath.Join(dir, "library.json")) }

// Migrate fills a new library folder from the older hidden folder.
// The old files stay where they are. library.json is written last, so an
// interrupted move simply starts again.
func Migrate(old, root string) error {
	if !IsLibrary(old) || IsLibrary(root) {
		return nil
	}
	s := &Store{Dir: root, lib: map[string]*Entry{}}
	if err := Load(filepath.Join(old, "library.json"), &s.lib); err != nil {
		return err
	}
	for id, e := range s.lib {
		if e == nil {
			delete(s.lib, id)
			continue
		}
		e.Folder = ""
	}
	for id, e := range s.lib {
		// A folder left by an interrupted move is used again.
		if d := filepath.Join(root, FileName(e.Title)); exists(d) {
			var t tag
			if _ = Load(filepath.Join(d, "book.json"), &t); t.ID == id {
				e.Folder = FileName(e.Title)
			}
		}
	}
	for id, e := range s.lib {
		if err := s.giveFolder(e); err != nil {
			return err
		}
		if from := filepath.Join(old, "books", id); exists(from) {
			if err := copyTree(from, filepath.Join(root, e.Folder)); err != nil {
				return err
			}
		}
	}
	for _, n := range []string{"collections.json", "rules.json"} {
		if p := filepath.Join(old, n); exists(p) {
			if err := copyFile(p, filepath.Join(root, n)); err != nil {
				return err
			}
		}
	}
	return s.saveLib()
}

// MoveTo copies the whole library to another folder and continues there. The
// old folder is left as it is.
func (s *Store) MoveTo(dst string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rel, err := filepath.Rel(s.Dir, dst); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("choose a folder outside the current library folder")
	}
	if IsLibrary(dst) {
		return errors.New("that folder already holds a library")
	}
	err := filepath.WalkDir(s.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(s.Dir, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o700)
		}
		if rel == "library.json" || strings.HasSuffix(rel, ".tmp") {
			return nil
		}
		return copyFile(p, filepath.Join(dst, rel))
	})
	if err != nil {
		return fmt.Errorf("the library could not be copied, so nothing has changed: %w", err)
	}
	if err := Save(filepath.Join(dst, "library.json"), s.lib); err != nil {
		return err
	}
	s.Dir = dst
	return nil
}

// Use switches to the library in another folder.
func (s *Store) Use(dir string) error {
	n, err := Open(dir)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Dir, s.lib, s.edits, s.rules, s.names, s.cols, s.marks = n.Dir, n.lib, n.edits, n.rules, n.names, n.cols, n.marks
	s.rev++
	return nil
}

func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o700)
		}
		return copyFile(p, filepath.Join(to, rel))
	})
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if e := out.Close(); err == nil {
		err = e
	}
	return err
}
