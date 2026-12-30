package epub

import (
	"crypto/sha1"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"

	"golang.org/x/net/html"

	"tezreader/pdf"
)

/* Comparing two copies of a novel, to find the chapters that only one has. */

// Unit is one chapter: a file of the book, or a part of one that holds several.
type Unit struct {
	Ch, From, To int // file, and its paragraphs when it is only a part
	Part         bool
	Title        string
	Letters      int // length of the text without its title
	Vol          int // 0 when the title does not say
	Num          float64
	HasNum       bool
	Named        bool   // it stands in the table of contents or has a heading
	start, all   string // of the text: how it begins, and all of it
	empty        bool
}

// Chapters lists what a book holds.
func (b *Book) Chapters() []Unit {
	docs := make([][]Unit, len(b.Spine))
	name := map[int]string{}
	if !b.NoTOC {
		for _, t := range b.TOC {
			old, have := name[t.Ch]
			// A volume and its first chapter can share a file.
			if !have || volume.MatchString(old) && !volume.MatchString(t.Title) {
				name[t.Ch] = t.Title
			}
		}
	}
	each(len(docs), func(i int) { docs[i] = b.units(i, name[i]) })
	return slices.Concat(docs...)
}

func each(n int, f func(int)) {
	var wg sync.WaitGroup
	var next atomic.Int64
	for range runtime.NumCPU() {
		wg.Go(func() {
			for i := int(next.Add(1)) - 1; i < n; i = int(next.Add(1)) - 1 {
				f(i)
			}
		})
	}
	wg.Wait()
}

func (b *Book) units(ch int, name string) []Unit {
	data, err := b.Read(b.Spine[ch].Path)
	if err != nil {
		return []Unit{{Ch: ch, Title: name, empty: true}}
	}
	doc, err := ParseHTML(data)
	if err != nil {
		return []Unit{{Ch: ch, Title: name, empty: true}}
	}
	s := scanDoc(doc, ch)
	bl := Blocks(doc)
	text := make([]string, len(bl))
	for i, n := range bl {
		text[i] = Squash(Text(n))
	}
	var nums []mark
	for _, m := range s.marks {
		if _, _, ok := ChapterNumber(m.Title); ok && m.num && !(volume.MatchString(m.Title) && !chapterWord.MatchString(m.Title)) {
			nums = append(nums, m)
		}
	}
	make1 := func(title string, from, to int) Unit {
		u := Unit{Ch: ch, From: from, To: to, Title: title, Named: title != ""}
		u.Vol, u.Num, u.HasNum = ChapterNumber(title)
		u.fingerprint(text[from:to])
		u.empty = u.Letters == 0 && !s.images
		return u
	}
	if len(nums) >= 2 {
		var out []Unit
		for i, m := range nums {
			from, to := m.Block, len(bl)
			if i == 0 {
				from = 0
			}
			if i+1 < len(nums) {
				to = nums[i+1].Block
			}
			u := make1(m.Title, from, to)
			u.Part = true
			out = append(out, u)
		}
		return out
	}
	u := make1(name, 0, len(bl))
	if len(s.marks) > 0 {
		m := s.marks[0]
		if len(nums) > 0 {
			m = nums[0]
		}
		if u.Title == "" {
			u.Title, u.Named = m.Title, true
		}
		if vol, n, ok := ChapterNumber(m.Title); ok && !u.HasNum {
			u.Num, u.HasNum = n, true
			if u.Vol == 0 {
				u.Vol = vol
			}
		}
	}
	if u.Title == "" {
		u.Title = s.first
	}
	return []Unit{u}
}

// fingerprint notes what the text says, whatever its layout and punctuation.
func (u *Unit) fingerprint(text []string) {
	title := letters(u.Title)
	var o strings.Builder
	for i, t := range text {
		l := letters(t)
		if i < 4 && l != "" && len(l) <= 160 && (strings.Contains(title, l) || title != "" && strings.Contains(l, title) || pdf.Chapter.MatchString(t)) {
			continue // the title itself
		}
		o.WriteString(l)
	}
	s := o.String()
	u.Letters = len([]rune(s))
	if u.Letters >= 60 {
		r := []rune(s)
		h := sha1.Sum([]byte(string(r[:min(400, len(r))])))
		u.start = string(h[:])
	}
	h := sha1.Sum([]byte(s))
	u.all = string(h[:])
}

func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

/* ---------- numbers ---------- */

