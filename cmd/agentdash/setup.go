package main

import (
	"agentdash/internal/hooks"
	"flag"
	"fmt"
	"io"
	"strings"
)

func configure(action, home, user string, args []string, in io.Reader) error {
	fs := flag.NewFlagSet(action, flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "preview without writing files")
	id := fs.String("provider", "", "codex or agy (default both)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || (*id != "" && *id != "agy" && *id != "codex") {
		return fmt.Errorf("expected --provider codex or agy")
	}
	if action == "setup" {
		fmt.Println("Add missing agentdash emit commands using the agent PATH. Existing hooks are preserved.")
	}
	var changes []hooks.Change
	for _, p := range hooks.Providers(home, user) {
		if *id != "" && p.ID != *id {
			continue
		}
		c, err := p.Plan(action == "uninstall")
		if err != nil {
			return fmt.Errorf("%s: %w", p.Name, err)
		}
		if c.Path == "" {
			fmt.Println(p.Name, "unchanged")
			continue
		}
		fmt.Println(action, p.Name, p.Path)
		changes = append(changes, c)
	}
	if *dry || len(changes) == 0 {
		return nil
	}
	fmt.Print("Back up existing files and apply changes? [y/N] ")
	var answer string
	if _, err := fmt.Fscanln(in, &answer); err != nil {
		return nil
	}
	if !strings.EqualFold(answer, "y") && !strings.EqualFold(answer, "yes") {
		return nil
	}
	for _, c := range changes {
		if err := c.Apply(); err != nil {
			return fmt.Errorf("%s: %w", c.Path, err)
		}
		fmt.Println("Updated", c.Path)
	}
	fmt.Println("Restart agents and review trusted hooks. Run agentdash doctor.")
	return nil
}
