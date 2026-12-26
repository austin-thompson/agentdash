package pricing

import (
	"agentdash/internal/schema"
	"math"
	"testing"
)

func TestLookupAndEstimate(t *testing.T) {
	// Heavy cache case: 25M input (24.7M cached) + 69.1k output on gpt-6.3-astra
	// uncached = 0.3M * 1.25 = 0.375
	// cached   = 24.7M * 0.125 = 3.0875
	// output   = 0.0691M * 10.0 = 0.691
	// total    = 4.1535
	usd, ok := Estimate("gpt-6.3-astra", schema.TokenCounts{
		Total: 25_069_100, Input: 25_000_000, Cached: 24_700_000, Output: 69_100, Reasoning: 2_600,
	})
	if !ok {
		t.Fatal("expected gpt-6.3-astra to match")
	}
	if math.Abs(usd-4.1535) > 1e-6 {
		t.Fatalf("got %f, want 4.1535", usd)
	}
	if got := FormatUSD(usd); got != "~$4.15" {
		t.Fatalf("got %q, want ~$4.15", got)
	}

	// Effort suffix stripping and newer model prefixes
	for _, model := range []string{
		"gemini-helium-medium", "gemini-4-neon-low", "codex-auto-review",
		"gemini-3.1-pro-high", "gpt-5.4", "claude-opus-4-6",
	} {
		if _, ok := Lookup(model); !ok {
			t.Errorf("expected %q to match pricing table", model)
		}
	}

	// Unknown model returns false
	if _, ok := Estimate("unknown-custom-model", schema.TokenCounts{Input: 1000}); ok {
		t.Fatal("expected unknown model not to match")
	}
}

func TestEstimateSummary(t *testing.T) {
	if _, ok, _ := EstimateSummary(nil); ok {
		t.Fatal("nil summary should not match")
	}
	if _, ok, _ := EstimateSummary(&schema.UsageSummary{}); ok {
		t.Fatal("empty summary should not match")
	}
	s := &schema.UsageSummary{
		Agent: "agy",
		Models: map[string]schema.TokenCounts{
			"gemini-helium-medium": {Total: 1_000_000, Input: 1_000_000, Cached: 900_000, Output: 0},
			"unknown-model":        {Total: 500_000, Input: 500_000},
		},
	}
	// uncached 0.1M * 0.30 = 0.03; cached 0.9M * 0.03 = 0.027; total = 0.057
	usd, ok, partial := EstimateSummary(s)
	if !ok || !partial || math.Abs(usd-0.057) > 1e-6 {
		t.Fatalf("got (%f, %v, %v), want (0.057, true, true)", usd, ok, partial)
	}
	if got := FormatUSDPartial(usd, partial); got != "~$0.06+" {
		t.Fatalf("got %q, want ~$0.06+", got)
	}
	pct, ok := CachePercent(s)
	if !ok || pct != 60 {
		t.Fatalf("CachePercent = (%d, %v), want (60, true)", pct, ok)
	}
}
