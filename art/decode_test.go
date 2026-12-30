package art

import (
	"os"
	"testing"
)

func TestWebPLevels(t *testing.T) {
	data, err := os.ReadFile("testdata/levels.webp")
	if err != nil {
		t.Fatal(err)
	}
	m, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	near := func(x, y int, want [3]int) {
		r, g, b, _ := m.At(x, y).RGBA()
		for i, v := range []uint32{r, g, b} {
			if d := int(v>>8) - want[i]; d < -8 || d > 8 {
				t.Errorf("at %d,%d: %d %d %d, want %v", x, y, r>>8, g>>8, b>>8, want)
				return
			}
		}
	}
	near(8, 32, [3]int{0, 0, 0})
	near(56, 8, [3]int{255, 255, 255})
	near(56, 56, [3]int{220, 30, 30})
}
