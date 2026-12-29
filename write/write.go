// Package write keeps the novels a person writes. Each novel is a folder in
// "My Writing" with novel.json, one HTML file per chapter and older versions.
package write

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"tezreader/store"
)

type Chapter struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Words   int    `json:"words"`
	Deleted bool   `json:"deleted,omitempty"`
	Edited  int64  `json:"edited"`
}

type Character struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Alias string `json:"alias"` // other names, separated by commas
	Role  string `json:"role"`
	Looks string `json:"looks"` // used in pictures
	About string `json:"about"`
	Notes string `json:"notes"` // private reminders
	Face  string `json:"face"`  // id of a picture
}

type Note struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Day remembers how many words there were when a day began.
type Day struct {
	Date  string `json:"date"`
	Start int    `json:"start"`
}

type Novel struct {
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	Author     string      `json:"author"`
	Status     string      `json:"status"`
	About      string      `json:"about"`
	Goal       int         `json:"goal"` // words a day
	Cover      string      `json:"cover"`
	Day        Day         `json:"day"`
	Last       string      `json:"last"` // chapter open last
	Created    int64       `json:"created"`
	Edited     int64       `json:"edited"`
	Chapters   []Chapter   `json:"chapters"`
	Characters []Character `json:"characters"`
	Notes      []Note      `json:"notes"`
}

func (n Novel) Words() (w int) {
	for _, c := range n.Chapters {
		if !c.Deleted {
			w += c.Words
		}
	}
	return
}

var Statuses = []string{"idea", "writing", "hold", "finished", "dropped"}

var idRE = regexp.MustCompile(`^w[a-z0-9]{1,31}$`)

func ValidID(id string) bool { return idRE.MatchString(id) }

const (
	folderName = "My Writing"
	keepEvery  = 10 * time.Minute
	keepMost   = 80
)

// Desk is all the novels. Root returns the library folder, which can change.
type Desk struct {
	Root func() string
	mu   sync.Mutex
	dirs map[string]string // novel id to folder
	now  func() time.Time
}

func New(root func() string) *Desk {
	return &Desk{Root: root, dirs: map[string]string{}, now: time.Now}
}

var last int64

// newID never repeats, even on clocks that move in coarse steps.
func (d *Desk) newID() string {
	n := d.now().UnixNano()
	if n <= last {
		n = last + 1
	}
	last = n
	return "w" + strconv.FormatInt(n, 36)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// home is the folder with all novels. A book in the library may already use
// the name.
func (d *Desk) home() string {
	p := filepath.Join(d.Root(), folderName)
	if exists(filepath.Join(p, "book.json")) {
		p += " (novels)"
	}
	return p
}

func (d *Desk) dir(id string) (string, error) {
	if !ValidID(id) {
		return "", errors.New("this novel does not exist")
	}
	if p := d.dirs[id]; p != "" && filepath.Dir(p) == d.home() && exists(filepath.Join(p, "novel.json")) {
		return p, nil
	}
	d.scan()
	if p := d.dirs[id]; p != "" {
		return p, nil
	}
	return "", errors.New("this novel is no longer in the My Writing folder")
}

// scan reads the folder itself, so novels that were renamed, copied back or
// restored outside the app are found.
func (d *Desk) scan() []Novel {
	d.dirs = map[string]string{}
	l, _ := os.ReadDir(d.home())
	var out []Novel
	for _, e := range l {
		p := filepath.Join(d.home(), e.Name())
		if !e.IsDir() || !exists(filepath.Join(p, "novel.json")) {
			continue
		}
		n, err := read(p)
		if err != nil || !ValidID(n.ID) || d.dirs[n.ID] != "" {
			continue
		}
		d.dirs[n.ID] = p
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Edited > out[j].Edited })
	return out
}

