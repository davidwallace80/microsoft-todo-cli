package output

import (
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// ANSI styles. Colour is only used for human output on a terminal, and never
// when NO_COLOR is set (https://no-color.org) or TERM=dumb.
const (
	reset  = "\x1b[0m"
	bold   = "\x1b[1m"
	dim    = "\x1b[2m"
	red    = "\x1b[31m"
	yellow = "\x1b[33m"
	cyan   = "\x1b[36m"
)

// ColorEnabled reports whether w is a terminal that should get colour.
func ColorEnabled(w io.Writer) bool {
	if _, ok := os.LookupEnv("NO_COLOR"); ok || os.Getenv("TERM") == "dumb" {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// Style applies ANSI styles when enabled.
type Style struct{ On bool }

func (s Style) wrap(code, text string) string {
	if !s.On || text == "" {
		return text
	}
	return code + text + reset
}

func (s Style) Bold(t string) string   { return s.wrap(bold, t) }
func (s Style) Dim(t string) string    { return s.wrap(dim, t) }
func (s Style) Red(t string) string    { return s.wrap(red, t) }
func (s Style) Yellow(t string) string { return s.wrap(yellow, t) }
func (s Style) Cyan(t string) string   { return s.wrap(cyan, t) }

// Cell is a table cell: plain text plus an optional style applied after padding.
type Cell struct {
	Text  string
	Style func(string) string
}

// Table writes rows as left-aligned columns two spaces apart, measuring the
// plain text so colour codes don't break the alignment. Trailing empty cells
// and trailing spaces are dropped.
func Table(w io.Writer, rows [][]Cell) {
	var widths []int
	for _, r := range rows {
		for i, c := range r {
			if i >= len(widths) {
				widths = append(widths, 0)
			}
			if n := utf8.RuneCountInString(c.Text); n > widths[i] {
				widths[i] = n
			}
		}
	}
	for _, r := range rows {
		last := len(r) - 1
		for last >= 0 && r[last].Text == "" {
			last--
		}
		var b strings.Builder
		for i := 0; i <= last; i++ {
			c := r[i]
			text := c.Text
			if c.Style != nil {
				text = c.Style(text)
			}
			b.WriteString(text)
			if i < last {
				b.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(c.Text)+2))
			}
		}
		b.WriteByte('\n')
		io.WriteString(w, b.String())
	}
}
