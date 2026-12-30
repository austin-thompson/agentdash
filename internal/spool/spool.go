package spool

import (
	"agentdash/internal/schema"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const limit = 5 << 20

func Path() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "agentdash", "events.jsonl"), nil
}

// Serialize short operations including rotation. Readers keep independent offsets.
func access(path string, fn func(*os.File) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	lock := path + ".lock"
	for i := 0; ; i++ {
		err := os.Mkdir(lock, 0700)
		if err == nil {
			break
		}
		exists := os.IsExist(err)
		// Windows can deny creation while another writer's lock directory is being removed.
		if i >= 40 || (!exists && !(runtime.GOOS == "windows" && os.IsPermission(err))) {
			return err
		}
		if exists {
			if info, err := os.Stat(lock); err == nil && time.Since(info.ModTime()) > time.Minute {
				os.Remove(lock)
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	defer os.Remove(lock)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	return fn(f)
}
func Append(path string, e schema.Event) error {
	b, err := json.Marshal(struct {
		schema.Event
		Version int `json:"schema"`
	}{e, 1})
	if err != nil {
		return err
	}
	if len(b) > 16384 {
		return errors.New("oversize event")
	}
	return access(path, func(f *os.File) error {
		n, err := f.Seek(0, io.SeekEnd)
		if err != nil {
			return err
		}
		if n+int64(len(b))+1 > limit {
			if err = f.Truncate(0); err != nil {
				return err
			}
			if _, err = f.Seek(0, 0); err != nil {
				return err
			}
		} else if n > 0 {
			var c [1]byte
			if _, err = f.ReadAt(c[:], n-1); err != nil {
				return err
			}
			if c[0] != '\n' {
				b = append([]byte{'\n'}, b...)
			}
		}
		_, err = f.Write(append(b, '\n'))
		return err
	})
}
func Clear(path string) error { return access(path, func(f *os.File) error { return f.Truncate(0) }) }

type Reader struct {
	Path   string
	offset int64
	marker []byte
}

// StartRecent positions the reader at EOF and returns events from the tail of the
// spool whose timestamps fall within window of now. A non-positive window seeks
// directly to EOF without reading historical events.
func (r *Reader) StartRecent(window time.Duration, now time.Time) (events []schema.Event, err error) {
	const tailLimit = 256 << 10
	cut := now.Add(-window)
	err = access(r.Path, func(f *os.File) error {
		n, err := f.Seek(0, io.SeekEnd)
		if err != nil {
			return err
		}
		if window <= 0 {
			return r.mark(f, n)
		}
		start := max(int64(0), n-tailLimit)
		b, err := io.ReadAll(io.NewSectionReader(f, start, n-start))
		if err != nil {
			return err
		}
		if start > 0 {
			if idx := bytes.IndexByte(b, '\n'); idx >= 0 {
				b = b[idx+1:]
			} else {
				b = nil
			}
		}
		if end := bytes.LastIndexByte(b, '\n') + 1; end > 0 {
			events = decodeLines(b[:end], cut)
		}
		return r.mark(f, n)
	})
	return
}
func (r *Reader) mark(f *os.File, n int64) error {
	r.offset = n
	r.marker = make([]byte, min(n, 128))
	_, err := f.ReadAt(r.marker, n-int64(len(r.marker)))
	return err
}
func decode(line []byte) (schema.Event, error) {
	var row struct {
		schema.Event
		Version json.RawMessage `json:"schema"`
	}
	if err := json.Unmarshal(line, &row); err != nil {
		return schema.Event{}, err
	}
	if row.Version != nil && string(row.Version) != "1" {
		return schema.Event{}, errors.New("unsupported spool schema")
	}
	e := row.Event
	if e.Session == "" || e.Event == "" || e.TS.IsZero() {
		return schema.Event{}, errors.New("incomplete spool event")
	}
	return e, nil
}

func decodeLines(b []byte, since time.Time) []schema.Event {
	var events []schema.Event
	for _, line := range bytes.Split(b, []byte{'\n'}) {
		if len(line) == 0 || len(line) > 16384 {
			continue
		}
		if e, err := decode(line); err == nil && (since.IsZero() || !e.TS.Before(since)) {
			events = append(events, e)
		}
	}
	return events
}

func (r *Reader) Read() (events []schema.Event, err error) {
	err = access(r.Path, func(f *os.File) error {
		check := make([]byte, len(r.marker))
		if _, err := f.ReadAt(check, r.offset-int64(len(check))); err != nil || !bytes.Equal(check, r.marker) {
			r.offset = 0
		}
		b, err := io.ReadAll(io.NewSectionReader(f, r.offset, limit))
		if err != nil {
			return err
		}
		end := bytes.LastIndexByte(b, '\n') + 1
		events = decodeLines(b[:end], time.Time{})
		return r.mark(f, r.offset+int64(end))
	})
	return
}

// LastEvents checks read/write access and scans the retained spool without
// advancing the dashboard reader or writing synthetic activity.
func LastEvents(path string) (map[string]time.Time, error) {
	r := Reader{Path: path}
	events, err := r.Read()
	if err != nil {
		return nil, err
	}
	last := map[string]time.Time{}
	for _, e := range events {
		if e.TS.After(last[e.Agent]) {
			last[e.Agent] = e.TS
		}
	}
	return last, nil
}
