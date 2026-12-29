package rules

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// A cut removes a line that does not belong to the story, such as "read it on
// ...". Only letters and digits count, so spaces, punctuation and look-alike
// characters that sites use to vary such lines make no difference.
type cut struct {
	key    []rune
	pieces []string // one of them must be in the text, or there is no match
	edits  int      // letters that may differ
	rule   *Rule
	keep   map[string]bool
}

// A paragraph is not removed whole when this much of it is something else.
const maxRest = 300

var alike = map[rune]rune{'а': 'a', 'е': 'e', 'о': 'o', 'р': 'p', 'с': 'c', 'х': 'x', 'у': 'y', 'і': 'i', 'ѕ': 's', 'ο': 'o', 'α': 'a', 'ν': 'v', 'ι': 'i', 'ρ': 'p', 'κ': 'k', 'ɪ': 'i', 'ʟ': 'l', 'ᴏ': 'o', 'ᴇ': 'e', 'ʀ': 'r', 'ɴ': 'n', 'ᴠ': 'v', 'ᴀ': 'a', 'ᴅ': 'd', 'ᴛ': 't', 'ʙ': 'b', 'ᴡ': 'w', 'ᴄ': 'c', 'ᴍ': 'm', 'ꜰ': 'f', 'ʜ': 'h', 'ᴜ': 'u', 'ᴘ': 'p', 'ᴋ': 'k', 'ꜱ': 's', 'ɢ': 'g'}

// bare returns the letters and digits of a text and where each one stands.
// Formatting tags are skipped.
func bare(t []rune) (out []rune, at []int) {
	out, at = make([]rune, 0, len(t)), make([]int, 0, len(t))
	put := func(r rune, i int) {
		if a, ok := alike[r]; ok {
			r = a
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			out, at = append(out, r), append(at, i)
		}
	}
	for i := 0; i < len(t); i++ {
		r := t[i]
		if r == '<' {
			if n := tagEnd(t, i); n > 0 {
				i = n
				continue
			}
		}
		if r < utf8.RuneSelf {
			if r >= 'A' && r <= 'Z' {
				r += 'a' - 'A'
			}
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
				out, at = append(out, r), append(at, i)
			}
			continue
		}
		if unicode.In(r, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana, unicode.Devanagari) {
			put(r, i)
			continue
		}
		latin := false
		for _, d := range norm.NFKD.String(string(r)) {
			if unicode.Is(unicode.Mn, d) && (latin || len(out) > 0 && out[len(out)-1] < utf8.RuneSelf) {
				continue // an accent on a Latin letter
			}
			d = unicode.ToLower(d)
			latin = d < utf8.RuneSelf
			put(d, i)
		}
	}
	return
}

func tagEnd(t []rune, i int) int {
	for k := i + 1; k < len(t) && k < i+10; k++ {
		if t[k] == '>' && k > i+1 {
			return k
		}
		if !(t[k] == '/' || t[k] == ' ' || t[k] >= 'a' && t[k] <= 'z') {
			return -1
		}
	}
	return -1
}

// Bare is a text reduced to its letters and digits, for comparing lines.
func Bare(s string) string { r, _ := bare([]rune(s)); return string(r) }

func newCut(r *Rule) *cut {
	k, _ := bare([]rune(r.Find))
	if len(k) < 3 {
		return nil
	}
	c := &cut{key: k, rule: r, keep: map[string]bool{}}
	if r.Near && len(k) >= 10 {
		c.edits = len(k) / 6
	}
	n := c.edits + 1
	for i := range n {
		c.pieces = append(c.pieces, string(k[i*len(k)/n:(i+1)*len(k)/n]))
	}
	for _, x := range r.Keep {
		c.keep[Bare(x)] = true
	}
	return c
}

type span struct {
	a, b int
	id   string
}