var (
	chapterWord = regexp.MustCompile(`(?i)(?:\b(?:chapter|chap|ch|episode|ep|cap[ií]tulo|cap|chapitre|kapitel|capitolo)\b|глава|अध्याय|第\s*[0-9零〇一二三四五六七八九十百千万两]+\s*[章回节節話话])`)
	chapterNum  = regexp.MustCompile(`(?i)(?:\b(?:chapter|chap|ch|episode|ep|cap[ií]tulo|cap|chapitre|kapitel|capitolo)|глава|अध्याय)[\s.:#№_-]*([0-9]+(?:\.[0-9]+)?|[ivxlc]+\b|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve)`)
	hanNum      = regexp.MustCompile(`第\s*([0-9零〇一二三四五六七八九十百千万两]+)\s*[章回节節話话]`)
	hanVol      = regexp.MustCompile(`第\s*([0-9零〇一二三四五六七八九十百千万两]+)\s*[卷部]`)
	volNum      = regexp.MustCompile(`(?i)\b(?:volume|vol|book|tome|band)[\s.:#_-]*([0-9]+|[ivxlc]+\b|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve)`)
	leadNum     = regexp.MustCompile(`^[\s#(\[]*([0-9]+(?:\.[0-9]+)?)(?:[\s.:)\]–—-]|$)`)
	wordNum     = strings.Fields("zero one two three four five six seven eight nine ten eleven twelve")
)

// ChapterNumber reads the volume and chapter from a title.
func ChapterNumber(title string) (vol int, num float64, ok bool) {
	s := strings.Map(func(r rune) rune {
		if r > '9' && unicode.IsDigit(r) { // digits of other scripts, such as २
			for d := rune(0); d < 10; d++ {
				if !unicode.IsDigit(r - d - 1) {
					return '0' + d
				}
			}
		}
		return r
	}, title)
	if m := volNum.FindStringSubmatch(s); m != nil {
		v, _ := number(m[1])
		vol = int(v)
	} else if m := hanVol.FindStringSubmatch(s); m != nil {
		v, _ := number(m[1])
		vol = int(v)
	}
	for _, re := range []*regexp.Regexp{chapterNum, hanNum, leadNum} {
		if m := re.FindStringSubmatch(s); m != nil {
			if num, ok = number(m[1]); ok {
				return
			}
		}
	}
	return
}

func number(s string) (float64, bool) {
	s = strings.ToLower(s)
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f, f < 1e6
	}
	if i := slices.Index(wordNum, s); i >= 0 {
		return float64(i), true
	}
	if strings.Trim(s, "ivxlc") == "" {
		val := map[byte]int{'i': 1, 'v': 5, 'x': 10, 'l': 50, 'c': 100}
		n := 0
		for i := range len(s) {
			if i+1 < len(s) && val[s[i]] < val[s[i+1]] {
				n -= val[s[i]]
			} else {
				n += val[s[i]]
			}
		}
		return float64(n), n > 0
	}
	total, part, digit := 0, 0, 0
	for _, r := range s {
		if d := strings.IndexRune("零一二三四五六七八九", r); d >= 0 {
			digit = digit*10 + d/3
			continue
		}
		switch r {
		case '〇':
			digit *= 10
		case '两':
			digit = 2
		case '十', '百', '千':
			part += max(digit, 1) * map[rune]int{'十': 10, '百': 100, '千': 1000}[r]
			digit = 0
		case '万':
			total, part, digit = (part+digit)*10000, 0, 0
		default:
			if r < '0' || r > '9' {
				return 0, false
			}
			digit = digit*10 + int(r-'0')
		}
	}
	return float64(total + part + digit), true
}

/* ---------- the comparison ---------- */

// What a chapter of the other copy is to the book.
const (
	StateNew     = "new"
	StateHave    = "have"
	StateChanged = "changed" // the book has it, with other text
	StateExtra   = "extra"   // a title page, a notice or the like
)

type Found struct {
	Unit
	State string
	Old   int // the file of the book that holds it, or -1
	After int // for a new one: the file of the book it follows, or -1
	Cont  int // it goes on from this one, or -1
}

type Compared struct {
	List    []Found
	Text    int  // matched by what they say
	Name    int  // matched by title
	Number  int  // matched by number alone
	FarFrom bool // first new number is not the next one
	Last    float64
	Next    float64
}

type spot struct {
	vol int
	num float64
}

func (a spot) less(b spot) bool { return a.vol < b.vol || a.vol == b.vol && a.num < b.num }

// spots numbers the chapters. Volumes count only when chapter numbers repeat.
func spots(l []Unit, vols bool) []spot {
	out := make([]spot, len(l))
	vol, last := 1, -1.0
	for i, u := range l {
		if !u.HasNum {
			continue
		}
		if vols {
			if u.Vol > 0 {
				vol = u.Vol
			} else if u.Num < last && u.Num <= 2 {
				vol++
			}
			last = u.Num
			out[i] = spot{vol, u.Num}
		} else {
			out[i] = spot{0, u.Num}
		}
	}
	return out
}

// Repeats reports whether chapter numbers start again in each volume.
func Repeats(l []Unit) bool { return repeats(l) }

