package cast

import (
	"fmt"
	"strings"
	"testing"
)

var novel = []string{
	`Lin Feng looked at the gate. He tightened his grip on the "Sword Saint" token.`,
	`"Who is there?" Lin Feng asked.`,
	`"It is only me," said Su Yue softly. She stepped out of the dark.`,
	`"You scared me."`,
	`"Did I?"`,
	`Su Yue covered her mouth and laughed.`,
	`"You should see your face!"`,
	`"Stop it." He frowned.`,
	`The old man coughed. “Young people,`,
	`“you are too loud.”`,
	`"Father!" cried Feng.`,
	`Mr. Zhao shook his head. "Enough."`,
	`Elder Mo said: "Sit down, all of you."`,
	`Night fell over the city.`,
	`The rain began.`,
	`The lamps went out.`,
	`"Is anyone here?"`,
	`"No," the girl whispered.`,
	`"Lin Feng again," said Lin Feng.`,
	`"Mo waits," said Mo.`,
	`"Enough talk," Mr. Zhao said.`,
	`"Fine," said Elder Mo.`,
}

func TestSpeakers(t *testing.T) {
	c := New([][]string{novel})
	var got []string
	for i, ss := range c.Chapter(novel, map[int]string{16: "Su Yue"}, nil) {
		for _, s := range ss {
			if s.Speech {
				got = append(got, fmt.Sprintf("%d %s/%s", i, s.Who, s.Gender))
				break
			}
		}
	}
	want := `1 Lin Feng/m
2 Su Yue/f
3 Lin Feng/m
4 Su Yue/f
6 Su Yue/f
7 Lin Feng/m
8 /m
9 /m
10 Lin Feng/m
11 Mr Zhao/m
12 Elder Mo/
16 Su Yue/f
17 /f
18 Lin Feng/m
19 Elder Mo/
20 Mr Zhao/m
21 Elder Mo/`
	g := strings.Split(strings.Join(got, "\n"), "\n")
	for i, w := range strings.Split(want, "\n") {
		if i >= len(g) || g[i] != w {
			t.Errorf("want %q, got %q", w, g[min(i, len(g)-1)])
		}
	}
}

func TestSplit(t *testing.T) {
	for in, want := range map[string]string{
		`He took the "Sword Saint" title.`:   `n:He took the "Sword Saint" title.`,
		`"Go," he said, "now."`:              `s:Go,|n:he said,|s:now.`,
		`“One.” “Two.”`:                      `s:One.|s:Two.`,
		`「行くぞ」`:                              `s:行くぞ`,
		`No quotes at all`:                   `n:No quotes at all`,
		``:                                   ``,
		`"`:                                  `n:"`,
		`He's sure it's the players' choice`: `n:He's sure it's the players' choice`,
	} {
		var l []string
		for _, s := range Split(in) {
			k := "n:"
			if s.Speech {
				k = "s:"
			}
			l = append(l, k+s.Text)
		}
		if g := strings.Join(l, "|"); g != want {
			t.Errorf("%s: got %s", in, g)
		}
	}
}
