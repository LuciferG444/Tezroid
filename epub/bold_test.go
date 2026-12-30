package epub

import (
	"path/filepath"
	"strings"
	"testing"

	"tezreader/rules"
)

func TestSoften(t *testing.T) {
	line := "The lamp went out and the room was dark for a long while. "
	whole := `<h1>Chapter 1</h1><b>` + strings.Repeat(`<p>`+line+`</p>`, 8) + `</b>`
	class := strings.Repeat(`<p class="mid hot">`+line+`</p>`, 8)
	some := strings.Repeat(`<p>`+line+`<b>Ding!</b></p>`, 8)
	for _, c := range []struct {
		name, body, mode string
		bold             bool
	}{
		{"whole, auto", whole, "", false}, {"whole, keep", whole, BoldKeep, true}, {"some, auto", some, "", true}, {"some, off", some, BoldOff, false},
		{"class, auto", class, "", false}, {"class, keep", class, BoldKeep, true}, {"headings", strings.Repeat(`<h3>`+line+`</h3>`, 8), "", false},
	} {
		b := sample(t, c.body)
		b.styles()["hot"] = "font-weight:bold;"
		b.Own.Bold = c.mode
		h, n, err := b.View(0, nil, rules.New(nil))
		heavy := strings.Contains(h, "<b>") || strings.Contains(h, "<h3") || strings.Contains(h, "bold;") && !strings.Contains(h, "font-weight:normal")
		if err != nil || heavy != c.bold || strings.Count(h, "The lamp") != 8 || n < 8 || strings.Contains(h, plainAttr) {
			t.Errorf("%s: %v %s", c.name, err, h)
		}
		dst := filepath.Join(t.TempDir(), "x.epub")
		if err := b.Export(dst, func(int) map[int]Edit { return nil }, rules.New(nil), func(s string, _ int) string { return s }, "", nil, nil); err != nil {
			t.Fatal(err)
		}
		x, err := Open(dst)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := x.Read(x.Spine[0].Path)
		s := string(raw)
		heavy = strings.Contains(s, "<b>") || strings.Contains(s, "<h3") || strings.Contains(s, "hot") && !strings.Contains(s, "font-weight:normal")
		if heavy != c.bold || strings.Contains(s, plainAttr) {
			t.Errorf("%s, exported: %s", c.name, s)
		}
		x.Close()
	}
	// By hand: the tags say everything.
	b := sample(t, class)
	b.styles()["hot"] = "font-weight:bold;"
	b.Own.Bold = BoldOff
	h, _, _ := b.View(0, map[int]Edit{2: {Text: "The <b>lamp</b> went", Src: "manual", Fmt: true}}, rules.New(nil))
	if strings.Count(h, "<b>") != 1 || !strings.Contains(h, "font-weight:normal;font-style:normal;") {
		t.Error(h)
	}
}
