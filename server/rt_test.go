package server

import (
	"os"
	"testing"

	"tezreader/epub"
	"tezreader/rules"
)

// Round-trips real books: RT_IN=a.epub RT_OUT=b.epub go test -run RoundTrip
func TestRoundTrip(t *testing.T) {
	in, out := os.Getenv("RT_IN"), os.Getenv("RT_OUT")
	if in == "" {
		t.Skip()
	}
	b, err := epub.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	m := rules.New([]rules.Rule{{ID: "1", Find: "the", Replace: "teh", Whole: true}})
	if err := b.Export(out, func(int) map[int]epub.Edit { return map[int]epub.Edit{1: {Text: "Edited & <b>x</b>"}} }, m, func(s string, _ int) string { return s + "!" }, "", nil, nil); err != nil {
		t.Fatal(err)
	}
}
