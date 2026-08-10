package app

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := Run([]string{"--version"}, &stdout, &stderr); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got, want := stdout.String(), "fssh dev\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunVersionTakesPrecedence(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := Run([]string{"-f", "missing", "--version"}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "fssh dev\n" || stderr.Len() != 0 {
		t.Fatalf("stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}

func TestRunUsageError(t *testing.T) {
	err := Run([]string{"-s", "source-only"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || ExitCode(err) != 2 {
		t.Fatalf("error=%v code=%d, want usage code 2", err, ExitCode(err))
	}
}

func TestResolveCommand(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "command.sh")
	if err := os.WriteFile(path, []byte("echo ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := resolveCommand(options{commandFile: path})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "echo ok\n" {
		t.Fatalf("command=%q", got)
	}
	got, err = resolveCommand(options{inline: "uptime", commandFile: "missing"})
	if err != nil || got != nil {
		t.Fatalf("inline precedence: command=%q err=%v", got, err)
	}
}

func TestExitCodeDefault(t *testing.T) {
	if ExitCode(errors.New("boom")) != 1 || ExitCode(nil) != 0 {
		t.Fatal("unexpected exit code mapping")
	}
}
