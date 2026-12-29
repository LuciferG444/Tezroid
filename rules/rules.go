// Package rules applies word and name replacements to text.
//
// All rules are applied in one pass, so the output of one rule is never fed
// into another. At each position book rules win over global rules, and longer
// phrases win over shorter ones.
package rules

import (
	"sort"
	"strings"
	"unicode"
)

type Rule struct {
	ID      string `json:"id"`
	Find    string `json:"find"`
	Replace string `json:"replace"`
	Global  bool   `json:"global"`
	Whole   bool   `json:"whole"`
	Case    bool   `json:"case"`
	Off     bool   `json:"off"`
	Updated int64  `json:"updated"`

	// Cut removes Find instead of replacing it; see cut.
	Cut  bool     `json:"cut,omitempty"`
	Line bool     `json:"line,omitempty"` // the whole paragraph it stands in
	Near bool     `json:"near,omitempty"` // small differences count as the same
	Keep []string `json:"keep,omitempty"` // paragraphs the reader wants to keep
}

type compiled struct {
	find []rune
	repl []rune
	rule *Rule
	// Offset of find inside repl, or -1. Stops "Yan" -> "Xiao Yan" from
	// turning an existing "Xiao Yan" into "Xiao Xiao Yan".
	inner int
}

type Matcher struct {
	by       map[rune][]*compiled
	rules    []Rule
	unstable map[string]bool
	cuts     []*cut
}

type Match struct {
	Start, End int // rune offsets
	Repl       []rune
}

func canon(r rune) rune {
	switch r {
	case '’', '‘', 'ʼ':
		return '\''
	case '“', '”':
		return '"'
	}
	if unicode.IsSpace(r) || r == '\u00a0' {
		return ' '
	}
	return r
}

func fold(r rune) rune { return unicode.ToLower(canon(r)) }

func normalize(s string) []rune {
	out := []rune{}
	for _, r := range strings.TrimSpace(s) {
		r = canon(r)
		if r == ' ' && len(out) > 0 && out[len(out)-1] == ' ' {
			continue
		}
		out = append(out, r)
	}
	return out
}

func New(list []Rule) *Matcher {
	m := &Matcher{by: map[rune][]*compiled{}, unstable: map[string]bool{}}
	for i := range list {
		r := list[i]
		if r.Cut {
			if c := newCut(&r); c != nil && !r.Off {
				m.rules, m.cuts = append(m.rules, r), append(m.cuts, c)
			}
			continue
		}
		f := normalize(r.Find)
		if r.Off || len(f) == 0 {
			continue
		}
		m.rules = append(m.rules, r)
		c := &compiled{find: f, repl: []rune(r.Replace), rule: &r, inner: -1}
		for o := 0; o+len(f) <= len(c.repl); o++ {
			if c.equalAt(c.repl, o) == o+len(f) {
				c.inner = o
				break
			}
		}
		k := fold(f[0])
		m.by[k] = append(m.by[k], c)
	}
	for _, l := range m.by {
		sort.SliceStable(l, func(a, b int) bool {
			if l[a].rule.Global != l[b].rule.Global {
				return !l[a].rule.Global
			}
			return len(l[a].find) > len(l[b].find)
		})
	}
	for i := range m.rules {
		for _, h := range m.words([]rune(m.rules[i].Replace), nil) {
			m.unstable[m.rules[i].ID] = true
			m.unstable[h.id] = true
		}
	}
	return m
}

func (m *Matcher) Empty() bool { return m == nil || len(m.by)+len(m.cuts) == 0 }

// Since returns the matcher for text that already had rules applied at time t.
// Rules that would undo or chain with another rule are left out if they are
// older than the text; every other rule is safe to apply again.
func (m *Matcher) Since(t int64) *Matcher {
	if m.Empty() || len(m.unstable) == 0 || t == 0 {
		return m
	}
	keep := make([]Rule, 0, len(m.rules))
	for _, r := range m.rules {
		if m.unstable[r.ID] && r.Updated <= t {
			continue
		}
		keep = append(keep, r)
	}
	if len(keep) == len(m.rules) {
		return m
	}
	return New(keep)
}

