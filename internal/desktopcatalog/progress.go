package desktopcatalog

import (
	"bytes"
	"context"
	"strconv"
	"strings"
)

// Progress is how far the content installer is: bytes while it downloads, files
// while it unpacks and checks them.
type Progress struct {
	Stage       string
	Done, Total int64
}

// Fraction is the whole install from 0 to 1, most of it the download, or -1 when
// that has no size.
func (p Progress) Fraction() float64 {
	spans := map[string][2]float64{"download": {0, 0.85}, "extract": {0.85, 0.9}, "verify": {0.9, 0.95}, "apply": {0.96, 1}}
	span, ok := spans[p.Stage]
	switch {
	case !ok || p.Stage == "download" && p.Total == 0:
		return -1
	case p.Total == 0:
		return span[0]
	}
	return span[0] + (span[1]-span[0])*float64(p.Done)/float64(p.Total)
}

type progressKey struct{}

// WithProgress asks Install to tell how far it is. tell runs on the goroutine
// that reads the installer.
func WithProgress(ctx context.Context, tell func(Progress)) context.Context {
	return context.WithValue(ctx, progressKey{}, tell)
}

func parseProgress(line string) (Progress, bool) {
	fields := strings.Fields(line)
	if len(fields) != 4 {
		return Progress{}, false
	}
	done, err := strconv.ParseInt(fields[2], 10, 64)
	total, err2 := strconv.ParseInt(fields[3], 10, 64)
	if err != nil || err2 != nil || done < 0 || total < 0 || total > 0 && done > total {
		return Progress{}, false
	}
	return Progress{fields[1], done, total}, true
}

// progressWriter takes the progress lines out of what the installer says and
// hands the rest on.
type progressWriter struct {
	out  *limitedOutput
	tell func(Progress)
	rest []byte
}

func (w *progressWriter) Write(p []byte) (int, error) {
	w.rest = append(w.rest, p...)
	for {
		at := bytes.IndexByte(w.rest, '\n')
		if at < 0 {
			break
		}
		w.line(w.rest[:at+1])
		w.rest = w.rest[at+1:]
	}
	if len(w.rest) > 32768 {
		w.flush()
	}
	return len(p), nil
}

func (w *progressWriter) line(line []byte) {
	if !bytes.HasPrefix(line, []byte("RYOSTORE-PROGRESS")) {
		w.out.Write(line)
		return
	}
	if p, ok := parseProgress(string(line)); ok && w.tell != nil {
		w.tell(p)
	}
}

func (w *progressWriter) flush() {
	w.line(w.rest)
	w.rest = nil
}
