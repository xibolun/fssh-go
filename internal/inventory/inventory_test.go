package inventory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseTargets(t *testing.T) {
	tests := map[string]string{
		"host":                  "root@host:22",
		"alice@host:2200":       "alice@host:2200",
		"root@[2001:db8::1]:22": "root@[2001:db8::1]:22",
		"[2001:db8::2]":         "root@[2001:db8::2]:22",
	}
	for input, want := range tests {
		target, err := Parse(input, "root", 22)
		if err != nil {
			t.Fatalf("Parse(%q): %v", input, err)
		}
		if got := target.Identity(); got != want {
			t.Errorf("Parse(%q).Identity()=%q want %q", input, got, want)
		}
	}
}

func TestReadDeduplicatesAndSelects(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	if err := os.WriteFile(path, []byte("# fleet\nhost-a\nhost-a\nalice@host-b:2200\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	targets, err := Read(path, "root", 22)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 {
		t.Fatalf("targets=%v", targets)
	}
	selected, err := Select(targets, "alice@host-b:2200", false, "root", 22)
	if err != nil || len(selected) != 1 || selected[0].Host != "host-b" {
		t.Fatalf("selected=%v err=%v", selected, err)
	}
}

func TestLogIDIsSafe(t *testing.T) {
	target := Target{User: "root", Host: "2001:db8::1", Port: 22}
	id := target.LogID()
	if strings.ContainsAny(id, "/\\:[]@") || len(id) > 80 {
		t.Fatalf("unsafe log ID %q", id)
	}
}
