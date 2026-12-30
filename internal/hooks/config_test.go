package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestStatus(t *testing.T) {
	for _, p := range Providers("", "") {
		p.Path = filepath.Join(t.TempDir(), "hooks.json")
		check := func(want string) {
			t.Helper()
			if got := p.status(func(s string) (string, error) { return s, nil }); got != want {
				t.Fatalf("%s: got %s want %s", p.ID, got, want)
			}
		}
		check("Missing hooks")
		write := func(raw []byte) {
			if err := os.WriteFile(p.Path, raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
		write([]byte("{"))
		check("Check config")
		raw, err := os.ReadFile("../../examples/" + p.ID + "/hooks.json")
		if err != nil {
			t.Fatal(err)
		}
		write(raw)
		check(Configured)
		if got := p.status(func(string) (string, error) { return "", os.ErrNotExist }); got != "Executable missing" {
			t.Fatal(got)
		}
		root, _, _ := read(p.Path)
		delete(root[p.Group].(object), "Stop")
		raw, _ = json.Marshal(root)
		write(raw)
		check("Incomplete hooks")
	}
}

func TestConcurrentEdit(t *testing.T) {
	p := Providers(t.TempDir(), "")[0]
	for _, initial := range []string{"", "{}"} {
		if initial != "" {
			if err := os.WriteFile(p.Path, []byte(initial), 0600); err != nil {
				t.Fatal(err)
			}
		}
		change, err := p.Plan(false)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p.Path, []byte("changed"), 0600); err != nil {
			t.Fatal(err)
		}
		if change.Apply() == nil {
			t.Fatal("overwrote concurrent edit")
		}
	}
}

func TestCommandDrift(t *testing.T) {
	p := Providers("", "")[0]
	if p.executable("agentdash emit --agent agy --event Stop", "Stop") != "" {
		t.Fatal("wrong provider")
	}
	if p.executable("agentdash emit --agent codex --event Stop --node desk", "Stop") != "agentdash" {
		t.Fatal("manual node")
	}
	if p.executable(`"/tools with spaces/agentdash" emit --agent codex --event Stop`, "Stop") != "/tools with spaces/agentdash" {
		t.Fatal("quoted path")
	}
}
