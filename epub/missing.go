package epub

import "strconv"

// Missing says which chapter numbers a novel lacks, as runs from-to, and the
// number after its last one. ok is false when its chapters have no numbers to
// go by. have is asked for every chapter that has one; false makes it count as
// missing.
func Missing(l []Unit, have func(u Unit) bool) (runs [][2]int, next int, ok bool) {
	if repeats(l) {
		return nil, 0, false
	}
	got := map[int]bool{}
	for _, u := range l {
		if k := int(u.Num); u.HasNum && u.Num == float64(k) && k >= 1 && k <= 100000 && have(u) {
			got[k] = true
			next = max(next, k)
			if m := spanNum.FindStringSubmatch(u.Title); m != nil { // "Chapter 5-7"
				if to, _ := strconv.Atoi(m[1]); to > k && to < k+20 {
					for ; k <= to; k++ {
						got[k] = true
					}
					next = max(next, to)
				}
			}
		}
	}
	for k := 1; k < next; k++ {
		if !got[k] {
			if n := len(runs); n > 0 && runs[n-1][1] == k-1 {
				runs[n-1][1] = k
			} else {
				runs = append(runs, [2]int{k, k})
			}
		}
	}
	return runs, next + 1, len(got) > 0
}

// NextMissing is the first missing number after n.
func NextMissing(runs [][2]int, next, n int) int {
	for _, r := range runs {
		if r[1] > n {
			return max(r[0], n+1)
		}
	}
	return max(next, n+1)
}

// HasChapterWord reports whether a title says "chapter" in some language.
func HasChapterWord(t string) bool { return chapterWord.MatchString(t) }
