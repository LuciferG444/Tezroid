package pdf

import (
	"testing"

	"github.com/klippa-app/go-pdfium/responses"
)

func TestOverlap(t *testing.T) {
	r := func(l, r float64, s string) *responses.GetPageTextStructuredRect {
		return &responses.GetPageTextStructuredRect{Text: s, PointPosition: responses.CharPosition{Left: l, Right: r, Top: 100, Bottom: 90}}
	}
	for _, c := range []struct {
		in   []*responses.GetPageTextStructuredRect
		want string
	}{
		{[]*responses.GetPageTextStructuredRect{r(0, 30.2, "11. T"), r(30, 90, "The lamp")}, "11. The lamp"},
		{[]*responses.GetPageTextStructuredRect{r(0, 30.2, "hell"), r(30, 50, "llo")}, "hello"},
		{[]*responses.GetPageTextStructuredRect{r(0, 30, "hel"), r(30, 50, "lo")}, "hello"},
	} {
		if l := toLines(0, 200, c.in); len(l) != 1 || l[0].text != c.want {
			t.Errorf("%+v, want %q", l, c.want)
		}
	}
}
