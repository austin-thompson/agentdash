package adapters

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type Titles map[string]map[string]string

func SessionTitles(ctx context.Context, codexHome, userHome string, ids map[string][]string) Titles {
	titles := Titles{}
	if len(ids["codex"]) > 0 {
		titles["codex"] = codexTitles(ctx, filepath.Join(codexHome, "session_index.jsonl"), ids["codex"])
	}
	if len(ids["agy"]) > 0 && userHome != "" {
		path := filepath.Join(userHome, ".gemini", "antigravity-cli", "conversation_summaries.db")
		titles["agy"] = agyTitles(ctx, path, ids["agy"])
	}
	return titles
}

func codexTitles(ctx context.Context, path string, ids []string) map[string]string {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	titles := make(map[string]string, len(ids))
	scanner := bufio.NewScanner(file)
	for scanner.Scan() && ctx.Err() == nil {
		var entry struct {
			ID   string `json:"id"`
			Name string `json:"thread_name"`
		}
		if json.Unmarshal(scanner.Bytes(), &entry) == nil && wanted[entry.ID] {
			titles[entry.ID] = entry.Name
		}
	}
	return titles
}

const agyTitleQuery = `
import json, sqlite3, sys
from pathlib import Path

ids = json.load(sys.stdin)
uri = Path(sys.argv[1]).resolve().as_uri() + "?mode=ro"
with sqlite3.connect(uri, uri=True, timeout=1) as db:
    query = """SELECT conversation_id, title FROM conversation_summaries
               WHERE conversation_id = ? AND title <> ''"""
    titles = {}
    for conversation_id in ids:
        titles.update(db.execute(query, (conversation_id,)).fetchall())
print(json.dumps(titles))
`

func agyTitles(ctx context.Context, path string, ids []string) map[string]string {
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	preferred := "python3"
	if runtime.GOOS == "windows" {
		preferred = "python"
	}
	python, err := exec.LookPath(preferred)
	if err != nil {
		return nil
	}
	input, err := json.Marshal(ids)
	if err != nil {
		return nil
	}
	cmd := exec.CommandContext(ctx, python, "-I", "-c", agyTitleQuery, path)
	cmd.Stdin = strings.NewReader(string(input))
	output, err := cmd.Output()
	if err != nil {
		return nil
	}
	var titles map[string]string
	if json.Unmarshal(output, &titles) != nil {
		return nil
	}
	return titles
}