func read(dir string) (Novel, error) {
	var n Novel
	err := store.Load(filepath.Join(dir, "novel.json"), &n)
	if n.Chapters == nil {
		n.Chapters = []Chapter{}
	}
	if n.Characters == nil {
		n.Characters = []Character{}
	}
	if n.Notes == nil {
		n.Notes = []Note{}
	}
	return n, err
}

// Dir is the folder of one novel.
func (d *Desk) Dir(id string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.dir(id)
}

// Home is the folder that holds every novel.
func (d *Desk) Home() string { return d.home() }

func (d *Desk) List() []Novel {
	d.mu.Lock()
	defer d.mu.Unlock()
	if l := d.scan(); l != nil {
		return l
	}
	return []Novel{}
}

func (d *Desk) Get(id string) (Novel, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.get(id)
}

func (d *Desk) get(id string) (Novel, error) {
	p, err := d.dir(id)
	if err != nil {
		return Novel{}, err
	}
	n, err := read(p)
	if err == nil && n.ID != id {
		err = errors.New("the file novel.json of this novel is damaged. A copy was kept beside it")
	}
	return n, err
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

func (d *Desk) Create(title, author string) (Novel, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if title = clean(title); title == "" {
		return Novel{}, errors.New("give the novel a title. You can change it later")
	}
	base := store.FileName(title)
	p := filepath.Join(d.home(), base)
	for i := 2; exists(p); i++ {
		p = filepath.Join(d.home(), base+" ("+strconv.Itoa(i)+")")
	}
	now := d.now()
	n := Novel{ID: d.newID(), Title: title, Author: clean(author), Status: "writing", Created: now.UnixMilli(), Edited: now.UnixMilli(), Characters: []Character{}, Notes: []Note{}}
	n.Day = Day{Date: now.Format(time.DateOnly)}
	n.Chapters = []Chapter{{ID: d.newID(), Edited: now.UnixMilli()}}
	n.Last = n.Chapters[0].ID
	if err := store.Save(filepath.Join(p, "novel.json"), n); err != nil {
		return n, err
	}
	d.dirs[n.ID] = p
	return n, nil
}

// change edits novel.json. Words of today are counted from the first change
// of each day.
func (d *Desk) change(id string, f func(dir string, n *Novel) error) (Novel, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n, err := d.get(id)
	if err != nil {
		return n, err
	}
	dir := d.dirs[id]
	if t := d.now().Format(time.DateOnly); n.Day.Date != t {
		n.Day = Day{t, n.Words()}
	}
	if err := f(dir, &n); err != nil {
		return n, err
	}
	n.Edited = d.now().UnixMilli()
	return n, store.Save(filepath.Join(dir, "novel.json"), n)
}

type Details struct {
	Title  *string `json:"title"`
	Author *string `json:"author"`
	Status *string `json:"status"`
	About  *string `json:"about"`
	Goal   *int    `json:"goal"`
	Cover  *string `json:"cover"`
	Last   *string `json:"last"`
}

func (d *Desk) SetDetails(id string, v Details) (Novel, error) {
	return d.change(id, func(_ string, n *Novel) error {
		if v.Title != nil {
			if t := clean(*v.Title); t != "" {
				n.Title = t
			}
		}
		if v.Status != nil {
			if !slices.Contains(Statuses, *v.Status) {
				return errors.New("that status does not exist")
			}
			n.Status = *v.Status
		}
		if v.Goal != nil {
			n.Goal = min(max(*v.Goal, 0), 100000)
		}
		for _, x := range []struct{ from, to *string }{{v.Author, &n.Author}, {v.About, &n.About}, {v.Cover, &n.Cover}, {v.Last, &n.Last}} {
			if x.from != nil {
				*x.to = strings.TrimSpace(*x.from)
			}
		}
		return nil
	})
}

func (n *Novel) chapter(id string) *Chapter {
	for i := range n.Chapters {
		if n.Chapters[i].ID == id {
			return &n.Chapters[i]
		}
	}
	return nil
}

var errChapter = errors.New("that chapter does not exist")

// AddChapter puts a new chapter after another one, or at the end.
func (d *Desk) AddChapter(id, after string) (Novel, string, error) {
	c := ""
	n, err := d.change(id, func(_ string, n *Novel) error {
		at := len(n.Chapters)
		for i := range n.Chapters {
			if n.Chapters[i].ID == after {
				at = i + 1
			}
		}
		c = d.newID()
		n.Chapters = slices.Insert(n.Chapters, at, Chapter{ID: c, Edited: d.now().UnixMilli()})
		n.Last = c
		return nil
	})
	return n, c, err
}

// SetChapter renames, deletes or restores a chapter. A deleted chapter keeps
// its text.
func (d *Desk) SetChapter(id, ch string, title *string, deleted *bool) (Novel, error) {
	return d.change(id, func(_ string, n *Novel) error {
		c := n.chapter(ch)
		if c == nil {
			return errChapter
		}
		if title != nil {
			c.Title = clean(*title)
		}
		if deleted != nil {
			c.Deleted = *deleted
			// Bringing back or removing old text is not writing.
			if *deleted {
				n.Day.Start -= c.Words
			} else {
				n.Day.Start += c.Words
			}
		}
		return nil
	})
}

// Order sorts the chapters. It must name every one of them.
func (d *Desk) Order(id string, order []string) (Novel, error) {
	return d.change(id, func(_ string, n *Novel) error {
		next := make([]Chapter, 0, len(order))
		for _, c := range order {
			p := n.chapter(c)
			if p == nil || slices.ContainsFunc(next, func(x Chapter) bool { return x.ID == c }) {
				return errChapter
			}
			next = append(next, *p)
		}
		if len(next) != len(n.Chapters) {
			return errors.New("the chapter list has changed. Try again")
		}
		n.Chapters = next
		return nil
	})
}

func (d *Desk) PutCharacter(id string, c Character) (Novel, error) {
	return d.change(id, func(_ string, n *Novel) error {
		if c.Name = clean(c.Name); c.Name == "" {
			return errors.New("give the character a name")
		}
		if i := slices.IndexFunc(n.Characters, func(x Character) bool { return x.ID == c.ID }); i >= 0 {
			n.Characters[i] = c
			return nil
		}
		c.ID = d.newID()
		n.Characters = append(n.Characters, c)
		return nil
	})
}

func (d *Desk) DeleteCharacter(id, c string) (Novel, error) {
	return d.change(id, func(_ string, n *Novel) error {
		n.Characters = slices.DeleteFunc(n.Characters, func(x Character) bool { return x.ID == c })
		return nil
	})
}

func (d *Desk) PutNote(id string, v Note) (Novel, error) {
	return d.change(id, func(_ string, n *Novel) error {
		if i := slices.IndexFunc(n.Notes, func(x Note) bool { return x.ID == v.ID }); i >= 0 {
			n.Notes[i] = v
			return nil
		}
		v.ID = d.newID()
		n.Notes = append(n.Notes, v)
		return nil
	})
}

func (d *Desk) DeleteNote(id, v string) (Novel, error) {
	return d.change(id, func(_ string, n *Novel) error {
		n.Notes = slices.DeleteFunc(n.Notes, func(x Note) bool { return x.ID == v })
		return nil
	})
}

// Remove moves a novel out of the list into a folder beside the others. It is
// never erased.
func (d *Desk) Remove(id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	from, err := d.dir(id)
	if err != nil {
		return err
	}
	bin := filepath.Join(d.home(), "Removed novels")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		return err
	}
	to := filepath.Join(bin, filepath.Base(from))
	for i := 2; exists(to); i++ {
		to = filepath.Join(bin, filepath.Base(from)+" ("+strconv.Itoa(i)+")")
	}
	if err := os.Rename(from, to); err != nil {
		return errors.New("the novel's folder is in use. Close other programs that show it and try again")
	}
	delete(d.dirs, id)
	return nil
}
