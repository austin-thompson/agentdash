package main

import (
	"flag"
	"testing"
)

func TestPlainIconsEnvAndFlagPrecedence(t *testing.T) {
	t.Setenv("AGENTDASH_PLAIN_ICONS", "")
	if plainIconsDefault() {
		t.Fatal("expected plainIconsDefault false when env unset")
	}

	t.Setenv("AGENTDASH_PLAIN_ICONS", "1")
	if !plainIconsDefault() {
		t.Fatal("expected plainIconsDefault true when AGENTDASH_PLAIN_ICONS=1")
	}

	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	plain := fs.Bool("plain-icons", plainIconsDefault(), "")
	if err := fs.Parse([]string{"--plain-icons=false"}); err != nil {
		t.Fatal(err)
	}
	if *plain {
		t.Fatal("expected --plain-icons=false to override AGENTDASH_PLAIN_ICONS=1")
	}
}
