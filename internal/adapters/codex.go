package adapters

import (
	"agentdash/internal/schema"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type window struct {
	Used    *float64 `json:"used_percent"`
	Minutes int      `json:"window_minutes"`
	Reset   int64    `json:"resets_at"`
}
type usage struct {
	Tokens    int64 `json:"total_tokens"`
	Input     int64 `json:"input_tokens"`
	Output    int64 `json:"output_tokens"`
	Cached    int64 `json:"cached_input_tokens"`
	Reasoning int64 `json:"reasoning_output_tokens"`
}
type record struct {
	Timestamp time.Time
	Type      string
	Payload   struct {
		Type, ID, Model, Effort string
		Info                    *struct {
			Total *usage `json:"total_token_usage"`
			Last  *usage `json:"last_token_usage"`
		}
		Limits *struct {
			ID                 string `json:"limit_id"`
			Primary, Secondary window
		} `json:"rate_limits"`
	}
}
type point struct {
	at     time.Time
	model  string
	tokens schema.TokenCounts
}
type fileState struct {
	offset  int64
	total   int64
	points  []point
	latest  schema.Meter
	id      string
	model   schema.SessionModel
	modelAt time.Time
}
type Codex struct {
	Dir   string
	files map[string]*fileState
}

func Home() (string, error) {
	if d := os.Getenv("CODEX_HOME"); d != "" {
		return d, nil
	}
	d, err := os.UserHomeDir()
	return filepath.Join(d, ".codex"), err
}
func (f *fileState) ingest(line []byte, cut time.Time) {
	if !bytes.Contains(line, []byte("token_count")) && !bytes.Contains(line, []byte("turn_context")) && !bytes.Contains(line, []byte("session_meta")) {
		return
	}
	var r record
	if json.Unmarshal(line, &r) != nil {
		return
	}
	p := r.Payload
	switch r.Type {
	case "session_meta":
		f.id = p.ID
		return
	case "turn_context":
		f.model = schema.SessionModel{Model: p.Model, Effort: p.Effort}
		f.modelAt = r.Timestamp
		return
	}
	if r.Type != "event_msg" || p.Type != "token_count" || r.Timestamp.IsZero() {
		return
	}
	if l := p.Limits; l != nil && (l.ID == "" || l.ID == "codex") && r.Timestamp.After(f.latest.Observed) {
		m := schema.Meter{Source: "OpenAI (Codex)", Label: "Codex", Observed: r.Timestamp, Status: "ok", Mode: "snapshot"}
		for _, w := range []window{l.Primary, l.Secondary} {
			name := map[int]string{300: "5h", 10080: "weekly"}[w.Minutes]
			if name == "" || w.Used == nil || *w.Used < 0 || *w.Used > 100 {
				continue
			}
			v := schema.Window{Name: name, Value: 100 - *w.Used, Unit: "%"}
			if w.Reset > 0 {
				v.Reset = time.Unix(w.Reset, 0)
			}
			if v.Value <= 20 {
				m.Status = "warn"
			}
			m.Windows = append(m.Windows, v)
		}
		if len(m.Windows) > 0 {
			f.latest = m
		}
	}
	if p.Info == nil || p.Info.Last == nil {
		return
	}
	if p.Info.Total != nil {
		n := p.Info.Total.Tokens
		if n == f.total {
			return
		}
		f.total = n
	}
	if !r.Timestamp.Before(cut) {
		u := p.Info.Last
		f.points = append(f.points, point{r.Timestamp, f.model.Model, schema.TokenCounts{
			Total: u.Tokens, Input: u.Input, Output: u.Output, Cached: u.Cached, Reasoning: u.Reasoning,
		}})
	}
}
func (f *fileState) read(ctx context.Context, path string, cut time.Time) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	st, err := file.Stat()
	if err != nil {
		return err
	}
	if st.Size() < f.offset {
		*f = fileState{}
	}
	if st.Size() == f.offset {
		return nil
	}
	reader := bufio.NewReaderSize(io.NewSectionReader(file, f.offset, st.Size()-f.offset), 128<<10)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		line, err := reader.ReadBytes('\n')
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		f.ingest(line, cut)
		f.offset += int64(len(line))
	}
}
func (c *Codex) Poll(ctx context.Context) ([]schema.Meter, error) {
	if c.files == nil {
		c.files = map[string]*fileState{}
	}
	now := time.Now()
	cut := now.Add(-5 * time.Hour)
	latest := schema.Meter{Source: "OpenAI (Codex)", Label: "Codex", Status: "missing"}
	summary := &schema.UsageSummary{
		Agent:         "codex",
		Models:        map[string]schema.TokenCounts{},
		Sessions:      map[string]schema.SessionModel{},
		SessionTokens: map[string]schema.TokenCounts{},
	}
	modelTimes := map[string]time.Time{}
	seen := map[string]bool{}
	partial := false
	// Date partitions are based on session start. Include older, still-active sessions by mtime.
	err := filepath.WalkDir(c.Dir, func(path string, d os.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if path == c.Dir {
				return err
			}
			partial = true
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasPrefix(d.Name(), "rollout-") || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		st, err := d.Info()
		if err != nil {
			partial = true
			return nil
		}
		if st.ModTime().Before(cut) {
			delete(c.files, path)
			return nil
		}
		f := c.files[path]
		seen[path] = true
		if f == nil {
			f = &fileState{}
			c.files[path] = f
		}
		if f.read(ctx, path, cut) != nil {
			partial = true
		}
		if f.latest.Observed.After(latest.Observed) {
			latest = f.latest
		}
		at, exists := modelTimes[f.id]
		if f.id != "" && f.model.Model != "" && (!exists || f.modelAt.After(at)) {
			modelTimes[f.id] = f.modelAt
			summary.Sessions[f.id] = f.model
		}
		kept := f.points[:0]
		for _, p := range f.points {
			if !p.at.Before(cut) {
				summary.Models[p.model] = summary.Models[p.model].Add(p.tokens)
				if f.id != "" {
					summary.SessionTokens[f.id] = summary.SessionTokens[f.id].Add(p.tokens)
				}
				kept = append(kept, p)
			}
		}
		f.points = kept
		return nil
	})
	if err != nil {
		return nil, errors.New("rollouts unavailable")
	}
	for path := range c.files {
		if !seen[path] {
			delete(c.files, path)
		}
	}
	local := usageMeter("Codex", now, summary)
	if partial {
		local.Status = "error"
	}
	return []schema.Meter{latest, local}, nil
}
