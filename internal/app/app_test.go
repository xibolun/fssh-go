package app

import (
	"bytes"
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
	if got := stderr.String(); got != "" {
		t.Fatalf("stderr = %q, want empty", got)
	}
}

func TestRunVersionTakesPrecedence(t *testing.T) {
	var stdout, stderr bytes.Buffer
	args := []string{"-f", "does-not-exist", "-i", "uptime", "--version"}
	if err := Run(args, &stdout, &stderr); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got, want := stdout.String(), "fssh dev\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
	if got := stderr.String(); got != "" {
		t.Fatalf("stderr = %q, want empty", got)
	}
}

func TestSelectHosts(t *testing.T) {
	hosts := []string{"host-a", "host-b"}
	got, err := SelectHosts(hosts, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "host-a" {
		t.Fatalf("SelectHosts() = %v, want [host-a]", got)
	}

	got, err = SelectHosts(hosts, "host-b", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "host-b" {
		t.Fatalf("SelectHosts() = %v, want [host-b]", got)
	}
}

func TestSelectHostsRejectsUnknownGrayHost(t *testing.T) {
	if _, err := SelectHosts([]string{"host-a"}, "missing", false); err == nil {
		t.Fatal("SelectHosts() error = nil, want error")
	}
}
