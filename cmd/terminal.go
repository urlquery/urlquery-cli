package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"unicode/utf8"
)

// Report content comes from analyzed sites, which are often hostile. A page
// title, script or URL can hold escape sequences that recolor, rewrite or hide
// what a terminal shows, so output to a terminal is filtered.

// stdout and stderr are where commands print. When one is a terminal, it is a
// terminalWriter; when it is a file or a pipe, output is passed on unchanged.
var (
	stdout io.Writer = os.Stdout
	stderr io.Writer = os.Stderr
)

// guardTerminals filters stdout and stderr when they are terminals. The
// returned function writes what is left over; call it before exiting.
func guardTerminals() func() {
	var writers []*terminalWriter
	for _, target := range []struct {
		file *os.File
		w    *io.Writer
	}{{os.Stdout, &stdout}, {os.Stderr, &stderr}} {
		if isTerminal(target.file) {
			tw := &terminalWriter{w: target.file}
			*target.w = tw
			writers = append(writers, tw)
		}
	}
	return func() {
		for _, tw := range writers {
			_ = tw.Flush()
		}
	}
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// unsafeRune reports whether r can change what a terminal shows or does: C0
// and C1 control characters, DEL, and bidirectional overrides and isolates.
func unsafeRune(r rune) bool {
	return r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) ||
		(r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}

// escapeRune shows r as a visible escape: backslash-x and two hex digits for
// ASCII, such as for ESC, and backslash-u and four for the rest.
func escapeRune(r rune) string {
	switch r {
	case '\n':
		return `\n`
	case '\r':
		return `\r`
	case '\t':
		return `\t`
	}
	if r < 0x80 {
		return fmt.Sprintf(`\x%02x`, r)
	}
	// As a JSON escape, so JSON output stays valid JSON.
	return fmt.Sprintf(`\u%04x`, r)
}

// cell makes a value safe for one table cell: every unsafe rune, line breaks
// and tabs included, and every invalid byte is escaped, so a value can't
// break the table or add rows to it.
func cell(s string) string {
	if !strings.ContainsFunc(s, unsafeRune) && utf8.ValidString(s) {
		return s
	}
	var b strings.Builder
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, `\x%02x`, s[0])
		case unsafeRune(r):
			b.WriteString(escapeRune(r))
		default:
			b.WriteString(s[:size])
		}
		s = s[size:]
	}
	return b.String()
}

// cleanStrings applies cell to every string in v, a pointer to a decoded
// summary model, before it is printed as a table.
func cleanStrings(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			cleanStrings(v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Field(i).CanSet() {
				cleanStrings(v.Field(i))
			}
		}
	case reflect.Slice, reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return // raw JSON or bytes, not printed as text
		}
		for i := range v.Len() {
			cleanStrings(v.Index(i))
		}
	case reflect.Map:
		for _, key := range v.MapKeys() {
			value := reflect.New(v.Type().Elem()).Elem()
			value.Set(v.MapIndex(key))
			cleanStrings(value)
			v.SetMapIndex(key, value)
		}
	case reflect.String:
		if v.CanSet() {
			v.SetString(cell(v.String()))
		}
	}
}

// terminalWriter passes text on to a terminal with unsafe runes and invalid
// bytes escaped. Line breaks and tabs are kept, so diffs and sources keep
// their layout. A character split across writes is held until it is complete.
type terminalWriter struct {
	w       io.Writer
	pending []byte
}

func (t *terminalWriter) Write(p []byte) (int, error) {
	data := append(t.pending, p...)
	var b bytes.Buffer
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		switch {
		case r == utf8.RuneError && size <= 1 && !utf8.FullRune(data):
			// The rest of the character comes with the next write.
			t.pending = append([]byte(nil), data...)
			if _, err := t.w.Write(b.Bytes()); err != nil {
				return 0, err
			}
			return len(p), nil
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, `\x%02x`, data[0])
		case r != '\n' && r != '\t' && unsafeRune(r):
			b.WriteString(escapeRune(r))
		default:
			b.Write(data[:size])
		}
		data = data[size:]
	}
	t.pending = nil
	if _, err := t.w.Write(b.Bytes()); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Flush writes bytes held back for an incomplete character, escaped.
func (t *terminalWriter) Flush() error {
	if len(t.pending) == 0 {
		return nil
	}
	var b strings.Builder
	for _, c := range t.pending {
		fmt.Fprintf(&b, `\x%02x`, c)
	}
	t.pending = nil
	_, err := io.WriteString(t.w, b.String())
	return err
}
