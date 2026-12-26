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
		{"Stop", 1, "DONE"}, {"Stop", 29, "DONE"}, {"Stop", 30, "IDLE"}, {"Stop", 90, "IDLE"}, {"Stop", 600, ""},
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

func TestParallelPermissionRequests(t *testing.T) {
	states := Table{}
	now := time.Now()
	for _, step := range []struct {
		event, id, status string
		ring              bool
	}{
		{"PreToolUse", "b", "RUNNING", false},
		{"PermissionRequest", "a", "WAITING", true},
		{"PostToolUse", "b", "WAITING", false},
		{"PermissionRequest", "c", "WAITING", false},
		{"PreToolUse", "a", "WAITING", false},
		{"Error", "a", "WAITING", true},
		{"PostToolUse", "c", "ACTIVE", false},
		{"PermissionRequest", "d", "WAITING", true},
	} {
		ring := states.Apply(schema.Event{Event: step.event, ID: step.id, TS: now})
		if status := states[Key{}].Status(now); status != step.status || ring != step.ring {
			t.Fatalf("%s %s: status = %q, ring = %t; want %q, %t", step.event, step.id, status, ring, step.status, step.ring)
		}
	}
	states[Key{}].Acknowledge()
	states.Apply(schema.Event{Event: "PreInvocation", TS: now})
	if status := states[Key{}].Status(now); status != "ACTIVE" {
		t.Fatalf("status after acknowledgement and model activity = %q", status)
	}
}
