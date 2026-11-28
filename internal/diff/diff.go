// Package diff makes the line diffs of "report diff": three lines of context
// around each change, the same as the diffs on urlquery.net.
package diff

import (
	"fmt"
	"strings"

	"github.com/pmezard/go-difflib/difflib"
)

// Inputs longer than MaxInputLines are not diffed, and at most MaxShownLines
// lines of a diff are kept.
const (
	MaxInputLines = 20_000
	MaxShownLines = 5_000
	context       = 3
)

// Line is one line of a diff: Op is ' ' (in both), '-' (only in A) or '+'
// (only in B). A and B are its line numbers, 0 where it is absent.
type Line struct {
	Op   byte
	A, B int
	Text string
}

// Hunk is a run of changed lines with their context.
type Hunk struct {
	Lines []Line
}

// Header is the hunk's position, such as "@@ −12,7 +12,9 @@".
func (h Hunk) Header() string {
	a, b, na, nb := 0, 0, 0, 0
	for _, l := range h.Lines {
		if l.A > 0 {
			if a == 0 {
				a = l.A
			}
			na++
		}
		if l.B > 0 {
			if b == 0 {
				b = l.B
			}
			nb++
		}
	}
	return fmt.Sprintf("@@ −%d,%d +%d,%d @@", a, na, b, nb)
}

// Diff is a line diff of two texts, A the earlier.
type Diff struct {
	Hunks []Hunk
	// TooLarge is set when an input has more than MaxInputLines lines;
	// Truncated when the diff had more than MaxShownLines lines.
	TooLarge, Truncated bool
	// Added and Removed count the lines only in B and only in A.
	Added, Removed int
}

// Same reports whether the texts have no differing lines.
func (d Diff) Same() bool { return !d.TooLarge && len(d.Hunks) == 0 }

// Lines diffs text a with text b line by line. Line endings are normalised,
// so texts that differ only in them are the same.
func Lines(a, b string) Diff {
	linesA, linesB := split(a), split(b)
	if len(linesA) > MaxInputLines || len(linesB) > MaxInputLines {
		return Diff{TooLarge: true}
	}
	var d Diff
	shown := 0
	for _, group := range difflib.NewMatcher(linesA, linesB).GetGroupedOpCodes(context) {
		var hunk Hunk
		for _, op := range group {
			if op.Tag == 'e' {
				for i := op.I1; i < op.I2; i++ {
					hunk.Lines = append(hunk.Lines, Line{Op: ' ', A: i + 1, B: op.J1 + i - op.I1 + 1, Text: linesA[i]})
				}
				continue
			}
			for i := op.I1; i < op.I2; i++ {
				hunk.Lines = append(hunk.Lines, Line{Op: '-', A: i + 1, Text: linesA[i]})
				d.Removed++
			}
			for j := op.J1; j < op.J2; j++ {
				hunk.Lines = append(hunk.Lines, Line{Op: '+', B: j + 1, Text: linesB[j]})
				d.Added++
			}
		}
		if shown += len(hunk.Lines); shown > MaxShownLines {
			d.Truncated = true
			continue
		}
		d.Hunks = append(d.Hunks, hunk)
	}
	return d
}

// Unified renders the diff as unified-diff hunks.
func (d Diff) Unified() string {
	var b strings.Builder
	for _, h := range d.Hunks {
		b.WriteString(h.Header())
		b.WriteByte('\n')
		for _, l := range h.Lines {
			b.WriteByte(l.Op)
			b.WriteString(l.Text)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func split(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n")
}