func repeats(l []Unit) bool {
	seen, n, twice := map[float64]string{}, 0, 0
	for _, u := range l {
		if u.HasNum {
			n++
			if t, ok := seen[u.Num]; ok && t != letters(u.Title) {
				twice++
			}
			seen[u.Num] = letters(u.Title)
		}
	}
	return twice > 2 && twice*20 > n
}

// TitleUnits stands for chapters of which only the titles are known.
func TitleUnits(titles []string) []Unit {
	out := make([]Unit, len(titles))
	for i, t := range titles {
		out[i] = Unit{Ch: i, Title: Squash(t), Named: true}
		out[i].Vol, out[i].Num, out[i].HasNum = ChapterNumber(t)
	}
	return out
}

// Where finds the place of a chapter by its number: the file it follows, and
// the file that already has this number, or -1.
func Where(old []Unit, title string) (after, same int, ok bool) {
	_, num, has := ChapterNumber(title)
	if !has || repeats(old) {
		return -1, -1, false
	}
	after, same = -1, -1
	for _, u := range old {
		switch {
		case !u.HasNum:
		case num < u.Num && !ok:
			after, ok = u.Ch-1, true
			if u.From > 0 {
				after = u.Ch
			}
		case num == u.Num && same < 0:
			same = u.Ch
		}
		if !ok {
			after = u.Ch
		}
	}
	return after, same, true
}

var frontPage = regexp.MustCompile(`(?i)^\W*(cover( page)?|title( page)?|half.?title|(table of )?contents|index|copyright.*|about.*|also by.*|credits?|information|info|dedication|acknowledge?ments?|newsletter.*|synopsis|summary|description|advert.*|thank you.*|start|landmarks|目录|封面)\W*$`)

// generic is a title that many chapters could have.
func generic(t string) bool {
	return t == "" || strings.Trim(chapterWord.ReplaceAllString(t, ""), "0123456789 .:-–—#ivxlcIVXLC") == "" || strings.HasPrefix(t, "Section ")
}

// Compare finds which chapters of a longer copy are not in the book.
func Compare(old, other []Unit) (c Compared) {
	vols := repeats(old) || repeats(other)
	so, sn := spots(old, vols), spots(other, vols)
	byStart, byTitle, byNum := map[string]int{}, map[string]int{}, map[spot]int{}
	for i, u := range old {
		if u.start != "" {
			if _, two := byStart[u.start]; !two {
				byStart[u.start] = i
			}
		}
		if t := letters(u.Title); !generic(u.Title) {
			if _, two := byTitle[t]; two {
				byTitle[t] = -1
			} else {
				byTitle[t] = i
			}
		}
		if u.HasNum {
			if _, two := byNum[so[i]]; !two {
				byNum[so[i]] = i
			}
		}
	}
	first, numbered := len(other), 0
	for i, u := range other {
		if u.HasNum {
			first = min(first, i)
			numbered++
		}
	}
	oldNums := len(byNum)
	c.List = make([]Found, len(other))
	prevNum := -1 // the last chapter that others can go on from
	for i, u := range other {
		f := Found{Unit: u, State: StateNew, Old: -1, After: -1, Cont: -1}
		at, seen := byStart[u.start]
		how := &c.Text
		if u.start == "" || !seen {
			if at, seen = byTitle[letters(u.Title)]; !seen || at < 0 || generic(u.Title) || u.HasNum && old[at].HasNum && so[at] != sn[i] {
				seen = false
			}
			how = &c.Name
		}
		if !seen && u.HasNum {
			at, seen = byNum[sn[i]]
			how = &c.Number
		}
		switch {
		case seen:
			*how++
			f.Old = old[at].Ch
			f.State = StateHave
			if u.Letters > 0 && u.all != old[at].all && old[at].Letters > 0 {
				f.State = StateChanged
			}
			prevNum = i
		case u.empty:
			f.State = StateExtra
		case !u.Named && !u.HasNum && prevNum >= 0 && numbered > 1:
			f.Cont = prevNum
			f.State, f.Old = c.List[prevNum].State, c.List[prevNum].Old
			if f.State != StateNew {
				f.State = StateHave
			}
		case !u.HasNum && (frontPage.MatchString(u.Title) || i < first && numbered > 1 && u.Letters < 1500 && u.all != ""):
			f.State = StateExtra
		default:
			prevNum = i
		}
		c.List[i] = f
	}
	// Where the new ones go.
	end := -1
	for _, u := range old {
		end = max(end, u.Ch)
	}
	prev, moved := -1, false
	open := -1 // the first one of a row that has nothing before it to go by
	settle := func(i, after int) {
		for ; open >= 0 && open < i; open++ {
			if f := &c.List[open]; f.State != StateHave {
				f.After = after
			}
		}
		open = -1
	}
	for i := range c.List {
		f := &c.List[i]
		if f.Old >= 0 {
			settle(i, f.Old-1)
			prev, moved = f.Old, true
			continue
		}
		if f.State == StateHave {
			continue
		}
		switch {
		case f.Cont >= 0:
			f.After = c.List[f.Cont].After
		case f.HasNum && oldNums > 0:
			f.After = end
			for k, u := range old {
				if u.HasNum && sn[i].less(so[k]) {
					f.After = u.Ch - 1
					if u.From > 0 { // in the middle of a file: after it
						f.After = u.Ch
					}
					break
				}
			}
			settle(i, f.After)
		case open >= 0:
			continue
		case moved || prev >= 0:
			f.After = prev
		case f.State == StateExtra:
			f.After = -1
		default:
			f.After, open = end, i
			continue
		}
		prev = f.After
	}
	settle(len(c.List), end)
	// Is something missing between the end of the book and the first new one?
	last, next, have := spot{}, spot{}, false
	for i, u := range old {
		if u.HasNum && last.less(so[i]) {
			last = so[i]
		}
	}
	for i, f := range c.List {
		if f.State == StateNew && f.HasNum && f.After == end && last.less(sn[i]) && (!have || sn[i].less(next)) {
			next, have = sn[i], true
		}
	}
	if have && oldNums > 0 && last.vol == next.vol && next.num > last.num+1 {
		c.FarFrom, c.Last, c.Next = true, last.num, next.num
	}
	return c
}

