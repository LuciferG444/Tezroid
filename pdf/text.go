package pdf

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/klippa-app/go-pdfium/responses"
)

func wide(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) || r >= 0x3000 && r <= 0x303f || r >= 0xff00 && r <= 0xffef
}

// spaced reports whether two pieces of text need a space between them.
func spaced(a, b string) bool {
	x, _ := utf8.DecodeLastRuneInString(a)
	y, _ := utf8.DecodeRuneInString(b)
	return a != "" && b != "" && !unicode.IsSpace(x) && !unicode.IsSpace(y) && !(wide(x) && wide(y))
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == 2 || r == 0xad: // a hyphen at the end of a line
			return 0xad
		case r == '\n' || r == '\r' || r == '\t' || r == 0xa0:
			return ' '
		case unicode.IsControl(r) || r == unicode.ReplacementChar || r == 0xfffe || r == 0xffff:
			return -1
		}
		return r
	}, s)
}

// twice takes the letters off the end of a that b starts with. Where two runs
// overlap, as in "T" and "The" with tight spacing, both name the shared letters.
func twice(a, b string) string {
	r, n := []rune(a), []rune(b)
	for k := min(3, len(r), len(n)); k > 0; k-- {
		if string(r[len(r)-k:]) == string(n[:k]) && strings.TrimSpace(string(n[:k])) != "" {
			return string(r[:len(r)-k])
		}
	}
	return a
}

// toLines joins the runs of one printed line, which break wherever the font
// changes, and flips distances to count from the top of the page.
func toLines(page int, h float64, rects []*responses.GetPageTextStructuredRect) []line {
	var out []line
	weight := map[float64]int{}
	flush := func() {
		if len(out) == 0 {
			return
		}
		l := &out[len(out)-1]
		best := 0
		for s, n := range weight {
			if n > best || n == best && s > l.size {
				best, l.size = n, s
			}
		}
		clear(weight)
		var b strings.Builder
		for _, s := range l.spans {
			b.WriteString(s.text)
		}
		if l.text = strings.TrimSpace(b.String()); l.text == "" {
			out = out[:len(out)-1]
		}
	}
	right := 0.0 // where the last run ends
	for _, r := range rects {
		t := clean(r.Text)
		q := line{page: page, l: r.PointPosition.Left, r: r.PointPosition.Right, t: h - r.PointPosition.Top, b: h - r.PointPosition.Bottom}
		if t == "" || strings.TrimSpace(t) == "" && len(out) == 0 {
			continue
		}
		sp := span{text: t}
		size := q.b - q.t
		if f := r.FontInformation; f != nil {
			if size = f.RenderedSize; size < 2 {
				size = q.b - q.t
			}
			n := strings.ToLower(f.Name)
			sp.bold = f.Weight >= 600 || strings.Contains(n, "bold") || strings.Contains(n, "black") || strings.Contains(n, "heavy")
			sp.italic = f.Flags&64 != 0 || strings.Contains(n, "italic") || strings.Contains(n, "oblique")
		}
		size = math.Round(size*2) / 2
		n := len([]rune(strings.TrimSpace(t)))
		if len(out) > 0 {
			o := &out[len(out)-1]
			over := min(o.b, q.b) - max(o.t, q.t)
			if over >= .5*min(o.b-o.t, q.b-q.t) && q.l > o.r-size && q.l-o.r < 3*size || strings.TrimSpace(t) == "" {
				if q.l < right && over > 0 {
					last := &o.spans[len(o.spans)-1]
					last.text = twice(last.text, t)
				}
				if last := o.spans[len(o.spans)-1].text; q.l-o.r > .18*size && spaced(last, t) {
					sp.text = " " + t
				}
				if strings.TrimSpace(t) != "" {
					o.r, o.t, o.b = max(o.r, q.r), min(o.t, q.t), max(o.b, q.b)
				}
				right = q.r
				o.spans = append(o.spans, sp)
				weight[size] += n
				continue
			}
			flush()
		}
		right = q.r
		q.spans = []span{sp}
		out = append(out, q)
		weight[size] += n
	}
	flush()
	return order(out)
}

