package hooks

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	for agent, data := range map[string]string{
		"agy":   `{"conversationId":"a","cwd":"C:\\work\\demo","toolCall":{"name":"run_command","id":"42","args":{"CommandLine":"secret"}}}`,
		"codex": `{"session_id":"b","cwd":"/work/demo","tool_name":"Bash","tool_use_id":"42","tool_input":{"command":"secret"}}`,
	} {
		e, err := Normalize([]byte(data), agent, "PreToolUse", "local")
		b, _ := json.Marshal(e)
		if err != nil || e.ID != "42" || e.CWD != "demo" || !Visible(e) || strings.Contains(string(b), "secret") {
			t.Fatal(e, err)
		}
	}
	if _, err := Normalize([]byte("{}"), "agy", "Stop", ""); err == nil {
		t.Fatal("accepted missing session")
	}
	if Safe("\x1b[31m\a\n") != "[31m" {
		t.Fatal("unsafe controls")
	}
}
