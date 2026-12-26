package pricing

import (
	"agentdash/internal/schema"
	"fmt"
	"math"
	"strings"
)

// Rate holds approximate API-equivalent USD prices per 1M tokens.
type Rate struct {
	InputPerM       float64
	CachedInputPerM float64
	OutputPerM      float64
}

type rule struct {
	prefix string
	rate   Rate
}

// Ordered from most specific to most general so narrower prefixes match first.
var rules = []rule{
	// OpenAI / Codex
	{prefix: "gpt-5-mini", rate: Rate{0.25, 0.025, 2.00}},
	{prefix: "gpt-5.4", rate: Rate{2.50, 0.25, 15.00}},
	{prefix: "gpt-5.3", rate: Rate{1.75, 0.175, 14.00}},
	{prefix: "gpt-5.2", rate: Rate{1.75, 0.175, 14.00}},
	{prefix: "gpt-4o-mini", rate: Rate{0.15, 0.075, 0.60}},
	{prefix: "o4-mini", rate: Rate{1.10, 0.275, 4.40}},
	{prefix: "o3-mini", rate: Rate{1.10, 0.55, 4.40}},
	{prefix: "gpt-4.1", rate: Rate{2.00, 0.50, 8.00}},
	{prefix: "gpt-4o", rate: Rate{2.50, 1.25, 10.00}},
	{prefix: "gpt-5", rate: Rate{1.25, 0.125, 10.00}},
	{prefix: "gpt-6", rate: Rate{1.25, 0.125, 10.00}},
	{prefix: "o3", rate: Rate{2.00, 0.50, 8.00}},
	{prefix: "codex", rate: Rate{1.25, 0.125, 10.00}},

	// Gemini / Antigravity
	{prefix: "gemini-2.5-flash-lite", rate: Rate{0.10, 0.01, 0.40}},
	{prefix: "gemini-2.5-flash", rate: Rate{0.30, 0.03, 2.50}},
	{prefix: "gemini-2.5-pro", rate: Rate{1.25, 0.125, 10.00}},
	{prefix: "gemini-3.1-flash", rate: Rate{0.30, 0.03, 2.50}},
	{prefix: "gemini-3.1-pro", rate: Rate{2.00, 0.20, 12.00}},
	{prefix: "gemini-3-flash", rate: Rate{0.30, 0.03, 2.50}},
	{prefix: "gemini-3-pro", rate: Rate{2.00, 0.20, 12.00}},
	{prefix: "gemini-4-neon", rate: Rate{1.25, 0.125, 10.00}},
	{prefix: "gemini-neon", rate: Rate{1.25, 0.125, 10.00}},
	{prefix: "gemini-helium", rate: Rate{0.30, 0.03, 2.50}},
	{prefix: "gemini-carbon", rate: Rate{0.30, 0.03, 2.50}},
	{prefix: "gemini-hydrogen", rate: Rate{0.15, 0.015, 0.60}},
	{prefix: "gemini-argon", rate: Rate{0.10, 0.01, 0.40}},

	// Claude
	{prefix: "claude-opus-4-6", rate: Rate{5.00, 0.50, 25.00}},
	{prefix: "claude-opus-4.6", rate: Rate{5.00, 0.50, 25.00}},
	{prefix: "claude-opus-4-5", rate: Rate{5.00, 0.50, 25.00}},
	{prefix: "claude-opus-4.5", rate: Rate{5.00, 0.50, 25.00}},
	{prefix: "claude-opus", rate: Rate{15.00, 1.50, 75.00}},
	{prefix: "claude-4-opus", rate: Rate{15.00, 1.50, 75.00}},
	{prefix: "claude-3-opus", rate: Rate{15.00, 1.50, 75.00}},
	{prefix: "claude-sonnet", rate: Rate{3.00, 0.30, 15.00}},
	{prefix: "claude-4-sonnet", rate: Rate{3.00, 0.30, 15.00}},
	{prefix: "claude-3-7-sonnet", rate: Rate{3.00, 0.30, 15.00}},
	{prefix: "claude-3-5-sonnet", rate: Rate{3.00, 0.30, 15.00}},
	{prefix: "claude-haiku", rate: Rate{0.80, 0.08, 4.00}},
	{prefix: "claude-3-5-haiku", rate: Rate{0.80, 0.08, 4.00}},
}

func normalize(model string) string {
	name := strings.ToLower(strings.TrimSpace(model))
	for _, suffix := range []string{"-minimal", "-low", "-medium", "-high", "-xhigh", "-max"} {
		if strings.HasSuffix(name, suffix) {
			name = strings.TrimSuffix(name, suffix)
			break
		}
	}
	return name
}

// Lookup returns an approximate API-equivalent rate for model.
func Lookup(model string) (Rate, bool) {
	name := normalize(model)
	if name == "" {
		return Rate{}, false
	}
	for _, r := range rules {
		if name == r.prefix || strings.HasPrefix(name, r.prefix+"-") || strings.HasPrefix(name, r.prefix+".") {
			return r.rate, true
		}
	}
	return Rate{}, false
}

// Estimate returns the approximate USD cost for a single model's token counts.
// TokenCounts.Input is expected to include Cached, and Output to include Reasoning.
func Estimate(model string, c schema.TokenCounts) (float64, bool) {
	rate, ok := Lookup(model)
	if !ok {
		return 0, false
	}
	uncached := max(int64(0), c.Input-c.Cached)
	usd := (float64(uncached)*rate.InputPerM +
		float64(c.Cached)*rate.CachedInputPerM +
		float64(c.Output)*rate.OutputPerM) / 1e6
	return usd, true
}

// EstimateSummary sums approximate USD costs across all recognized models in s.
// partial is true when at least one model with non-zero tokens was unrecognized.
func EstimateSummary(s *schema.UsageSummary) (usd float64, matched bool, partial bool) {
	if s == nil || len(s.Models) == 0 {
		return 0, false, false
	}
	var total float64
	for model, counts := range s.Models {
		if cost, ok := Estimate(model, counts); ok {
			total += cost
			matched = true
		} else if counts.Total > 0 {
			partial = true
		}
	}
	return total, matched, partial && matched
}

// CachePercent returns the rounded percentage of input tokens served from cache.
func CachePercent(s *schema.UsageSummary) (int, bool) {
	if s == nil || len(s.Models) == 0 {
		return 0, false
	}
	var input, cached int64
	for _, counts := range s.Models {
		input += counts.Input
		cached += counts.Cached
	}
	return CachePercentCounts(input, cached)
}

// CachePercentCounts returns the rounded cached-input percentage for raw token counts.
func CachePercentCounts(input, cached int64) (int, bool) {
	if input <= 0 || cached <= 0 {
		return 0, false
	}
	pct := int(math.Round(float64(cached) * 100 / float64(input)))
	return min(100, max(0, pct)), true
}

// FormatUSD formats a USD estimate for compact terminal display.
func FormatUSD(usd float64) string {
	return fmt.Sprintf("~$%.2f", usd)
}

// FormatUSDPartial formats a USD estimate, appending '+' when unmapped models were omitted.
func FormatUSDPartial(usd float64, partial bool) string {
	if partial {
		return fmt.Sprintf("~$%.2f+", usd)
	}
	return FormatUSD(usd)
}
