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
	if err != nil || len(rows) != 2 || rows[0].Windows[0].Value != 10 || !rows[1].Windows[1].Reset.IsZero() {
		t.Fatal(rows, err)
	}
}
func TestRollout(t *testing.T) {
	c := Codex{Dir: t.TempDir()}
	line := `{"timestamp":"` + time.Now().UTC().Format(time.RFC3339Nano) + `","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":100},"last_token_usage":{"total_tokens":12}},"rate_limits":{"primary":{"window_minutes":300,"used_percent":21}}}}` + "\n"
	if err := os.WriteFile(filepath.Join(c.Dir, "rollout-test.jsonl"), []byte(line+line), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		rows, err := c.Poll(context.Background())
		if err != nil || rows[0].Windows[0].Value != 79 || rows[1].Windows[0].Value != 12 {
			t.Fatal(rows, err)
		}
	}
}
