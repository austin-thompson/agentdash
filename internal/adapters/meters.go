package adapters

import (
	"agentdash/internal/schema"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"time"
)

type Source interface {
	Poll(context.Context) ([]schema.Meter, error)
}
type Agy struct{}

func (Agy) Poll(ctx context.Context) ([]schema.Meter, error) {
	b, err := exec.CommandContext(ctx, "agy", "usage", "--json").Output()
	if err != nil {
		return nil, errors.New("agy usage failed")
	}
	return ParseAgy(b, time.Now())
}
func ParseAgy(b []byte, now time.Time) ([]schema.Meter, error) {
	var p struct {
		Command struct {
			Data struct {
				Groups []struct {
					Buckets []struct {
						ID       string
						Fraction *float64  `json:"remaining_fraction"`
						Reset    time.Time `json:"reset_time"`
					}
				}
			}
		}
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	buckets := map[string]schema.Window{}
	for _, g := range p.Command.Data.Groups {
		for _, v := range g.Buckets {
			if v.Fraction != nil && *v.Fraction >= 0 && *v.Fraction <= 1 {
				buckets[v.ID] = schema.Window{Value: *v.Fraction * 100, Unit: "%", Reset: v.Reset}
			}
		}
	}
	var rows []schema.Meter
	for i, id := range []string{"gemini", "3p"} {
		m := schema.Meter{Source: "Google (Antigravity)", Label: []string{"Gemini", "Claude/GPT"}[i], Observed: now, Status: "ok"}
		for _, name := range []string{"5h", "weekly"} {
			w, ok := buckets[id+"-"+name]
			if !ok {
				m.Status = "error"
				continue
			}
			w.Name = name
			m.Windows = append(m.Windows, w)
			if w.Value <= 20 && m.Status == "ok" {
				m.Status = "warn"
			}
		}
		rows = append(rows, m)
	}
	return rows, nil
}
