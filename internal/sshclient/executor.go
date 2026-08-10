package sshclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"github.com/xibolun/fssh-go/internal/config"
	"github.com/xibolun/fssh-go/internal/runner"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

type Executor struct {
	Config   config.Config
	Insecure bool
}

func (e Executor) Execute(ctx context.Context, job runner.Job, output io.Writer) (runner.Status, int, error) {
	client, err := e.connect(ctx, job)
	if err != nil {
		return runner.StatusConnect, -1, err
	}
	defer client.Close()
	if job.Source != "" {
		fmt.Fprintln(output, "phase=transferring")
		if err := upload(client, job.Source, job.Destination); err != nil {
			return runner.StatusTransfer, -1, err
		}
	}
	if job.Command == "" && len(job.CommandFile) == 0 {
		return runner.StatusSuccess, 0, nil
	}
	fmt.Fprintln(output, "phase=executing")
	session, err := client.NewSession()
	if err != nil {
		return runner.StatusConnect, -1, fmt.Errorf("create session: %w", err)
	}
	defer session.Close()
	session.Stdout, session.Stderr = output, output
	command := job.Command
	if len(job.CommandFile) > 0 {
		command = "sh -s"
		session.Stdin = bytes.NewReader(job.CommandFile)
	}
	done := make(chan error, 1)
	go func() { done <- session.Run(command) }()
	select {
	case <-ctx.Done():
		_ = client.Close()
		<-done
		return runner.StatusCancelled, -1, ctx.Err()
	case err := <-done:
		if err == nil {
			return runner.StatusSuccess, 0, nil
		}
		var exitError *ssh.ExitError
		if errors.As(err, &exitError) {
			return runner.StatusRemoteFail, exitError.ExitStatus(), fmt.Errorf("remote command exited %d", exitError.ExitStatus())
		}
		return runner.StatusConnect, -1, fmt.Errorf("run command: %w", err)
	}
}

func (e Executor) connect(ctx context.Context, job runner.Job) (*ssh.Client, error) {
	auth, closers, err := e.authMethods()
	if err != nil {
		return nil, err
	}
	defer func() {
		for _, closer := range closers {
			_ = closer.Close()
		}
	}()
	if len(auth) == 0 {
		return nil, errors.New("no SSH authentication method available")
	}
	callback, err := e.hostKeyCallback()
	if err != nil {
		return nil, err
	}
	user := job.Target.User
	if user == "" {
		return nil, errors.New("SSH user is required")
	}
	cfg := &ssh.ClientConfig{User: user, Auth: auth, HostKeyCallback: callback, Timeout: e.Config.ConnectTimeout}
	address := net.JoinHostPort(job.Target.Host, fmt.Sprint(job.Target.Port))
	dialer := net.Dialer{Timeout: e.Config.ConnectTimeout}
	raw, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("connect %s: %w", address, err)
	}
	deadline := time.Now().Add(e.Config.ConnectTimeout)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(deadline) {
		deadline = contextDeadline
	}
	_ = raw.SetDeadline(deadline)
	handshakeDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = raw.Close()
		case <-handshakeDone:
		}
	}()
	connection, channels, requests, err := ssh.NewClientConn(raw, address, cfg)
	close(handshakeDone)
	if err != nil {
		_ = raw.Close()
		return nil, fmt.Errorf("SSH handshake %s: %w", address, err)
	}
	_ = raw.SetDeadline(time.Time{})
	return ssh.NewClient(connection, channels, requests), nil
}

func (e Executor) hostKeyCallback() (ssh.HostKeyCallback, error) {
	if e.Insecure {
		return ssh.InsecureIgnoreHostKey(), nil // #nosec G106 -- explicit CLI opt-out.
	}
	callback, err := knownhosts.New(e.Config.KnownHosts)
	if err != nil {
		return nil, fmt.Errorf("load known hosts %s: %w", e.Config.KnownHosts, err)
	}
	return callback, nil
}

