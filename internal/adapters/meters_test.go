package adapters

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPools(t *testing.T) {
	rows, err := ParseAgy([]byte(`{"command":{"data":{"groups":[
 {"buckets":[{"id":"gemini-weekly","remaining_fraction":0.4},{"id":"gemini-5h","remaining_fraction":0.1,"reset_time":"2027-01-01T00:00:00Z"}]},
 {"buckets":[{"id":"3p-5h","remaining_fraction":1},{"id":"3p-weekly","remaining_fraction":1}]}]}}}`), time.Now())
	if err != nil || len(rows) != 2 || rows[0].Source != "Google (Antigravity)" || rows[0].Windows[0].Value != 10 || !rows[1].Windows[1].Reset.IsZero() {
		t.Fatal(rows, err)
	}
}
func TestRollout(t *testing.T) {
	c := Codex{Dir: t.TempDir()}
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	line := `{"timestamp":"` + stamp + `","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":100},"last_token_usage":{"total_tokens":12,"input_tokens":8,"output_tokens":4,"cached_input_tokens":3,"reasoning_output_tokens":2}},"rate_limits":{"primary":{"window_minutes":300,"used_percent":21}}}}` + "\n"
	metadata := `{"type":"session_meta","payload":{"id":"codex-session"}}` + "\n" +
		`{"timestamp":"` + stamp + `","type":"turn_context","payload":{"model":"test-model","effort":"high"}}` + "\n"
	if err := os.WriteFile(filepath.Join(c.Dir, "rollout-test.jsonl"), []byte(metadata+line+line), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		rows, err := c.Poll(context.Background())
		if err != nil || rows[0].Source != "OpenAI (Codex)" || rows[0].Windows[0].Value != 79 || rows[1].Windows[0].Value != 12 {
			t.Fatal(rows, err)
		}
		usage := rows[1].Usage
		if usage.Sessions["codex-session"].Effort != "high" || usage.Models["test-model"].Cached != 3 || usage.Models["test-model"].Reasoning != 2 || usage.SessionTokens["codex-session"].Total != 12 {
			t.Fatal(usage)
		}
	}
}

func TestAgyUsage(t *testing.T) {
	a := AgyUsage{Dir: t.TempDir()}
	dir := filepath.Join(a.Dir, "session", ".system_generated", "logs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	line := `{"created_at":"` + stamp + `","type":"PLANNER_RESPONSE","status":"DONE","step_index":1,"model":"gemini-test-medium","input_tokens":5,"cache_read_tokens":12,"output_tokens":3}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "transcript.jsonl"), []byte(line+line), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		rows, err := a.Poll(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		usage := rows[0].Usage.Models["gemini-test-medium"]
		if usage.Total != 20 || usage.Input != 17 || usage.Output != 3 || usage.Cached != 12 || rows[0].Usage.SessionTokens["session"].Total != 20 {
			t.Fatal(usage)
		}
	}
}
