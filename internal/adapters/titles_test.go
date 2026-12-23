package adapters

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCodexTitles(t *testing.T) {
	home := t.TempDir()
	index := `{"id":"active","thread_name":"Old name"}
{"id":"other","thread_name":"Unrelated session"}
{"id":"active","thread_name":"New name"}
{"id":"untitled","preview":"Private prompt"}
`
	if err := os.WriteFile(filepath.Join(home, "session_index.jsonl"), []byte(index), 0600); err != nil {
		t.Fatal(err)
	}
	titles := SessionTitles(context.Background(), home, "", map[string][]string{"codex": {"active", "untitled"}})["codex"]
	if titles["active"] != "New name" || titles["other"] != "" || titles["untitled"] != "" {
		t.Fatal(titles)
	}
}

func TestAgyTitles(t *testing.T) {
	python := "python3"
	if runtime.GOOS == "windows" {
		python = "python"
	}
	if _, err := exec.LookPath(python); err != nil {
		t.Skip("Python 3 is unavailable")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "conversation_summaries.db")
	const fixture = `
import sqlite3, sys
with sqlite3.connect(sys.argv[1]) as db:
    db.execute("CREATE TABLE conversation_summaries (conversation_id TEXT PRIMARY KEY, title TEXT, preview TEXT)")
    db.executemany("INSERT INTO conversation_summaries VALUES (?, ?, ?)", [
        ("named", "A real title", "Private prompt"),
        ("preview", "", "Private prompt"),
        ("same", "A duplicated title", "A duplicated title"),
        ("other", "Unrelated session", ""),
    ])
`
	if output, err := exec.Command(python, "-I", "-c", fixture, path).CombinedOutput(); err != nil {
		t.Fatalf("create fixture: %v: %s", err, output)
	}
	titles := SessionTitles(context.Background(), "", home, map[string][]string{"agy": {"named", "preview", "same"}})["agy"]
	if len(titles) != 2 || titles["named"] != "A real title" || titles["same"] != "A duplicated title" {
		t.Fatal(titles)
	}
}