func (e Executor) authMethods() ([]ssh.AuthMethod, []io.Closer, error) {
	var methods []ssh.AuthMethod
	var closers []io.Closer
	keyPaths := []string{}
	if e.Config.Identity != "" {
		keyPaths = append(keyPaths, e.Config.Identity)
	} else if home, err := os.UserHomeDir(); err == nil {
		for _, name := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
			keyPaths = append(keyPaths, filepath.Join(home, ".ssh", name))
		}
	}
	for _, keyPath := range keyPaths {
		key, err := os.ReadFile(keyPath)
		if errors.Is(err, os.ErrNotExist) && e.Config.Identity == "" {
			continue
		}
		if err != nil {
			return nil, closers, fmt.Errorf("read identity %s: %w", keyPath, err)
		}
		signer, err := ssh.ParsePrivateKey(key)
		if err != nil {
			return nil, closers, fmt.Errorf("parse identity %s: %w", keyPath, err)
		}
		methods = append(methods, ssh.PublicKeys(signer))
		if e.Config.Identity != "" {
			break
		}
	}
	if runtime.GOOS != "windows" {
		if socket := os.Getenv("SSH_AUTH_SOCK"); socket != "" {
			connection, err := net.Dial("unix", socket)
			if err == nil {
				closers = append(closers, connection)
				methods = append(methods, ssh.PublicKeysCallback(agent.NewClient(connection).Signers))
			}
		}
	}
	if e.Config.Password != "" {
		methods = append(methods, ssh.Password(e.Config.Password))
	}
	return methods, closers, nil
}

func upload(client *ssh.Client, source, destination string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return fmt.Errorf("inspect upload source: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errors.New("symbolic-link upload is not supported")
	}
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		return fmt.Errorf("open SFTP client: %w", err)
	}
	defer sftpClient.Close()
	remote := destination
	if stat, err := sftpClient.Stat(destination); err == nil && stat.IsDir() {
		remote = path.Join(destination, filepath.Base(source))
	}
	if info.IsDir() {
		return uploadDir(sftpClient, source, remote)
	}
	if !info.Mode().IsRegular() {
		return errors.New("upload source must be a regular file or directory")
	}
	return uploadFile(sftpClient, source, remote, info.Mode().Perm())
}

func uploadDir(client *sftp.Client, local, remote string) error {
	if err := client.MkdirAll(remote); err != nil {
		return fmt.Errorf("create remote directory %s: %w", remote, err)
	}
	entries, err := os.ReadDir(local)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		localPath := filepath.Join(local, entry.Name())
		info, err := os.Lstat(localPath)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic link %s is not supported", localPath)
		}
		remotePath := path.Join(remote, entry.Name())
		if info.IsDir() {
			if err := uploadDir(client, localPath, remotePath); err != nil {
				return err
			}
		} else if info.Mode().IsRegular() {
			if err := uploadFile(client, localPath, remotePath, info.Mode().Perm()); err != nil {
				return err
			}
		} else {
			return fmt.Errorf("unsupported upload entry %s", localPath)
		}
	}
	return nil
}

func uploadFile(client *sftp.Client, local, remote string, mode os.FileMode) error {
	if err := client.MkdirAll(path.Dir(remote)); err != nil {
		return err
	}
	source, err := os.Open(local)
	if err != nil {
		return err
	}
	defer source.Close()
	destination, err := client.OpenFile(remote, os.O_CREATE|os.O_WRONLY|os.O_TRUNC)
	if err != nil {
		return err
	}
	if _, err := io.Copy(destination, source); err != nil {
		_ = destination.Close()
		return err
	}
	if err := destination.Chmod(mode); err != nil {
		_ = destination.Close()
		return err
	}
	if err := destination.Close(); err != nil {
		return err
	}
	return nil
}

func Redact(message, secret string) string {
	if secret == "" {
		return message
	}
	return strings.ReplaceAll(message, secret, "[REDACTED]")
}
