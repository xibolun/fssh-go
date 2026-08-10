package sshclient

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"github.com/xibolun/fssh-go/internal/config"
	"github.com/xibolun/fssh-go/internal/inventory"
	"github.com/xibolun/fssh-go/internal/runner"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestExecuteCommandAndUpload(t *testing.T) {
	server := newTestServer(t)
	cfg := config.Defaults()
	cfg.User = "tester"
	cfg.Password = "secret"
	cfg.KnownHosts = server.knownHosts
	cfg.ConnectTimeout = time.Second
	executor := Executor{Config: cfg}
	target := inventory.Target{User: "tester", Host: server.host, Port: server.port}

	var output strings.Builder
	status, exitCode, err := executor.Execute(context.Background(), runner.Job{Target: target, Command: "echo ok"}, &output)
	if err != nil || status != runner.StatusSuccess || exitCode != 0 || !strings.Contains(output.String(), "ok\n") {
		t.Fatalf("status=%s exit=%d output=%q err=%v", status, exitCode, output.String(), err)
	}

	output.Reset()
	status, exitCode, err = executor.Execute(context.Background(), runner.Job{Target: target, Command: "false"}, &output)
	if err == nil || status != runner.StatusRemoteFail || exitCode != 7 {
		t.Fatalf("remote failure status=%s exit=%d err=%v", status, exitCode, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	status, _, err = executor.Execute(ctx, runner.Job{Target: target, Command: "hang"}, io.Discard)
	if err == nil || status != runner.StatusCancelled {
		t.Fatalf("timeout status=%s err=%v", status, err)
	}

	local := filepath.Join(t.TempDir(), "payload.txt")
	if err := os.WriteFile(local, []byte("payload"), 0o640); err != nil {
		t.Fatal(err)
	}
	output.Reset()
	status, exitCode, err = executor.Execute(context.Background(), runner.Job{Target: target, Source: local, Destination: "uploaded.txt", Command: "verify upload"}, &output)
	if err != nil || status != runner.StatusSuccess || exitCode != 0 {
		t.Fatalf("status=%s exit=%d err=%v", status, exitCode, err)
	}
	contents, err := os.ReadFile(filepath.Join(server.root, "uploaded.txt"))
	if err != nil || string(contents) != "payload" {
		t.Fatalf("uploaded contents=%q err=%v", contents, err)
	}
}

func TestExecuteRejectsChangedHostKey(t *testing.T) {
	server := newTestServer(t)
	_, wrongPublic, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	wrongSigner, err := ssh.NewSignerFromKey(wrongPublic)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(server.knownHosts, []byte(knownhosts.Line([]string{server.address}, wrongSigner.PublicKey())+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.User, cfg.Password, cfg.KnownHosts, cfg.ConnectTimeout = "tester", "secret", server.knownHosts, time.Second
	status, _, err := (Executor{Config: cfg}).Execute(context.Background(), runner.Job{Target: inventory.Target{User: "tester", Host: server.host, Port: server.port}, Command: "true"}, io.Discard)
	if err == nil || status != runner.StatusConnect || !strings.Contains(err.Error(), "knownhosts") {
		t.Fatalf("status=%s err=%v", status, err)
	}
}

func TestRedact(t *testing.T) {
	if got := Redact("password=canary", "canary"); strings.Contains(got, "canary") {
		t.Fatalf("secret not redacted: %q", got)
	}
}

type testServer struct {
	host, address, knownHosts, root string
	port                            int
}

func newTestServer(t *testing.T) testServer {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PasswordCallback: func(metadata ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		if metadata.User() == "tester" && string(password) == "secret" {
			return nil, nil
		}
		return nil, fmt.Errorf("authentication failed")
	}}
	cfg.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	address := listener.Addr().String()
	host, portText, _ := net.SplitHostPort(address)
	port, _ := strconv.Atoi(portText)
	root := t.TempDir()
	knownHostsPath := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(knownHostsPath, []byte(knownhosts.Line([]string{address}, signer.PublicKey())+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	go serveSSH(listener, cfg, root)
	return testServer{host: host, port: port, address: address, knownHosts: knownHostsPath, root: root}
}

func serveSSH(listener net.Listener, cfg *ssh.ServerConfig, root string) {
	for {
		raw, err := listener.Accept()
		if err != nil {
			return
		}
		go func() {
			connection, channels, requests, err := ssh.NewServerConn(raw, cfg)
			if err != nil {
				_ = raw.Close()
				return
			}
			defer connection.Close()
			go ssh.DiscardRequests(requests)
			for request := range channels {
				if request.ChannelType() != "session" {
					_ = request.Reject(ssh.UnknownChannelType, "unsupported")
					continue
				}
				channel, channelRequests, err := request.Accept()
				if err != nil {
					continue
				}
				go serveSession(channel, channelRequests, root)
			}
		}()
	}
}

func serveSession(channel ssh.Channel, requests <-chan *ssh.Request, root string) {
	defer channel.Close()
	for request := range requests {
		switch request.Type {
		case "exec":
			var payload struct{ Command string }
			_ = ssh.Unmarshal(request.Payload, &payload)
			_ = request.Reply(true, nil)
			if payload.Command == "hang" {
				time.Sleep(time.Second)
			}
			status := uint32(0)
			if payload.Command == "false" {
				status = 7
			} else {
				_, _ = io.WriteString(channel, "ok\n")
			}
			_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
			return
		case "subsystem":
			var payload struct{ Name string }
			_ = ssh.Unmarshal(request.Payload, &payload)
			if payload.Name != "sftp" {
				_ = request.Reply(false, nil)
				continue
			}
			_ = request.Reply(true, nil)
			server, err := sftp.NewServer(channel, sftp.WithServerWorkingDirectory(root))
			if err == nil {
				_ = server.Serve()
				_ = server.Close()
			}
			return
		default:
			_ = request.Reply(false, nil)
		}
	}
}