// order sorts the lines of a one-column page from top to bottom. Pages with
// columns keep the order in the file, which goes down one column at a time.
func order(l []line) []line {
	side := 0
	for i := range l {
		for k := i + 1; k < len(l); k++ {
			if min(l[i].b, l[k].b)-max(l[i].t, l[k].t) > .5*min(l[i].b-l[i].t, l[k].b-l[k].t) {
				side++
				break
			}
		}
	}
	if side*4 <= len(l) {
		sort.SliceStable(l, func(i, k int) bool { return l[i].t < l[k].t })
	}
	return l
}

var (
	Chapter  = regexp.MustCompile(`(?i)^\s*((chapter|volume|book|part|episode|act)\s+([0-9]+|[ivxlc]+|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve)\b.{0,90}|(prologue|epilogue|afterword|foreword|introduction|interlude)\b.{0,60}|第\s*[0-9零〇一二三四五六七八九十百千万两]+\s*[章回节卷話话].{0,60})$`)
	leader   = regexp.MustCompile(`(\.{3,}|…|\s{2,}|(\. ){3,})\s*[0-9]+\s*$`)
	number   = regexp.MustCompile(`(?i)^[\s\-–—|•·]*(page\s+)?([0-9]{1,5}|[ivxlc]{1,7})(\s*(of|/)\s*[0-9]+)?[\s\-–—|•·]*$`)
	edgeNum  = regexp.MustCompile(`^[0-9]+\s+|\s+[0-9]+$`)
	pageOf   = regexp.MustCompile(`(?i)\s*(page\s+)?[0-9]+\s*(of|/)\s*[0-9]+\s*$`)
	finished = regexp.MustCompile(`[.!?…。！？:;"”’」』)\]*~—]\s*$`)
)

// style holds what is normal in this document.
type style struct {
	size, pitch float64
	words       map[string]bool // lower case, to rejoin divided words
}

func mode(m map[float64]int) float64 {
	best, at := 0, 0.0
	for k, n := range m {
		if n > best || n == best && k < at {
			best, at = n, k
		}
	}
	return at
}

// dropRunning removes page numbers and the titles printed on every page.
func dropRunning(d *doc, body float64) {
	type key struct {
		s string
		y int
	}
	of := func(l line) (key, bool) {
		y := int(math.Round(l.t / 4))
		if number.MatchString(l.text) {
			return key{"#", 0}, true
		}
		if Chapter.MatchString(l.text) { // "Chapter 5" and "Chapter 6" are not the same line
			return key{strings.ToLower(l.text), y}, false
		}
		return key{strings.ToLower(edgeNum.ReplaceAllString(pageOf.ReplaceAllString(l.text, ""), "")), y}, false
	}
	// The outer lines of a page, from each edge.
	edge := func(p page) (at []int) {
		idx := []int{}
		for i, l := range p.lines {
			if l.img == nil {
				idx = append(idx, i)
			}
		}
		sort.SliceStable(idx, func(a, b int) bool { return p.lines[idx[a]].t < p.lines[idx[b]].t })
		for k, i := range idx {
			if l := p.lines[i]; k < 2 && l.t < .16*p.h || k >= len(idx)-2 && l.b > .84*p.h {
				at = append(at, i)
			}
		}
		return
	}
	seen := map[key]int{}
	for _, p := range d.pages {
		for _, i := range edge(p) {
			k, _ := of(p.lines[i])
			seen[k]++
			if k.s != "#" { // the same place can round either way
				seen[key{k.s, k.y + 1}]++
				seen[key{k.s, k.y - 1}]++
			}
		}
	}
	for pi := range d.pages {
		p := &d.pages[pi]
		drop := map[int]bool{}
		for _, i := range edge(*p) {
			l := p.lines[i]
			k, num := of(l)
			big := l.size > 1.15*body
			if seen[k] >= 3 && !(big && (num || Chapter.MatchString(l.text) || seen[k] < len(d.pages)/4)) {
				drop[i] = true
			}
		}
		if len(drop) == 0 {
			continue
		}
		keep := p.lines[:0:0]
		for i, l := range p.lines {
			if !drop[i] {
				keep = append(keep, l)
			}
		}
		p.lines = keep
	}
}

