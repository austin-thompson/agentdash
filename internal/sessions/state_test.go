package sessions

import (
	"agentdash/internal/schema"
	"testing"
	"time"
)

func TestTimeouts(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		event string
		secs  int
		want  string
	}{
		{"Stop", 1, "DONE"}, {"Stop", 90, "IDLE"}, {"Stop", 600, ""},
		{"UserPromptSubmit", 89, "ACTIVE"}, {"UserPromptSubmit", 90, "IDLE"},
		{"PreToolUse", 299, "RUNNING"}, {"PreToolUse", 300, "QUIET"}, {"PreToolUse", 900, ""},
		{"PermissionRequest", 3600, "WAITING"},
	} {
		states := Table{}
		states.Apply(schema.Event{Event: tc.event, TS: now})
		if got := states[Key{}].Status(now.Add(time.Duration(tc.secs) * time.Second)); got != tc.want {
			t.Errorf("%v got %q", tc, got)
		}
	}
}
func TestParallelTools(t *testing.T) {
	states := Table{}
	states.Apply(schema.Event{Event: "PreToolUse", ID: "a"})
	states.Apply(schema.Event{Event: "PreToolUse", ID: "b"})
	states.Apply(schema.Event{Event: "PostToolUse", ID: "a"})
	if len(states[Key{}].Tools) != 1 {
		t.Fatal("lost concurrent tool")
	}
}
