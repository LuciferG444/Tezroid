package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"tezreader/cast"
	"tezreader/epub"
	"tezreader/rules"
	"tezreader/store"
	"tezreader/voice"
)

type sayReq struct {
	Text  string `json:"text"`
	Lang  string `json:"lang"`
	Voice int    `json:"voice"`
	Round int64  `json:"round"`
}

// say reads a short text aloud. The audio is played at once and never saved.
func (s *Server) say(ctx context.Context, v sayReq) ([]byte, error) {
	v.Text = strings.TrimSpace(v.Text)
	if v.Text == "" || len(v.Text) > 4000 {
		return nil, errors.New("this text is too long to read aloud")
	}
	if !s.Voice.Ready() {
		return nil, errors.New("the offline voices are not on this computer yet. Get them in Voices")
	}
	for _, x := range voice.Voices {
		if x.SID == v.Voice && x.Lang == v.Lang {
			return s.Voice.Say(ctx, v.Text, v.Lang, v.Voice, v.Round)
		}
	}
	return nil, errors.New("that voice does not exist")
}

type bookCast struct {
	rev  int
	text [][]string
	cast *cast.Cast
}

// cast reads a novel once to find its characters, and again after edits. With
// orig it reads the book as it was before any edit.
func (s *Server) cast(id string, orig bool) (*bookCast, error) {
	b, err := s.book(id)
	if err != nil {
		return nil, err
	}
	s.castMu.Lock()
	defer s.castMu.Unlock()
	k, rev := castKey{id, orig}, s.St.Revision()
	if orig {
		rev = 0 // it never changes
	}
	if c := s.casts[k]; c != nil && c.rev == rev {
		return c, nil
	}
	var t [][]string
	if orig {
		src := s.texts(b)
		t = make([][]string, len(src))
		each(len(src), func(ch int) {
			t[ch] = make([]string, len(src[ch]))
			for i, p := range src[ch] {
				t[ch][i] = epub.Plain(p)
			}
		})
	} else {
		t = s.visible(b)
	}
	c := &bookCast{rev, t, cast.New(t)}
	for old := range s.casts { // one novel at a time is enough
		if old.id != id {
			delete(s.casts, old)
		}
	}
	if s.casts == nil {
		s.casts = map[castKey]*bookCast{}
	}
	s.casts[k] = c
	return c, nil
}

type castKey struct {
	id   string
	orig bool
}

// castBoth returns the characters of the text on screen. For a novel with edits
// it adds those of the original, because speakers can only be found in English
// and a translated novel keeps the voices of its characters.
func (s *Server) castBoth(id string) (now, orig *bookCast, err error) {
	if now, err = s.cast(id, false); err != nil || len(s.St.Edited(id)) == 0 {
		return now, nil, err
	}
	orig, err = s.cast(id, true)
	return now, orig, err
}

type personOut struct {
	Name  string `json:"name"`
	Lines int    `json:"lines"`
	Guess string `json:"guess"` // the gender the text suggests
	store.Role
}

func (s *Server) people(id string) (any, error) {
	c, orig, err := s.castBoth(id)
	if err != nil {
		return nil, err
	}
	v, err := s.St.Voices(id)
	if err != nil {
		return nil, err
	}
	out, at := []personOut{}, map[string]int{}
	add := func(name string, p cast.Person) {
		if i, ok := at[name]; ok {
			out[i].Lines = max(out[i].Lines, p.Lines)
			return
		}
		at[name] = len(out)
		out = append(out, personOut{name, p.Lines, p.Gender, v.Roles[name]})
		delete(v.Roles, name)
	}
	for _, p := range c.cast.People {
		add(p.Name, p)
	}
	if orig != nil {
		m := rules.New(s.St.Rules(id))
		for _, p := range orig.cast.People {
			n, _ := m.Apply(p.Name)
			add(n, p)
		}
	}
	for n, r := range v.Roles { // renamed, or added by hand
		out = append(out, personOut{Name: n, Role: r})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Lines > out[j].Lines })
	return out, nil
}

