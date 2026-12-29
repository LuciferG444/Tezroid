// Package cast works out who speaks each line of a novel, so a narrator can
// change voices. It reads punctuation and phrases such as "said Lin Feng". It
// is a guess: anything the reader corrects wins over it.
package cast

import (
	"runtime"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Seg is a stretch of a paragraph read in one voice.
type Seg struct {
	Text   string `json:"t"`
	Speech bool   `json:"s,omitempty"`
	Who    string `json:"w,omitempty"`
	Gender string `json:"g,omitempty"` // "m", "f" or empty when unknown
}

// Person is a character who speaks.
type Person struct {
	Name   string `json:"name"`
	Lines  int    `json:"lines"` // lines with the name written beside them
	Gender string `json:"gender"`
}

// Cast is what one pass over a novel found.
type Cast struct {
	People []Person
	gender map[string]string
	alias  map[string]string // short form to full name
	known  map[string]bool
	first  map[string]bool // first words of known names, to skip most lookups
}

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var verbs = set(`said says asked asks replied replies answered answers shouted shouts yelled yells whispered whispers muttered mutters murmured murmurs
	cried cries exclaimed exclaims screamed screams roared roars growled growls snapped snaps sneered sneers scoffed laughed laughs chuckled chuckles giggled
	sighed sighs snorted groaned hissed declared announced added continued explained responded retorted remarked commented demanded ordered commanded
	called inquired questioned begged pleaded warned insisted suggested agreed interrupted stammered stuttered mumbled grumbled complained joked teased
	spoke began repeated urged admitted confessed promised protested boasted bellowed barked cursed gasped wondered thought mused reminded concluded
	spat coughed sobbed wailed cooed drawled smiled grinned nodded frowned smirked quipped observed returned ejaculated rejoined`)

// Capitalized words that start sentences or name no one in particular.
var notNames = set(`I He She They We You It This That These Those There Here The A An And But Or So If When While After Before Then Now As At In On By To From
	For With Without Of Not No Yes Yet Still Even Just Only Although Though Because Since Until Once What Who Why How Where Which Whose Everyone Everybody
	Someone Somebody Anyone Nobody One Two Three Both All Some Many Most Several Each Every Another Other Others His Her Hers Him Their Its My Your Our
	Chapter Part Book Volume Oh Ah Hmm Hey Well Okay Please Sorry Thanks Hello Good Seeing Hearing Looking Upon Finally Suddenly However Instead Perhaps
	Maybe Meanwhile Later Soon Again Also Next First Second Third Last God Heaven Heavens Monday Tuesday Wednesday Thursday Friday Saturday Sunday
	January February March April June July August September October November December Mr Mrs Ms Miss Dr Sir Madam`)

var titles = map[string]string{
	"Mr": "m", "Sir": "m", "Lord": "m", "King": "m", "Prince": "m", "Uncle": "m", "Father": "m", "Brother": "m", "Grandpa": "m", "Grandfather": "m", "Emperor": "m", "Duke": "m",
	"Mrs": "f", "Ms": "f", "Miss": "f", "Lady": "f", "Queen": "f", "Princess": "f", "Aunt": "f", "Mother": "f", "Sister": "f", "Grandma": "f", "Grandmother": "f", "Empress": "f", "Madam": "f", "Madame": "f",
	"Dr": "", "Captain": "", "Elder": "", "Master": "", "Doctor": "", "Professor": "", "Young": "", "Old": "", "Senior": "", "Junior": "", "Little": "",
}

var nouns = map[string]string{
	"man": "m", "boy": "m", "father": "m", "brother": "m", "uncle": "m", "grandfather": "m", "king": "m", "prince": "m", "emperor": "m", "husband": "m", "son": "m", "guy": "m", "gentleman": "m", "lord": "m",
	"woman": "f", "girl": "f", "mother": "f", "sister": "f", "aunt": "f", "grandmother": "f", "queen": "f", "princess": "f", "empress": "f", "wife": "f", "daughter": "f", "lady": "f", "maid": "f", "maiden": "f",
}

func pronoun(w string) string {
	switch strings.ToLower(w) {
	case "he", "his", "him", "himself":
		return "m"
	case "she", "her", "hers", "herself":
		return "f"
	}
	return ""
}

/* ---------- splitting a paragraph ---------- */

var closing = map[rune]rune{'“': '”', '「': '」', '『': '』', '«': '»', '"': '"', '”': '”'}

// Split cuts a paragraph at its quotation marks.
func Split(p string) []Seg {
	r := []rune(p)
	var out []Seg
	add := func(a, b int, speech bool) {
		t := strings.TrimSpace(string(r[a:b]))
		if t == "" {
			return
		}
		if n := len(out); n > 0 && !speech && !out[n-1].Speech {
			out[n-1].Text += " " + t
			return
		}
		out = append(out, Seg{Text: t, Speech: speech})
	}
	from := 0
	for i := 0; i < len(r); i++ {
		end, ok := closing[r[i]]
		if !ok || r[i] == '”' && i > 0 && !unicode.IsSpace(r[i-1]) {
			continue
		}
		j := i + 1
		for j < len(r) && r[j] != end {
			j++
		}
		if !spoken(r, from, i, j) {
			i = j // a title or a quoted word stays with the narration
			continue
		}
		add(from, i, false)
		add(i+1, j, true)
		from, i = min(j+1, len(r)), j
	}
	if from < len(r) {
		add(from, len(r), false)
	}
	return out
}

// spoken tells a line of speech from a quoted word such as the "Sword Saint".
func spoken(r []rune, from, open, end int) bool {
	in := strings.TrimSpace(string(r[open+1 : end]))
	if in == "" {
		return false
	}
	before := strings.TrimSpace(string(r[from:open]))
	last := []rune(in)[len([]rune(in))-1]
	if strings.ContainsRune(".,!?…—-~。！？，।॥؟۔", last) || len(strings.Fields(in)) > 6 {
		return true
	}
	if before == "" {
		// Alone on its line it is speech, even with no full stop.
		return end >= len(r)-1 || strings.TrimSpace(string(r[end+1:])) == ""
	}
	return strings.ContainsAny(before[len(before)-1:], ",:") || strings.HasSuffix(before, "，") || strings.HasSuffix(before, "：")
}

/* ---------- words ---------- */

type word struct {
	s    string
	stop bool // followed by the end of a sentence
	cut  bool // followed by any punctuation
}

func words(t string) []word {
	var out []word
	for _, f := range strings.Fields(strings.ReplaceAll(t, "—", " — ")) {
		w := strings.TrimFunc(f, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if w == "" {
			if len(out) > 0 {
				out[len(out)-1].cut = true
			}
			continue
		}
		tail := f[strings.LastIndex(f, w)+len(w):]
		for _, s := range []string{"'s", "’s", "'", "’"} {
			w = strings.TrimSuffix(w, s)
		}
		title := tail == "." && isTitle(w)
		out = append(out, word{w, strings.ContainsAny(tail, ".!?") && !title || strings.Contains(tail, "…"), tail != "" && !title})
	}
	return out
}

func isTitle(w string) bool { _, ok := titles[w]; return ok }

func capital(w string) bool {
	for i, r := range w {
		if i == 0 {
			if !unicode.IsUpper(r) {
				return false
			}
			continue
		}
		return unicode.IsLower(r) || r == '\'' || r == '’' || r == '-'
	}
	return false
}

func nameWord(w string) bool { return capital(w) && (isTitle(w) || !notNames[w]) }

// nameAt reads a name starting at i and returns the index after it.
func nameAt(ws []word, i int) (string, int) {
	j := i
	for j < len(ws) && j-i < 4 && nameWord(ws[j].s) {
		j++
		if ws[j-1].cut {
			break
		}
	}
	return join(ws[i:j]), j
}

// nameBefore reads the name that ends just before i.
func nameBefore(ws []word, i int) string {
	j := i
	for j > 0 && i-j < 4 && nameWord(ws[j-1].s) && (j == i || !ws[j-1].cut) {
		j--
	}
	return join(ws[j:i])
}

func join(ws []word) string {
	var l []string
	real := false
	for _, w := range ws {
		l = append(l, w.s)
		real = real || !notNames[w.s]
	}
	if !real || strings.HasSuffix(l[0], "ly") {
		return ""
	}
	return strings.Join(l, " ")
}

// tag looks for the speaker in the narration beside a line of speech. The
// gender is "m" or "f" for he and she, "M" or "F" for people such as "the girl",
// who are not the last man or woman named.
func tag(ws []word) (who, gender string) {
	for i, w := range ws {
		if !verbs[strings.ToLower(w.s)] {
			continue
		}
		if !w.cut && i+1 < len(ws) { // said Lin Feng, said the old man, said he
			if n, _ := nameAt(ws, i+1); n != "" {
				return n, ""
			}
		}
		k := i // Lin Feng quietly said
		for k > 0 && i-k < 2 && (strings.HasSuffix(ws[k-1].s, "ly") || ws[k-1].s == "then" || ws[k-1].s == "also" || ws[k-1].s == "had") {
			k--
		}
		if n := nameBefore(ws, k); n != "" {
			return n, ""
		}
		if k > 0 {
			l := strings.ToLower(ws[k-1].s)
			if l == "he" || l == "she" {
				return "", pronoun(l)
			}
			if g := nouns[l]; g != "" {
				return "", strings.ToUpper(g)
			}
		}
		if !w.cut && i+1 < len(ws) {
			if l := strings.ToLower(ws[i+1].s); l == "he" || l == "she" {
				return "", pronoun(l)
			}
			for _, x := range ws[i+1 : min(i+5, len(ws))] {
				if g := nouns[strings.ToLower(x.s)]; g != "" {
					return "", strings.ToUpper(g)
				}
				if x.cut {
					break
				}
			}
		}
	}
	return "", ""
}

// sentence returns the first or the last sentence.
func sentence(ws []word, last bool) []word {
	if last {
		for i := len(ws) - 2; i >= 0; i-- {
			if ws[i].stop {
				return ws[i+1:]
			}
		}
		return ws
	}
	for i, w := range ws {
		if w.stop {
			return ws[:i+1]
		}
	}
	return ws
}

/* ---------- a whole novel ---------- */

func each(n int, f func(int)) {
	var wg sync.WaitGroup
	next := make(chan int)
	for range min(runtime.NumCPU(), max(n, 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				f(i)
			}
		}()
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}

// New reads the novel to find who speaks and whether each is a man or a woman.
func New(chapters [][]string) *Cast {
	c := &Cast{gender: map[string]string{}, alias: map[string]string{}, known: map[string]bool{}, first: map[string]bool{}}
	var mu sync.Mutex
	lines := map[string]int{}
	each(len(chapters), func(i int) {
		found := map[string]int{}
		for _, p := range chapters[i] {
			ss := Split(p)
			for k, s := range ss {
				if !s.Speech {
					continue
				}
				if k+1 < len(ss) && !ss[k+1].Speech {
					if n, _ := tag(sentence(words(ss[k+1].Text), false)); n != "" {
						found[n]++
						continue
					}
				}
				if k > 0 && !ss[k-1].Speech {
					if n, _ := tag(sentence(words(ss[k-1].Text), true)); n != "" {
						found[n]++
					}
				}
			}
		}
		mu.Lock()
		for n, k := range found {
			lines[n] += k
		}
		mu.Unlock()
	})
	// "Feng" is Lin Feng, unless two people share the word.
	for n := range lines {
		full := ""
		for m := range lines {
			if m != n && strings.Contains(" "+m+" ", " "+n+" ") {
				if full != "" {
					full = ""
					break
				}
				full = m
			}
		}
		if full != "" && lines[full] > 1 {
			c.alias[n] = full
		}
	}
	for n, k := range lines {
		if a := c.alias[n]; a != "" {
			if b := c.alias[a]; b != "" {
				c.alias[n], a = b, b
			}
			lines[a] += k
			delete(lines, n)
		}
	}
	for n := range lines {
		c.known[n] = true
		c.first[strings.Fields(n)[0]] = true
	}
	for n := range c.alias {
		c.first[strings.Fields(n)[0]] = true
	}

	votes := map[string]int{} // above zero is a man, below zero a woman
	each(len(chapters), func(i int) {
		v := map[string]int{}
		for _, p := range chapters[i] {
			for _, s := range Split(p) {
				if s.Speech {
					continue
				}
				who, left := "", 0
				ws := words(s.Text)
				for k := 0; k < len(ws); k++ {
					if n, e := c.find(ws, k); n != "" {
						who, left, k = n, 2, e-1
						continue
					}
					if who == "" {
						continue
					}
					if g := pronoun(ws[k].s); g != "" {
						if g == "m" {
							v[who]++
						} else {
							v[who]--
						}
						who = "" // later pronouns may be about someone else
						continue
					}
					if ws[k].stop {
						if left--; left == 0 {
							who = ""
						}
					}
				}
			}
		}
		mu.Lock()
		for n, k := range v {
			votes[n] += k
		}
		mu.Unlock()
	})
	for n, k := range lines {
		g := titles[strings.Fields(n)[0]]
		if g == "" && votes[n] > 0 {
			g = "m"
		} else if g == "" && votes[n] < 0 {
			g = "f"
		}
		c.gender[n] = g
		c.People = append(c.People, Person{n, k, g})
	}
	sort.Slice(c.People, func(i, j int) bool {
		a, b := c.People[i], c.People[j]
		return a.Lines > b.Lines || a.Lines == b.Lines && a.Name < b.Name
	})
	return c
}

// find returns the known character named at i and the index after the name.
func (c *Cast) find(ws []word, i int) (string, int) {
	if !c.first[ws[i].s] {
		return "", i
	}
	for n := min(4, len(ws)-i); n > 0; n-- {
		l := make([]string, n)
		for k := range l {
			l[k] = ws[i+k].s
		}
		if f := c.full(strings.Join(l, " ")); c.known[f] {
			return f, i + n
		}
	}
	return "", i
}

func (c *Cast) full(n string) string {
	if a := c.alias[n]; a != "" {
		return a
	}
	return n
}

// Chapter splits each paragraph into voices. fix holds the reader's choices by
// paragraph, and gender their choices by character.
func (c *Cast) Chapter(ps []string, fix map[int]string, gender map[string]string) [][]Seg {
	sex := func(n string) string {
		if g := gender[n]; g != "" {
			return g
		}
		return c.gender[n]
	}
	type voice struct{ who, g string }
	var last, prev voice          // the two people in the current conversation
	recent := map[string]string{} // latest man and woman named
	open := false                 // a speech that carries on in the next paragraph
	var before []word             // the narration paragraph just above
	gap := 0
	out := make([][]Seg, len(ps))
	for i, p := range ps {
		ss := Split(p)
		out[i] = ss
		var v voice
		speech, tagged, stranger := false, false, false
		var beat []word
		for k, s := range ss {
			if s.Speech {
				speech = true
				continue
			}
			ws := words(s.Text)
			beat = append(beat, ws...)
			if tagged {
				continue
			}
			for _, end := range []bool{false, true} {
				if end && k+1 >= len(ss) || !end && k == 0 {
					continue // no speech on that side
				}
				if n, g := tag(sentence(ws, end)); n != "" || g != "" {
					v, tagged = voice{c.full(n), g}, true
					stranger = g == "M" || g == "F"
					v.g = strings.ToLower(g)
					break
				}
			}
		}
		names := c.names(beat)
		if speech && !tagged && len(beat) > 0 {
			// An action beside the speech: Lin Feng frowned. "Who are you?"
			if len(names) == 1 {
				v, tagged = voice{names[0], ""}, true
			} else if g := pronoun(beat[0].s); g != "" {
				v, tagged = voice{"", g}, true
			}
		}
		if v.who == "" && v.g != "" && !stranger {
			if last.who != "" && sex(last.who) == v.g && gap == 0 {
				v.who = last.who
			} else {
				v.who = recent[v.g]
			}
		}
		if speech && !tagged {
			switch {
			case open:
				v = last
			case gap == 1 && len(before) > 0 && len(before) <= 40 && len(c.names(before)) == 1:
				v = voice{c.names(before)[0], ""}
			case gap == 0 && prev != (voice{}):
				v = prev
			}
		}
		for _, n := range names {
			if g := sex(n); g != "" {
				recent[g] = n
			}
		}
		if f, ok := fix[i]; ok && speech {
			switch f {
			case "@m", "@f":
				v = voice{"", f[1:]}
			case "@n":
				v = voice{}
			default:
				v = voice{f, ""}
			}
		}
		if !speech {
			before = beat
			if len(beat) > 0 {
				if gap++; gap > 2 {
					last, prev = voice{}, voice{}
				}
			}
			open = false
			continue
		}
		if v.who != "" {
			if g := sex(v.who); g != "" {
				v.g = g
				recent[g] = v.who
			}
		}
		if v != last {
			last, prev = v, last
		}
		gap = 0
		for k := range ss {
			if ss[k].Speech {
				ss[k].Who, ss[k].Gender = v.who, v.g
			}
		}
		open = unclosed(p)
	}
	return out
}

func (c *Cast) names(ws []word) []string {
	var out []string
	for i := 0; i < len(ws); i++ {
		if n, e := c.find(ws, i); n != "" {
			i = e - 1
			seen := false
			for _, o := range out {
				seen = seen || o == n
			}
			if !seen {
				out = append(out, n)
			}
		}
	}
	return out
}

// unclosed reports a speech with no closing mark, which by custom continues.
func unclosed(p string) bool {
	return strings.LastIndex(p, "“") > strings.LastIndex(p, "”")
}
