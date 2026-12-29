package write

import (
	"os"
	"path/filepath"
	"strconv"
)

// Merge moves the novels written in another library into this one. If a novel
// is in both, the version changed last stays in the list, and the other one
// goes to "Removed novels".
func (d *Desk) Merge(root string) (int, error) {
	from := New(func() string { return root })
	n := 0
	for _, x := range from.List() {
		src, err := from.Dir(x.ID)
		if err != nil {
			continue
		}
		if cur, err := d.Get(x.ID); err == nil {
			if cur.Edited >= x.Edited {
				continue
			}
			if err := d.Remove(x.ID); err != nil {
				return n, err
			}
		}
		if err := os.MkdirAll(d.home(), 0o700); err != nil {
			return n, err
		}
		dst := filepath.Join(d.home(), filepath.Base(src))
		for i := 2; exists(dst); i++ {
			dst = filepath.Join(d.home(), filepath.Base(src)+" ("+strconv.Itoa(i)+")")
		}
		if err := os.Rename(src, dst); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
