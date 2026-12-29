package store

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"tezreader/rules"
)

// ZipName is the folder inside a backup. The desktop apps keep their library
// in a folder with the same name, so a backup works there after unpacking it.
const ZipName = "Tez Reader Library"

const replaced = "Replaced novels"

// Backup writes the whole library as one zip file.
func Backup(root string, w io.Writer) error {
	z := zip.NewWriter(w)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() {
			if rel == replaced {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(rel, ".tmp") {
			return nil
		}
		f, err := os.Open(p)
		if errors.Is(err, os.ErrNotExist) {
			return nil // it was just replaced by a newer one
		}
		if err != nil {
			return err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return err
		}
		h := &zip.FileHeader{Name: path.Join(ZipName, filepath.ToSlash(rel)), Modified: st.ModTime(), Method: zip.Deflate}
		switch strings.ToLower(filepath.Ext(rel)) {
		case ".epub", ".jpg", ".jpeg", ".png", ".webp", ".pdf": // small already
			h.Method = zip.Store
		}
		out, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, f)
		return err
	})
	if err != nil {
		return err
	}
	return z.Close()
}

var ErrNoLibrary = errors.New("there is no Tez Reader library in this file. Choose a backup from Tezroid, or a ZIP of the folder Tez Reader Library from your PC")

// Unpack puts the library in a backup into the empty folder dst.
func Unpack(file, dst string) error {
	z, err := zip.OpenReader(file)
	if err != nil {
		return errors.New("this file is not a ZIP, or it is damaged")
	}
	defer z.Close()
	name := func(f *zip.File) string { return strings.ReplaceAll(f.Name, `\`, "/") }
	top, found := "", false
	for _, f := range z.File { // the library may sit in a folder of its own
		if n := name(f); path.Base(n) == "library.json" {
			if d := path.Dir(n); !found || len(d) < len(top) {
				top, found = d, true
			}
		}
	}
	if !found {
		return ErrNoLibrary
	}
	for _, f := range z.File {
		n := name(f)
		if top != "." {
			var in bool
			if n, in = strings.CutPrefix(n, top+"/"); !in {
				continue
			}
		}
		if n == "" || strings.HasSuffix(n, "/") || !filepath.IsLocal(filepath.FromSlash(n)) {
			continue
		}
		if err := unpackOne(f, filepath.Join(dst, filepath.FromSlash(n))); err != nil {
			return fmt.Errorf("the backup could not be unpacked: %w", err)
		}
	}
	return nil
}

func unpackOne(f *zip.File, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if e := out.Close(); err == nil {
		err = e
	}
	return err
}

// Merged says what a restored backup changed.
type Merged struct {
	Added   int `json:"added"`
	Updated int `json:"updated"`
	Kept    int `json:"kept"` // this library had the newer version
	Writing int `json:"writing"`
}

func free(dir, name string) string {
	p := filepath.Join(dir, name)
	for i := 2; exists(p); i++ {
		p = filepath.Join(dir, fmt.Sprintf("%s (%d)", name, i))
	}
	return p
}

// Merge moves the novels of another library into this one. A novel that is in
// both keeps the version that was opened last. The other one goes to the folder
// "Replaced novels", so nothing is lost.
func (s *Store) Merge(from string) (m Merged, err error) {
	n, err := Open(from)
	if err != nil {
		return m, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, e := range n.lib {
		if e == nil || !ValidID(id) || e.ID != id || e.Folder == "" || !filepath.IsLocal(e.Folder) || filepath.Base(e.Folder) != e.Folder || e.File != "" && filepath.Base(e.File) != e.File {
			continue
		}
		src := filepath.Join(from, e.Folder)
		if !exists(src) {
			continue
		}
		cur := s.lib[id]
		if cur != nil && cur.Folder != "" && exists(s.bookDir(id)) {
			if cur.Opened >= e.Opened {
				m.Kept++
				continue
			}
			if err := os.MkdirAll(filepath.Join(s.Dir, replaced), 0o700); err != nil {
				return m, err
			}
			if err := os.Rename(s.bookDir(id), free(filepath.Join(s.Dir, replaced), cur.Folder)); err != nil {
				return m, err
			}
			m.Updated++
		} else {
			m.Added++
		}
		dst := free(s.Dir, FileName(e.Title))
		if err := os.Rename(src, dst); err != nil {
			return m, err
		}
		e.Folder = filepath.Base(dst)
		s.lib[id] = e
		delete(s.edits, id)
		delete(s.rules, id)
		delete(s.names, id)
		delete(s.marks, id)
		if err := s.saveLib(); err != nil {
			return m, err
		}
	}
	for _, c := range n.cols {
		s.addCollection(c)
	}
	if err := s.saveCollections(); err != nil {
		return m, err
	}
	have, key := map[string]bool{}, func(r rules.Rule) string { return fmt.Sprint(r.Find, "\x00", r.Replace, "\x00", r.Cut) }
	all := append([]rules.Rule{}, s.loadRules("")...)
	for _, r := range all {
		have[key(r)] = true
	}
	was := len(all)
	for _, r := range n.loadRules("") {
		if !have[key(r)] {
			all = append(all, r)
		}
	}
	s.rev++
	if len(all) > was {
		s.rules[""] = all
		return m, Save(s.rulePath(""), all)
	}
	return m, nil
}
