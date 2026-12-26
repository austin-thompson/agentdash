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
	if e, err := Normalize([]byte(`{"session_id":"s1","tool_name":"Bash"}`), "codex", "PermissionRequest", ""); err != nil || e.Detail != "WAITING (Shell)" {
		t.Fatalf("permission detail = %q, err = %v", e.Detail, err)
	}
	if e, err := Normalize([]byte(`{"session_id":"s1","tool_name":"edit_file","error":"boom"}`), "codex", "PostToolUse", ""); err != nil || e.Event != "Error" || e.Detail != "ERROR (Edit)" {
		t.Fatalf("error detail = %q, event = %q, err = %v", e.Detail, e.Event, err)
	}
	if Safe("\x1b[31m\a\n") != "[31m" {
		t.Fatal("unsafe controls")
	}
}
