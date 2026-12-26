package adapters

import (
	"agentdash/internal/schema"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

type AgyUsage struct {
	Dir   string
	files map[string]agyUsageFile
}

type agyUsageFile struct {
	modified time.Time
	size     int64
	points   []point
}

func (a *AgyUsage) Poll(ctx context.Context) ([]schema.Meter, error) {
	now := time.Now()
	cut := now.Add(-5 * time.Hour)
	summary := &schema.UsageSummary{
		Agent:         "agy",
		Models:        map[string]schema.TokenCounts{},
		SessionTokens: map[string]schema.TokenCounts{},
	}
	dirs, err := os.ReadDir(a.Dir)
	if errors.Is(err, os.ErrNotExist) {
		meter := usageMeter("Antigravity", now, summary)
		meter.Status = "missing"
		return []schema.Meter{meter}, nil
	}
	if err != nil {
		return nil, err
	}
	files := make(map[string]agyUsageFile)
	partial := false
	for _, dir := range dirs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !dir.IsDir() {
			continue
		}
		path := filepath.Join(a.Dir, dir.Name(), ".system_generated", "logs", "transcript.jsonl")
		info, err := os.Stat(path)
		if err != nil {
			partial = partial || !errors.Is(err, os.ErrNotExist)
			continue
		}
		if !info.Mode().IsRegular() || info.ModTime().Before(cut) {
			continue
		}
		file, exists := a.files[path]
		if !exists || file.size != info.Size() || !file.modified.Equal(info.ModTime()) {
			points, err := readAgyUsage(ctx, path, cut)
			if err != nil {
				partial = true
				continue
			}
			file = agyUsageFile{modified: info.ModTime(), size: info.Size(), points: points}
		}
		files[path] = file
		for _, p := range file.points {
			if !p.at.Before(cut) {
				summary.Models[p.model] = summary.Models[p.model].Add(p.tokens)
				summary.SessionTokens[dir.Name()] = summary.SessionTokens[dir.Name()].Add(p.tokens)
			}
		}
	}
	a.files = files
	meter := usageMeter("Antigravity", now, summary)
	if partial {
		meter.Status = "error"
	}
	return []schema.Meter{meter}, nil
}

func readAgyUsage(ctx context.Context, path string, cut time.Time) ([]point, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<10), 16<<20)
	var points []point
	steps := map[int]int{}
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line := scanner.Bytes()
		if !bytes.Contains(line, []byte("input_tokens")) {
			continue
		}
		var e struct {
			Model, Type, Status string
			At                  time.Time `json:"created_at"`
			Step                *int      `json:"step_index"`
			Input               *int64    `json:"input_tokens"`
			Output              int64     `json:"output_tokens"`
			Cached              int64     `json:"cache_read_tokens"`
		}
		if json.Unmarshal(line, &e) != nil || e.Type != "PLANNER_RESPONSE" || e.Status != "DONE" || e.Input == nil || e.At.Before(cut) {
			continue
		}
		input := *e.Input + e.Cached
		p := point{e.At, e.Model, schema.TokenCounts{Total: input + e.Output, Input: input, Output: e.Output, Cached: e.Cached}}
		if e.Step != nil {
			if index, exists := steps[*e.Step]; exists {
				points[index] = p
				continue
			}
			steps[*e.Step] = len(points)
		}
		points = append(points, p)
	}
	return points, scanner.Err()
}

func usageMeter(label string, now time.Time, summary *schema.UsageSummary) schema.Meter {
	var total int64
	for _, count := range summary.Models {
		total += count.Total
	}
	return schema.Meter{
		Label: label, Status: "ok", Observed: now, Usage: summary,
		Windows: []schema.Window{{Name: "5h", Value: float64(total), Unit: "tokens"}},
	}
}
