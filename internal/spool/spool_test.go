package spool

import (
	"agentdash/internal/schema"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "feed")
	event := schema.Event{TS: time.Now(), Session: "a", Event: "Stop"}
	if err := Append(path, event); err != nil {
		t.Fatal(err)
	}
	r := Reader{Path: path}
	if _, err := r.StartRecent(0, time.Time{}); err != nil {
		t.Fatal(err)
	}
	write := func(s string) {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err = f.WriteString(s); err != nil {
			t.Fatal(err)
		}
	}
	check := func(n int) {
		events, err := r.Read()
		if err != nil || len(events) != n {
			t.Fatal(events, err)
		}
	}
	write("bad\n" + `{"ts":"2026-01-01T00:00:00Z","session_id":"b",`)
	check(0)
	write(`"event":"Stop"}` + "\n")
	check(1)
	check(0)
	if err := Clear(path); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if err := Append(path, event); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	check(6)
}

func TestVersions(t *testing.T) {
	const fields = `"ts":"2026-01-01T00:00:00Z","session_id":"a","event":"Stop"}`
	for _, prefix := range []string{"{", `{"schema":1,`} {
		if _, err := decode([]byte(prefix + fields)); err != nil {
			t.Fatal(err)
		}
	}
	for _, prefix := range []string{`{"schema":null,`, `{"schema":2,`} {
		if _, err := decode([]byte(prefix + fields)); err == nil {
			t.Fatal("accepted invalid schema")
		}
	}
}

func TestEveryPartialLine(t *testing.T) {
	const row = `{"ts":"2026-01-01T00:00:00Z","session_id":"a","event":"Stop"}` + "\n"
	path := filepath.Join(t.TempDir(), "feed")
	for split := 0; split < len(row); split++ {
		reader := Reader{Path: path}
		for i, data := range []string{row[:split], row, row} {
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			records, err := reader.Read()
			want := 0
			if i == 1 {
				want = 1
			}
			if err != nil || len(records) != want {
				t.Fatalf("split %d step %d got %d err %v", split, i, len(records), err)
			}
		}
	}
}

func TestStartRecent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "feed")
	now := time.Now().UTC().Truncate(time.Second)
	old := schema.Event{TS: now.Add(-20 * time.Minute), Session: "old", Event: "Stop"}
	recent := schema.Event{TS: now.Add(-2 * time.Minute), Session: "recent", Event: "PreToolUse"}
	if err := Append(path, old); err != nil {
		t.Fatal(err)
	}
	if err := Append(path, recent); err != nil {
		t.Fatal(err)
	}
	r := Reader{Path: path}
	got, err := r.StartRecent(15*time.Minute, now)
	if err != nil || len(got) != 1 || got[0].Session != "recent" {
		t.Fatalf("StartRecent = (%v, %v), want 1 recent event", got, err)
	}
	if next, err := r.Read(); err != nil || len(next) != 0 {
		t.Fatalf("expected EOF after StartRecent, got (%v, %v)", next, err)
	}
	live := schema.Event{TS: now, Session: "live", Event: "Stop"}
	if err := Append(path, live); err != nil {
		t.Fatal(err)
	}
	if next, err := r.Read(); err != nil || len(next) != 1 || next[0].Session != "live" {
		t.Fatalf("live read after StartRecent = (%v, %v)", next, err)
	}
}

func TestLastEvents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "feed")
	now := time.Now().UTC()
	for i, id := range []string{"codex", "agy", "codex"} {
		if err := Append(path, schema.Event{TS: now.Add(-time.Duration(i) * time.Hour), Session: "demo", Agent: id, Event: "Stop"}); err != nil {
			t.Fatal(err)
		}
	}
	last, err := LastEvents(path)
	if err != nil || !last["codex"].Equal(now) || !last["agy"].Equal(now.Add(-time.Hour)) {
		t.Fatal(last, err)
	}
	if _, err := LastEvents(t.TempDir()); err == nil {
		t.Fatal("accepted directory")
	}
}
