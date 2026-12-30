package main

import (
	"agentdash/internal/hooks"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigure(t *testing.T) {
	bin := t.TempDir()
	for _, name := range []string{"agentdash", "agentdash.exe"} {
		if err := os.WriteFile(filepath.Join(bin, name), nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	home, user := t.TempDir(), t.TempDir()
	run := func(action, answer string, args ...string) {
		t.Helper()
		if err := configure(action, home, user, args, strings.NewReader(answer)); err != nil {
			t.Fatal(err)
		}
	}
	providers := hooks.Providers(home, user)
	run("setup", "y", "--dry-run")
	run("setup", "n")
	for _, p := range providers {
		if _, err := os.Stat(p.Path); !os.IsNotExist(err) {
			t.Fatal("unexpected write")
		}
	}
	run("setup", "y", "--provider", "agy")
	if providers[0].Status() == hooks.Configured {
		t.Fatal("wrong provider")
	}
	original := []byte(`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"agentdash emit --agent codex --event Stop"}]}]},"keep":9007199254740993}`)
	if err := os.WriteFile(providers[0].Path, original, 0600); err != nil {
		t.Fatal(err)
	}
	run("setup", "y")
	run("setup", "y")
	for i, p := range providers {
		if p.Status() != hooks.Configured {
			t.Fatal(p.Name)
		}
		backups, _ := filepath.Glob(p.Path + ".bak.*")
		if len(backups) != 1-i {
			t.Fatal(backups)
		}
		if i == 0 {
			data, _ := os.ReadFile(backups[0])
			if string(data) != string(original) {
				t.Fatal("backup mismatch")
			}
		}
	}
	run("uninstall", "yes")
	data, _ := os.ReadFile(providers[0].Path)
	if strings.Contains(string(data), "--managed") || !strings.Contains(string(data), "--event Stop") || !strings.Contains(string(data), "9007199254740993") {
		t.Fatal("manual config lost")
	}
	if providers[1].Status() != "Missing hooks" {
		t.Fatal("managed hooks left behind")
	}
}
func TestInvalidConfig(t *testing.T) {
	home := t.TempDir()
	for _, raw := range []string{"{", `{"hooks":null}`, `{"hooks":{"Stop":[{}]}}`, `{"hooks":{},"hooks":{}}`} {
		path := filepath.Join(home, "hooks.json")
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if configure("setup", home, home, nil, strings.NewReader("y")) == nil {
			t.Fatal("accepted invalid config")
		}
		data, _ := os.ReadFile(path)
		if string(data) != raw {
			t.Fatal("modified invalid config")
		}
	}
}
