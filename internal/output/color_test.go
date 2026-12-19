package output

import (
	"bytes"
	"testing"
)

func TestTableAlignsAroundColour(t *testing.T) {
	s := Style{On: true}
	var b bytes.Buffer
	Table(&b, [][]Cell{
		{{Text: "1", Style: s.Dim}, {Text: "Pay rent", Style: s.Bold}, {Text: "today", Style: s.Yellow}},
		{{Text: "10"}, {Text: "Café ☕"}, {Text: ""}},
	})
	want := "\x1b[2m1\x1b[0m   \x1b[1mPay rent\x1b[0m  \x1b[33mtoday\x1b[0m\n" +
		"10  Café ☕\n"
	if b.String() != want {
		t.Errorf("got\n%q\nwant\n%q", b.String(), want)
	}
}

func TestStyleOff(t *testing.T) {
	if got := (Style{}).Red("x"); got != "x" {
		t.Errorf("got %q", got)
	}
}

func TestColorEnabledNotForBuffers(t *testing.T) {
	if ColorEnabled(&bytes.Buffer{}) {
		t.Error("a buffer is not a terminal")
	}
}