// cutSpans finds what the cuts remove from one paragraph, in order.
func (m *Matcher) cutSpans(t []rune) []span {
	if len(m.cuts) == 0 || len(t) == 0 {
		return nil
	}
	b, at := bare(t)
	if len(b) == 0 {
		return nil
	}
	s := string(b)
	var out []span
	for _, c := range m.cuts {
		if !slices.ContainsFunc(c.pieces, func(p string) bool { return strings.Contains(s, p) }) || c.keep[s] {
			continue
		}
		for _, h := range c.find(b) {
			x, y, good := c.widen(t, at[h[0]], at[h[1]-1]+1)
			if !good {
				continue
			}
			if c.rule.Line && len(b)-(h[1]-h[0]) <= maxRest {
				return []span{{0, len(t), c.rule.ID}}
			}
			out = append(out, span{x, y, c.rule.ID})
		}
	}
	slices.SortFunc(out, func(a, b span) int { return a.a - b.a })
	res := out[:0]
	for _, x := range out {
		if n := len(res); n > 0 && x.a < res[n-1].b {
			res[n-1].b = max(res[n-1].b, x.b)
			continue
		}
		res = append(res, x)
	}
	// Nothing but punctuation left means that the whole paragraph goes.
	if len(res) > 0 {
		p, left := 0, false
		for _, x := range append(slices.Clone(res), span{len(t), len(t), ""}) {
			r, _ := bare(t[p:x.a])
			left = left || len(r) > 0
			p = x.b
		}
		if !left {
			return []span{{0, len(t), res[0].id}}
		}
	}
	return res
}

// find returns the best places of the key in b, allowing c.edits differences.
func (c *cut) find(b []rune) (out [][2]int) {
	n := len(c.key)
	cost, from := make([]int, n+1), make([]int, n+1)
	reset := func(at int) {
		for i := range cost {
			cost[i], from[i] = i, at
		}
	}
	reset(0)
	best, bs, be := -1, 0, 0
	flush := func() {
		if best >= 0 {
			out = append(out, [2]int{bs, be})
			best = -1
		}
	}
	for j := 0; j < len(b); j++ {
		pc, pf := cost[0], from[0]
		cost[0], from[0] = 0, j+1
		for i := 1; i <= n; i++ {
			dc, df := pc, pf
			if c.key[i-1] != b[j] {
				dc++
			}
			pc, pf = cost[i], from[i]
			if pc+1 < dc {
				dc, df = pc+1, pf
			}
			if cost[i-1]+1 < dc {
				dc, df = cost[i-1]+1, from[i-1]
			}
			cost[i], from[i] = dc, df
		}
		if e := cost[n]; e <= c.edits && from[n] < j+1 && (best < 0 || e < best) {
			best, bs, be = e, from[n], j+1
		}
		if best >= 0 && (best == 0 || j+1-be >= c.edits) {
			j = be - 1
			flush()
			reset(be)
		}
	}
	flush()
	return
}

// widen takes in the punctuation and the rest of a web address around a match.
// It refuses a match that starts or ends deep inside a word.
func (c *cut) widen(t []rune, a, b int) (int, int, bool) {
	slack := 0
	if c.edits > 0 {
		slack = 2
	}
	for n := 0; a > 0 && isWord(t[a]) && isWord(t[a-1]); n++ {
		if n == slack {
			return 0, 0, false
		}
		a--
	}
	for n := 0; b < len(t) && isWord(t[b-1]) && isWord(t[b]); n++ {
		if n == slack {
			return 0, 0, false
		}
		b++
	}
	if b+1 < len(t) && strings.ContainsRune("./", t[b]) && isWord(t[b+1]) && !unicode.IsUpper(t[b+1]) {
		for b < len(t) && !unicode.IsSpace(t[b]) && t[b] != '<' {
			b++
		}
	}
	for a > 0 && strings.ContainsRune("([{*~_|", t[a-1]) {
		a--
	}
	for b < len(t) && strings.ContainsRune(")]}*~_|.!…।。！", t[b]) {
		b++
	}
	if a > 0 && b < len(t) && canon(t[a-1]) == ' ' && canon(t[b]) == ' ' {
		b++
	} else if b == len(t) {
		for a > 0 && canon(t[a-1]) == ' ' {
			a--
		}
	} else if a == 0 {
		for b < len(t) && canon(t[b]) == ' ' {
			b++
		}
	}
	return a, b, true
}

// Wipes reports whether nothing of a paragraph is left after the cuts.
func (m *Matcher) Wipes(s string) bool {
	if m == nil || len(m.cuts) == 0 {
		return false
	}
	t := []rune(s)
	c := m.cutSpans(t)
	return len(c) == 1 && c[0].a == 0 && c[0].b == len(t)
}