// Gaps says which chapters a novel lacks, going by the numbers in its titles,
// such as "Chapters 1 to 10 are missing", or "" when nothing seems to be.
// early leaves out the ones before the first.
func Gaps(titles []string, early bool) string {
	l := TitleUnits(titles)
	if repeats(l) {
		return ""
	}
	have, n := map[int]bool{}, 0
	first, last := 1<<30, 0
	for _, u := range l {
		if !u.HasNum || u.Num < 1 {
			continue
		}
		k := int(u.Num)
		if u.Vol > 0 && u.Num < 3 && n > 3 { // counts from one again
			return ""
		}
		n++
		have[k] = true
		if m := spanNum.FindStringSubmatch(u.Title); m != nil { // "Chapter 5-7"
			if to, _ := strconv.Atoi(m[1]); to > k && to < k+20 {
				for ; k <= to; k++ {
					have[k] = true
				}
				k = to
			}
		}
		first, last = min(first, int(u.Num)), max(last, k)
	}
	if n < 3 || n*2 < len(l) || last > 20000 {
		return ""
	}
	var runs [][2]int
	if first > 1 && early {
		runs = append(runs, [2]int{1, first - 1})
	}
	for k := first; k < last; k++ {
		if have[k] {
			continue
		}
		to := k
		for !have[to+1] {
			to++
		}
		if to > k { // a single number is often just skipped by the writer
			runs = append(runs, [2]int{k, to})
		}
		k = to
	}
	if len(runs) == 0 || len(runs)*3 > n {
		return ""
	}
	var o []string
	more := 0
	for i, r := range runs {
		if i > 2 {
			more += r[1] - r[0] + 1
		} else if r[0] == r[1] {
			o = append(o, strconv.Itoa(r[0]))
		} else {
			o = append(o, strconv.Itoa(r[0])+" to "+strconv.Itoa(r[1]))
		}
	}
	s := o[0]
	switch {
	case more > 0:
		s = strings.Join(o, ", ") + " and " + strconv.Itoa(more) + " more"
	case len(o) > 1:
		s = strings.Join(o[:len(o)-1], ", ") + " and " + o[len(o)-1]
	case runs[0][0] == runs[0][1]:
		return "Chapter " + s + " is missing"
	}
	return "Chapters " + s + " are missing"
}

var spanNum = regexp.MustCompile(`[0-9]\s*[-–~&]\s*([0-9]+)`)

// TextUnit is one chapter of which the title and the paragraphs are known.
func TextUnit(title string, paragraphs []string) Unit {
	u := TitleUnits([]string{title})[0]
	u.fingerprint(paragraphs)
	return u
}

// SameTitle reports whether two names of novels share an important word.
func SameTitle(a, b string) bool {
	words := func(s string) (out []string) {
		for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) }) {
			if len([]rune(w)) > 3 || w[0] >= 0x80 {
				out = append(out, w)
			}
		}
		return
	}
	x, y := words(a), words(b)
	if len(x) == 0 || len(y) == 0 {
		return true // nothing to go by
	}
	return slices.ContainsFunc(x, func(w string) bool { return slices.Contains(y, w) })
}

// only leaves paragraphs from up to to in a page.
func only(doc *html.Node, from, to int) {
	for i, n := range Blocks(doc) {
		if (i < from || i >= to) && n.Parent != nil && n.Data != "body" {
			n.Parent.RemoveChild(n)
		}
	}
}
