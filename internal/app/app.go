package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/xibolun/fssh-go/internal/config"
	"github.com/xibolun/fssh-go/internal/inventory"
	"github.com/xibolun/fssh-go/internal/runner"
	"github.com/xibolun/fssh-go/internal/sshclient"
	"github.com/xibolun/fssh-go/internal/version"
)

type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string { return e.Err.Error() }
func (e *ExitError) Unwrap() error { return e.Err }

func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var exit *ExitError
	if errors.As(err, &exit) {
		return exit.Code
	}
	return 1
}

type options struct {
	inventoryPath string
	inline        string
	commandFile   string
	gray          string
	grayFirst     bool
	source        string
	destination   string
	configPath    string
	concurrency   int
	timeout       time.Duration
	connect       time.Duration
	logDir        string
	knownHosts    string
	identity      string
	insecure      bool
}

func Run(args []string, stdout, stderr io.Writer) error {
	if hasVersionFlag(args) {
		fmt.Fprintln(stdout, version.String())
		return nil
	}
	opts, err := parseOptions(args, stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return usageError(err)
	}
	cfg, err := config.Load(opts.configPath)
	if err != nil {
		return usageError(err)
	}
	applyOverrides(&cfg, opts)
	if err := cfg.Validate(); err != nil {
		return usageError(err)
	}
	if (opts.source == "") != (opts.destination == "") {
		return usageError(errors.New("both -s and -d are required for file transfer"))
	}
	if opts.source != "" {
		if _, err := os.Lstat(opts.source); err != nil {
			return usageError(fmt.Errorf("inspect transfer source: %w", err))
		}
	}
	commandFile, err := resolveCommand(opts)
	if err != nil {
		return usageError(err)
	}
	targets, err := inventory.Read(opts.inventoryPath, cfg.User, cfg.Port)
	if err != nil {
		return usageError(err)
	}
	targets, err = inventory.Select(targets, opts.gray, opts.grayFirst, cfg.User, cfg.Port)
	if err != nil {
		return usageError(err)
	}
	jobs := make([]runner.Job, 0, len(targets))
	for _, target := range targets {
		jobs = append(jobs, runner.Job{Target: target, Command: opts.inline, CommandFile: commandFile, Source: opts.source, Destination: opts.destination})
	}
	if opts.insecure {
		fmt.Fprintln(stderr, "WARNING: SSH host-key verification is disabled")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	executor := sshclient.Executor{Config: cfg, Insecure: opts.insecure}
	run := runner.Runner{Concurrency: cfg.Concurrency, Timeout: cfg.Timeout, LogDir: cfg.LogDir, Executor: executor, Reporter: stdout}
	_, summary, err := run.Run(ctx, jobs)
	if err != nil {
		return &ExitError{Code: 1, Err: err}
	}
	if ctx.Err() != nil {
		return &ExitError{Code: 130, Err: errors.New("execution interrupted")}
	}
	if summary.ExitCode() != 0 {
		return &ExitError{Code: 1, Err: errors.New("one or more hosts failed")}
	}
	return nil
}

func parseOptions(args []string, stderr io.Writer) (options, error) {
	var opts options
	fs := flag.NewFlagSet("fssh", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&opts.inventoryPath, "f", "ip_list_servers.txt", "inventory file")
	fs.StringVar(&opts.inline, "i", "", "inline remote command")
	fs.StringVar(&opts.commandFile, "command-file", "", "remote command file")
	fs.StringVar(&opts.gray, "g", "", "run only on this inventory target")
	fs.BoolVar(&opts.grayFirst, "gray-first", false, "run only on the first inventory target")
	fs.StringVar(&opts.source, "s", "", "local file or directory to upload")
	fs.StringVar(&opts.destination, "d", "", "remote upload destination")
	fs.StringVar(&opts.configPath, "config", ".fssh_env", "configuration file")
	fs.IntVar(&opts.concurrency, "concurrency", 0, "maximum concurrent hosts")
	fs.DurationVar(&opts.timeout, "timeout", 0, "per-host timeout")
	fs.DurationVar(&opts.connect, "connect-timeout", 0, "SSH connection timeout")
	fs.StringVar(&opts.logDir, "log-dir", "", "per-host log directory")
	fs.StringVar(&opts.knownHosts, "known-hosts", "", "known_hosts file")
	fs.StringVar(&opts.identity, "identity", "", "private key file")
	fs.BoolVar(&opts.insecure, "insecure-ignore-host-key", false, "disable SSH host-key verification (unsafe)")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if fs.NArg() != 0 {
		return options{}, fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	return opts, nil
}

func applyOverrides(cfg *config.Config, opts options) {
	if opts.concurrency != 0 {
		cfg.Concurrency = opts.concurrency
	}
	if opts.timeout != 0 {
		cfg.Timeout = opts.timeout
	}
	if opts.connect != 0 {
		cfg.ConnectTimeout = opts.connect
	}
	if opts.logDir != "" {
		cfg.LogDir = opts.logDir
	}
	if opts.knownHosts != "" {
		cfg.KnownHosts = expandHome(opts.knownHosts)
	}
	if opts.identity != "" {
		cfg.Identity = expandHome(opts.identity)
	}
}

func resolveCommand(opts options) ([]byte, error) {
	if opts.inline != "" {
		return nil, nil
	}
	commandPath := opts.commandFile
	if commandPath == "" {
		commandPath = "remote_cmd.txt"
	}
	contents, err := os.ReadFile(commandPath)
	if err == nil {
		return contents, nil
	}
	if errors.Is(err, os.ErrNotExist) && opts.source != "" && opts.commandFile == "" {
		return nil, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("command file not found: %s", commandPath)
	}
	return nil, fmt.Errorf("read command file: %w", err)
}

func hasVersionFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--version" {
			return true
		}
	}
	return false
}

func usageError(err error) error { return &ExitError{Code: 2, Err: err} }

func expandHome(value string) string {
	if len(value) >= 2 && value[:2] == "~/" {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, value[2:])
		}
	}
	return value
}
