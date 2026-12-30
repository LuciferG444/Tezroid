package epub

import (
	"fmt"
	"testing"
)

func TestGaps(t *testing.T) {
	l := func(f string, nums ...int) (o []string) {
		for i := 0; i < len(nums); i += 2 {
			for n := nums[i]; n <= nums[i+1]; n++ {
				o = append(o, fmt.Sprintf(f, n))
			}
		}
		return
	}
	for i, x := range []struct {
		titles []string
		early  bool
		want   string
	}{
		{l("Chapter %d", 11, 50), true, "Chapters 1 to 10 are missing"},
		{l("Chapter %d", 11, 50), false, ""},
		{l("Chapter %d: Salt", 2, 50), true, "Chapter 1 is missing"},
		{l("Chapter %d", 1, 50), true, ""},
		{append([]string{"Prologue"}, l("Chapter %d", 1, 9, 11, 20)...), true, ""},
		{l("%d. Salt", 1, 20, 31, 60, 65, 90), true, "Chapters 21 to 30 and 61 to 64 are missing"},
		{append(l("Chapter %d", 1, 5), "Chapter 6-9", "Chapter 10", "Chapter 11"), true, ""},
		{append(l("Volume 1 Chapter %d", 1, 9), l("Volume 2 Chapter %d", 1, 9)...), true, ""},
		{[]string{"Salt", "Fog", "Chapter 9", "The Lamp"}, true, ""},
		{l("Chapter %d", 1, 2, 9, 10, 19, 20), true, "Chapters 3 to 8 and 11 to 18 are missing"},
	} {
		if g := Gaps(x.titles, x.early); g != x.want {
			t.Errorf("%d: %q, not %q", i, g, x.want)
		}
	}
}

func TestCompareUnnumberedFirst(t *testing.T) {
	old := TitleUnits([]string{"Chapter 3", "Chapter 4"})
	c := Compare(old, TitleUnits([]string{"Prologue of the Sea", "A Letter", "Chapter 1", "Chapter 2", "Chapter 3", "Chapter 4", "Afterword of the Sea"}))
	got := ""
	for _, f := range c.List {
		got += fmt.Sprint(f.After, " ")
	}
	if got != "-1 -1 -1 -1 -1 -1 1 " {
		t.Error(got)
	}
}
