package schema

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSchemaIsIndependent(t *testing.T) {
	raw, err := os.ReadFile("../../debt.json")
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		Schema     int
		Exceptions []struct{ ID, Owner, Reason, Review string }
	}
	if json.Unmarshal(raw, &record) != nil || record.Schema != 1 || record.Exceptions == nil {
		t.Fatal("invalid debt schema")
	}
	allowed := map[string]bool{}
	for _, e := range record.Exceptions {
		if strings.TrimSpace(e.ID) == "" || strings.TrimSpace(e.Owner) == "" || strings.TrimSpace(e.Reason) == "" || strings.TrimSpace(e.Review) == "" || allowed[e.ID] {
			t.Fatal("invalid or duplicate exception")
		}
		allowed[e.ID] = true
	}
	found := map[string]bool{}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		set := token.NewFileSet()
		f, err := parser.ParseFile(set, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil || strings.HasPrefix(path, "agentdash/") {
				id := "imports:internal/schema/" + name + ":" + path
				found[id] = true
				if allowed[id] {
					continue
				}
				t.Errorf("%s forbidden schema dependency %s", set.Position(imp.Pos()), path)
			}
		}
	}
	for id := range allowed {
		if !found[id] {
			t.Errorf("remove resolved exception %s", id)
		}
	}
}
