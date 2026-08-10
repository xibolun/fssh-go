package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseFileAliasesAndQuotes(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".fssh_env")
	contents := "remote_ssh_user=root\nremote_ssh_user_pass='$ecret value'\nFSSH_TIMEOUT=12s\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	values, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if values["FSSH_USER"] != "root" || values["FSSH_PASSWORD"] != "$ecret value" || values["FSSH_TIMEOUT"] != "12s" {
		t.Fatalf("values=%v", values)
	}
}

func TestParseFileRejectsShellExpressions(t *testing.T) {
	for _, value := range []string{"$(touch /tmp/nope)", "`id`", "x;id"} {
		path := filepath.Join(t.TempDir(), "config")
		if err := os.WriteFile(path, []byte("FSSH_USER="+value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ParseFile(path); err == nil {
			t.Fatalf("ParseFile accepted %q", value)
		}
	}
}

func TestApplyAndValidate(t *testing.T) {
	cfg := Defaults()
	if err := apply(&cfg, map[string]string{"FSSH_PORT": "2222", "FSSH_CONCURRENCY": "4", "FSSH_TIMEOUT": "1m"}); err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 2222 || cfg.Concurrency != 4 || cfg.Timeout != time.Minute {
		t.Fatalf("cfg=%+v", cfg)
	}
}