// speech returns the lines of one chapter with their speakers, as the novel is
// now or, with raw, as it was before any edit.
func (s *Server) speech(id string, ch int, raw bool) (any, error) {
	c, orig, err := s.castBoth(id)
	if raw {
		orig, err = s.cast(id, true)
	}
	if err != nil {
		return nil, err
	}
	if ch < 0 || ch >= len(c.text) {
		return nil, errors.New("that chapter does not exist")
	}
	v, err := s.St.Voices(id)
	if err != nil {
		return nil, err
	}
	fix, sex := map[int]string{}, map[string]string{}
	for k, who := range v.Lines {
		if a, b, _ := strings.Cut(k, ":"); a == strconv.Itoa(ch) {
			n, _ := strconv.Atoi(b)
			fix[n] = who
		}
	}
	for n, r := range v.Roles {
		sex[n] = r.Gender
	}
	if orig == nil {
		return c.cast.Chapter(c.text[ch], fix, sex), nil
	}
	// The original has the names as they were before word fixes.
	m := rules.New(s.St.Rules(id))
	was := orig.cast.Chapter(orig.text[ch], fix, sex)
	for _, l := range was {
		for i := range l {
			if l[i].Who != "" {
				l[i].Who, _ = m.Apply(l[i].Who)
				if g := sex[l[i].Who]; g != "" {
					l[i].Gender = g
				}
			}
		}
	}
	if raw {
		return was, nil
	}
	now := c.cast.Chapter(c.text[ch], fix, sex)
	ed := s.St.Edits(id, ch)
	for i, l := range now {
		if e, ok := ed[i]; !ok || e.Src != "ai" || i >= len(was) {
			continue
		}
		who := slices.IndexFunc(was[i], func(x cast.Seg) bool { return x.Speech && x.Who+x.Gender != "" })
		for k := range l {
			if l[k].Speech && who >= 0 && (l[k].Who == "" || !latin(l[k].Text)) {
				l[k].Who, l[k].Gender = was[i][who].Who, was[i][who].Gender
			}
		}
	}
	return now, nil
}

// latin reports whether most letters of a text are Latin ones.
func latin(t string) bool {
	n, all := 0, 0
	for _, r := range t {
		if unicode.IsLetter(r) {
			all++
			if unicode.Is(unicode.Latin, r) {
				n++
			}
		}
	}
	return n*2 >= all
}

func (s *Server) voiceRoutes() {
	s.get("/api/cast", func(r *http.Request) (any, error) { return s.people(r.URL.Query().Get("b")) })
	s.get("/api/speech", func(r *http.Request) (any, error) {
		ch, err := strconv.Atoi(r.URL.Query().Get("ch"))
		if err != nil {
			return nil, errors.New("that chapter does not exist")
		}
		return s.speech(r.URL.Query().Get("b"), ch, r.URL.Query().Get("orig") != "")
	})
	post(s, "/api/cast", func(v struct {
		Book string `json:"b"`
		Name string `json:"name"`
		store.Role
	}) (any, error) {
		return ok{}, s.St.SetRole(v.Book, strings.TrimSpace(v.Name), v.Role)
	})
	post(s, "/api/cast/line", func(v struct {
		Book  string `json:"b"`
		Ch    int    `json:"ch"`
		Block int    `json:"block"`
		Who   string `json:"who"`
	}) (any, error) {
		return ok{}, s.St.SetSpeaker(v.Book, v.Ch, v.Block, strings.TrimSpace(v.Who))
	})
	s.get("/api/voices", func(*http.Request) (any, error) {
		return map[string]any{"status": s.Voice.Status(), "voices": voice.Voices}, nil
	})
	post(s, "/api/voices", func(v struct{ Do string }) (any, error) {
		switch v.Do {
		case "download":
			s.Voice.Download()
		case "cancel":
			s.Voice.Cancel()
		case "remove":
			return ok{}, s.Voice.Remove()
		}
		return ok{}, nil
	})
	s.mux.HandleFunc("POST /api/say", func(w http.ResponseWriter, r *http.Request) {
		var v sayReq
		err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&v)
		var b []byte
		if err == nil {
			b, err = s.say(r.Context(), v)
		}
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(b)
	})
}