func isWord(r rune) bool {
	if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai) {
		return false
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// equalAt returns the end offset of a match at i, or -1.
func (c *compiled) equalAt(t []rune, i int) int {
	for k := 0; k < len(c.find); k++ {
		if i >= len(t) {
			return -1
		}
		f := c.find[k]
		if f == ' ' {
			if canon(t[i]) != ' ' {
				return -1
			}
			for i < len(t) && canon(t[i]) == ' ' {
				i++
			}
			continue
		}
		if c.rule.Case {
			if canon(t[i]) != f {
				return -1
			}
		} else if fold(t[i]) != unicode.ToLower(f) {
			return -1
		}
		i++
	}
	return i
}

func (c *compiled) at(t []rune, i int) int {
	end := c.equalAt(t, i)
	if end < 0 {
		return -1
	}
	if c.rule.Whole {
		if i > 0 && isWord(c.find[0]) && isWord(t[i-1]) {
			return -1
		}
		if end < len(t) && isWord(c.find[len(c.find)-1]) && isWord(t[end]) {
			return -1
		}
	}
	if c.inner >= 0 {
		s := i - c.inner
		if s >= 0 && s+len(c.repl) <= len(t) && len(c.repl) > len(c.find) {
			same := true
			for k, r := range c.repl {
				if fold(t[s+k]) != fold(r) {
					same = false
					break
				}
			}
			if same {
				return -1
			}
		}
	}
	return end
}

type hit struct {
	Match
	id string
}

func (m *Matcher) find(t []rune) []hit { return m.words(t, m.cutSpans(t)) }

func (m *Matcher) words(t []rune, cuts []span) []hit {
	var out []hit
	for i := 0; i < len(t) || len(cuts) > 0; {
		if len(cuts) > 0 && i >= cuts[0].a {
			c := cuts[0]
			cuts = cuts[1:]
			for len(out) > 0 && out[len(out)-1].End > c.a { // a word fix that ran into it
				out = out[:len(out)-1]
			}
			out = append(out, hit{Match{c.a, c.b, nil}, c.id})
			i = c.b
			continue
		}
		adv := 1
		for _, c := range m.by[fold(t[i])] {
			if end := c.at(t, i); end > i {
				out = append(out, hit{Match{i, end, adapt(t[i:end], c)}, c.rule.ID})
				adv = end - i
				break
			}
		}
		i += adv
	}
	return out
}

// Find returns non-overlapping matches in order.
func (m *Matcher) Find(t []rune) []Match {
	if m.Empty() {
		return nil
	}
	h := m.find(t)
	out := make([]Match, len(h))
	for i := range h {
		out[i] = h[i].Match
	}
	return out
}

func (m *Matcher) Apply(s string) (string, int) {
	if m.Empty() {
		return s, 0
	}
	t := []rune(s)
	ms := m.Find(t)
	if len(ms) == 0 {
		return s, 0
	}
	var b strings.Builder
	p := 0
	for _, x := range ms {
		b.WriteString(string(t[p:x.Start]))
		b.WriteString(string(x.Repl))
		p = x.End
	}
	b.WriteString(string(t[p:]))
	return b.String(), len(ms)
}

func allUpper(t []rune) bool {
	n := 0
	for _, r := range t {
		if unicode.IsLower(r) {
			return false
		}
		if unicode.IsUpper(r) {
			n++
		}
	}
	return n > 1
}

// adapt carries SHOUTING and sentence-start capitals over to the replacement
// when the rule ignores case.
func adapt(got []rune, c *compiled) []rune {
	if c.rule.Case || len(c.repl) == 0 {
		return c.repl
	}
	if allUpper(got) && !allUpper(c.find) {
		return []rune(strings.ToUpper(string(c.repl)))
	}
	if unicode.IsUpper(got[0]) && !unicode.IsUpper(c.find[0]) && unicode.IsLower(c.repl[0]) {
		out := append([]rune{}, c.repl...)
		out[0] = unicode.ToUpper(out[0])
		return out
	}
	return c.repl
}