func (d *doc) measure() style {
	s := style{words: map[string]bool{}}
	sizes := map[float64]int{}
	for _, p := range d.pages {
		for _, l := range p.lines {
			if l.img == nil {
				sizes[l.size] += len([]rune(l.text))
			}
		}
	}
	s.size = mode(sizes)
	pitch := map[float64]int{}
	for _, p := range d.pages {
		for i, l := range p.lines {
			for _, w := range strings.FieldsFunc(l.text, func(r rune) bool { return !unicode.IsLetter(r) && r != '-' && r != '\'' && r != '’' }) {
				s.words[strings.ToLower(w)] = true
			}
			if i > 0 && l.img == nil && p.lines[i-1].img == nil && l.size == s.size && p.lines[i-1].size == s.size {
				if g := l.t - p.lines[i-1].t; g > .5*s.size && g < 4*s.size {
					pitch[math.Round(g*2)/2]++
				}
			}
		}
	}
	if s.pitch = mode(pitch); s.pitch == 0 {
		s.pitch = 1.3 * s.size
	}
	return s
}

// column is the text area a line sits in.
type column struct{ l, r float64 }

func columns(p page, size float64) func(line) column {
	var at [2]column
	two := false
	for i, a := range p.lines {
		for _, b := range p.lines[i+1:] {
			if a.img == nil && b.img == nil && a.size == size && b.size == size && min(a.b, b.b)-max(a.t, b.t) > .3*size && (a.r < b.l || b.r < a.l) && a.r-a.l < .55*p.w && b.r-b.l < .55*p.w && a.r-a.l > .2*p.w && b.r-b.l > .2*p.w {
				two = true
			}
		}
	}
	side := func(l line) int {
		if two && (l.l+l.r)/2 > p.w/2 {
			return 1
		}
		return 0
	}
	for k := range at {
		lefts, rights := map[float64]int{}, []float64{}
		for _, l := range p.lines {
			if l.img == nil && side(l) == k && math.Abs(l.size-size) < 1 {
				lefts[math.Round(l.l)]++
				rights = append(rights, l.r)
			}
		}
		if len(rights) == 0 {
			at[k] = column{.1 * p.w, .9 * p.w}
			continue
		}
		sort.Float64s(rights)
		at[k] = column{mode(lefts), rights[(len(rights)-1)*95/100]}
		// Short pages of dialogue are mostly indented lines: the margin is the
		// leftmost place that is used more than by chance.
		for x, n := range lefts {
			if x < at[k].l && n*8 >= len(rights) {
				at[k].l = x
			}
		}
	}
	return func(l line) column { return at[side(l)] }
}

type para struct {
	page    int
	first   int // number of the first line in the whole document
	heading bool
	spans   []span
	img     []byte
}

