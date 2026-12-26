package adapters

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseWorkspaceHandoffBlockedAndForwardCompatible(t *testing.T) {
	raw := []byte(`{
		"schema": 1,
		"ok": true,
		"code": 0,
		"data": {
			"id": "P9-999",
			"stage": "ready",
			"group": "review-needed",
			"next": "Wait for approval. Confirm live call gate",
			"repository": "repo/switchboard",
			"pending_approval": "Confirm live call gate",
			"warnings": ["Handoff revision differs from current HEAD."],
			"future_optional_field": {"ignored": true}
		},
		"error": null
	}`)

	view, err := ParseWorkspaceHandoffJSON(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !view.Supported {
		t.Fatalf("expected Supported=true")
	}
	if view.TaskID != "P9-999" || view.Repository != "repo/switchboard" {
		t.Fatalf("unexpected identity: %+v", view)
	}
	if !view.Blocked {
		t.Fatalf("expected Blocked=true")
	}
	if !strings.Contains(view.BlockerReason, "Confirm live call gate") || !strings.Contains(view.BlockerReason, "Handoff revision differs") {
		t.Fatalf("missing blocker details: %q", view.BlockerReason)
	}
	if view.HandoffTarget != "switchboard" {
		t.Fatalf("expected switchboard handoff target, got %q", view.HandoffTarget)
	}

	line := FormatTaskSummary(view)
	for _, want := range []string{"P9-999", "repo/switchboard", "BLOCKED", "Confirm live call gate", "switchboard"} {
		if !strings.Contains(line, want) {
			t.Fatalf("summary %q missing %q", line, want)
		}
	}
}

func TestParseWorkspaceHandoffUnknownSchemaFailsClosed(t *testing.T) {
	for _, payload := range []string{
		`{"schema": 2, "ok": true, "code": 0, "data": {}, "error": null}`,
		`{"schema": 0, "ok": true, "code": 0, "data": {}, "error": null}`,
		`{"ok": true, "code": 0, "data": {}, "error": null}`,
	} {
		view, err := ParseWorkspaceHandoffJSON([]byte(payload))
		if err != nil {
			t.Fatalf("expected graceful unsupported view for %s, got err: %v", payload, err)
		}
		if view.Supported {
			t.Fatalf("expected Supported=false for %s", payload)
		}
		if !strings.Contains(FormatTaskSummary(view), "UNSUPPORTED") {
			t.Fatalf("expected UNSUPPORTED summary for %s", payload)
		}
	}
}

func TestParseWorkspaceHandoffDoesNotWriteFiles(t *testing.T) {
	dir := t.TempDir()
	raw := []byte(`{"schema": 1, "ok": true, "code": 0, "data": {"id": "P9-007", "stage": "working", "group": "working", "next": "Run tests", "repository": ".", "pending_approval": "", "warnings": []}, "error": null}`)
	if _, err := ParseWorkspaceHandoffJSON(raw); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	entries, err := os.ReadDir(filepath.Clean(dir))
	if err != nil {
		t.Fatalf("readdir failed: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected zero files written, found %d", len(entries))
	}
}
