package agents

import (
	"bytes"
	"io"
	"regexp"
)

// markerRe is a data marker: "ZENMARK-DATA-" and its 24 hex characters (behaviour 67).
var markerRe = regexp.MustCompile(`ZENMARK-DATA-[0-9a-f]{24}`)

const markerLen = len("ZENMARK-DATA-") + 24

// StripMarkers is s without the lines that hold a data marker (behaviour 84): a line the agent repeated from the prompt, which
// is a marker alone, with punctuation, or in a sentence. Nothing else changes: line ends and blank lines stay.
func StripMarkers(s string) string {
	if !markerRe.MatchString(s) {
		return s
	}
	var out bytes.Buffer
	for len(s) > 0 {
		end := len(s)
		if i := bytes.IndexByte([]byte(s), '\n'); i >= 0 {
			end = i + 1
		}
		if line := s[:end]; !markerRe.MatchString(line) {
			out.WriteString(line)
		}
		s = s[end:]
	}
	return out.String()
}

const markerPrefix = "ZENMARK-DATA-"

// quoting are the characters an agent puts around a line it repeats: "**", "> ", "`", a bullet.
const quoting = " \t*_`#>-~|\"'([“‘"

// markerFilter is a writer that removes from what is written through it the lines that hold a marker (behaviour 84). A line
// that may still turn out to be a marker, because so far it is only quoting and the start of "ZENMARK-DATA-", is held back
// until it can be told; any other line is passed on at once, except a tail that could be the start of a marker. A marker that
// shows up later in a line that was already passed on is cut from there to the line's end.
type markerFilter struct {
	w        io.Writer
	buf      []byte // the line so far that has not been passed on
	shown    bool   // some of the current line has been passed on
	dropping bool   // the rest of the current line is skipped
}

func newMarkerFilter(w io.Writer) *markerFilter { return &markerFilter{w: w} }

// Write takes p whole; the error is the writer's.
func (f *markerFilter) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			return n, f.part(p)
		}
		if err := f.end(p[:i+1]); err != nil {
			return n, err
		}
		p = p[i+1:]
	}
	return n, nil
}

// pass writes b, and notes that the line has begun to be shown.
func (f *markerFilter) pass(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	f.shown = true
	_, err := f.w.Write(b)
	return err
}

// end finishes a line: more is the last piece of it, with its line end.
func (f *markerFilter) end(more []byte) error {
	defer func() { f.buf, f.shown, f.dropping = f.buf[:0], false, false }()
	if f.dropping {
		return nil
	}
	f.buf = append(f.buf, more...)
	if loc := markerRe.FindIndex(f.buf); loc != nil {
		if !f.shown {
			return nil // the whole line goes
		}
		term := "\n"
		if bytes.HasSuffix(f.buf, []byte("\r\n")) {
			term = "\r\n"
		}
		if err := f.pass(f.buf[:loc[0]]); err != nil {
			return err
		}
		return f.pass([]byte(term))
	}
	return f.pass(f.buf)
}

// part takes the beginning of a line that has not ended.
func (f *markerFilter) part(p []byte) error {
	if f.dropping {
		return nil
	}
	f.buf = append(f.buf, p...)
	if loc := markerRe.FindIndex(f.buf); loc != nil {
		if !f.shown {
			f.buf, f.dropping = f.buf[:0], true
			return nil
		}
		head := append([]byte(nil), f.buf[:loc[0]]...)
		f.buf, f.dropping = f.buf[:0], true
		return f.pass(head)
	}
	if !f.shown {
		t := bytes.TrimLeft(f.buf, quoting)
		if len(t) == 0 || bytes.HasPrefix([]byte(markerPrefix), t) || bytes.HasPrefix(t, []byte(markerPrefix)) {
			return nil // it may be a marker line: hold it
		}
	}
	// Pass it on, except a tail that could be the start of a marker.
	keep := tail(f.buf)
	out := append([]byte(nil), f.buf[:len(f.buf)-keep]...)
	f.buf = append(f.buf[:0], f.buf[len(f.buf)-keep:]...)
	return f.pass(out)
}

// tail is how many bytes at the end of b could be the start of a marker: a prefix of "ZENMARK-DATA-", or that and some hex.
func tail(b []byte) int {
	if i := bytes.LastIndex(b, []byte(markerPrefix)); i >= 0 && len(b)-i < markerLen {
		rest := b[i+len(markerPrefix):]
		ok := true
		for _, c := range rest {
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				ok = false
			}
		}
		if ok {
			return len(b) - i
		}
	}
	for k := min(len(markerPrefix)-1, len(b)); k > 0; k-- {
		if bytes.HasPrefix([]byte(markerPrefix), b[len(b)-k:]) {
			return k
		}
	}
	return 0
}

// Flush writes what is held: the last line, which had no line end.
func (f *markerFilter) Flush() error {
	rest := f.buf
	f.buf, f.shown, f.dropping = nil, false, false
	if len(rest) == 0 || markerRe.Match(rest) {
		return nil
	}
	_, err := f.w.Write(rest)
	return err
}