func (p para) text() string {
	var b strings.Builder
	for _, s := range p.spans {
		b.WriteString(s.text)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func bold(l line) bool {
	for _, s := range l.spans {
		if !s.bold && strings.TrimSpace(s.text) != "" {
			return false
		}
	}
	return true
}

func firstWord(s string) string {
	if r, _ := utf8.DecodeRuneInString(s); wide(r) {
		return string(r)
	}
	w, _, _ := strings.Cut(s, " ")
	return w
}

// paragraphs puts the printed lines back together.
func (d *doc) paragraphs() ([]para, style) {
	sizes := map[float64]int{}
	for _, p := range d.pages {
		for _, l := range p.lines {
			sizes[l.size] += len([]rune(l.text))
		}
	}
	dropRunning(d, mode(sizes))
	st := d.measure()
	var out []para
	var prev *line
	var pc column
	prevIn, n := false, 0
	for pi := range d.pages {
		p := d.pages[pi]
		col := columns(p, st.size)
		heads := 0
		for _, l := range p.lines {
			if Chapter.MatchString(l.text) {
				heads++
			}
		}
		for i := range p.lines {
			l := &p.lines[i]
			n++
			if l.img != nil {
				out = append(out, para{page: pi, first: n, img: l.img})
				continue // a sentence can go on after a picture
			}
			c := col(*l)
			short := len([]rune(l.text)) < 100
			named := heads < 4 && Chapter.MatchString(l.text) && !leader.MatchString(l.text) && !strings.HasSuffix(l.text, ".")
			head := short && (l.size >= 1.18*st.size || named && (bold(*l) || l.size > st.size || l.r < c.r-.1*(c.r-c.l)) || bold(*l) && l.r < c.r-.15*(c.r-c.l) && l.size >= st.size && centered(*l, c))
			in := l.l > c.l+.6*st.size
			fresh := prev == nil || len(out) == 0
			cur := -1
			for k := len(out) - 1; k >= 0 && cur < 0; k-- {
				if out[k].img == nil {
					cur = k
				}
			}
			if cur < 0 {
				fresh = true
			}
			if !fresh {
				same := prev.page == l.page && l.t > prev.t
				gap := l.t - prev.t
				w := float64(utf8.RuneCountInString(firstWord(l.text))) / float64(max(utf8.RuneCountInString(l.text), 1)) * (l.r - l.l)
				ended := prev.r+w+.3*st.size < pc.r-.6*st.size // the next word would have fitted
				switch {
				case head != out[cur].heading:
					fresh = true
				case head:
					fresh = !same || math.Abs(l.size-prev.size) > 1 || gap > 2*l.size
				case same && gap > 1.45*st.pitch:
					fresh = true
				case math.Abs(l.size-prev.size) > 1.5:
					fresh = true
				case in && !prevIn:
					fresh = true
				case in && prevIn && math.Abs((l.l-c.l)-(prev.l-pc.l)) > 2:
					fresh = true
				case ended && (finished.MatchString(prev.text) || same || in):
					fresh = true
				}
			}
			if fresh {
				out = append(out, para{page: pi, first: n, heading: head, spans: trimmed(l.spans)})
			} else {
				out[cur].spans = join(out[cur].spans, trimmed(l.spans), st.words)
			}
			prev, pc, prevIn = l, c, in
		}
	}
	for i := range out {
		for k := range out[i].spans {
			out[i].spans[k].text = strings.ReplaceAll(out[i].spans[k].text, "\u00ad", "-")
		}
	}
	return out, st
}

func centered(l line, c column) bool {
	return math.Abs((l.l-c.l)-(c.r-l.r)) < .1*(c.r-c.l) && l.l > c.l+5
}

func trimmed(s []span) []span {
	s = append([]span{}, s...)
	s[0].text = strings.TrimLeft(s[0].text, " ")
	s[len(s)-1].text = strings.TrimRight(s[len(s)-1].text, " ")
	return s
}

// join adds a line to a paragraph and undoes a word divided at the line end.
func join(a, b []span, words map[string]bool) []span {
	last := &a[len(a)-1]
	r, size := utf8.DecodeLastRuneInString(last.text)
	next, _ := utf8.DecodeRuneInString(b[0].text)
	switch {
	case (r == '-' || r == 0xad || r == '\u2010') && unicode.IsLetter(next):
		head := last.text[:len(last.text)-size]
		letter := func(r rune) bool { return !unicode.IsLetter(r) && r != '-' }
		x := head[strings.LastIndexFunc(head, letter)+1:]
		y := b[0].text
		if i := strings.IndexFunc(y, letter); i >= 0 {
			y = y[:i]
		}
		whole, parted := strings.ToLower(x+y), strings.ToLower(x+"-"+y)
		if unicode.IsLower(next) && x != "" && (words[whole] || !words[parted] && !strings.Contains(x, "-")) {
			last.text = head
		} else {
			last.text = head + "-"
		}
	case spaced(last.text, b[0].text) && !strings.HasSuffix(last.text, "—"):
		last.text += " "
	}
	return append(a, b...)
}
