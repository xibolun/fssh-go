package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/xibolun/fssh-go/internal/inventory"
)

type Status string

const (
	StatusSuccess    Status = "success"
	StatusRemoteFail Status = "remote-failure"
	StatusConnect    Status = "connection-failure"
	StatusTransfer   Status = "transfer-failure"
	StatusTimeout    Status = "timeout"
	StatusCancelled  Status = "cancelled"
)

type Job struct {
	Target      inventory.Target
	Command     string
	CommandFile []byte
	Source      string
	Destination string
}

type Result struct {
	Target     inventory.Target
	StartedAt  time.Time
	FinishedAt time.Time
	Status     Status
	ExitCode   int
	LogPath    string
	Err        error
}

func (r Result) Duration() time.Duration { return r.FinishedAt.Sub(r.StartedAt) }

type Executor interface {
	Execute(context.Context, Job, io.Writer) (Status, int, error)
}

type Summary struct {
	Total, Success, RemoteFailure, ConnectionFailure, TransferFailure, Timeout, Cancelled int
}

func (s Summary) ExitCode() int {
	if s.Success == s.Total {
		return 0
	}
	return 1
}

type Runner struct {
	Concurrency int
	Timeout     time.Duration
	LogDir      string
	Executor    Executor
	Reporter    io.Writer
}

func (r Runner) Run(ctx context.Context, jobs []Job) ([]Result, Summary, error) {
	if r.Concurrency < 1 || r.Timeout <= 0 || r.Executor == nil {
		return nil, Summary{}, errors.New("invalid runner configuration")
	}
	if err := os.MkdirAll(r.LogDir, 0o700); err != nil {
		return nil, Summary{}, fmt.Errorf("create log directory: %w", err)
	}
	work := make(chan Job, len(jobs))
	results := make(chan Result, len(jobs))
	for _, job := range jobs {
		work <- job
	}
	close(work)

	workers := r.Concurrency
	if workers > len(jobs) {
		workers = len(jobs)
	}
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range work {
				results <- r.runOne(ctx, job)
			}
		}()
	}
	go func() { wg.Wait(); close(results) }()

	collected := make([]Result, 0, len(jobs))
	summary := Summary{Total: len(jobs)}
	for result := range results {
		collected = append(collected, result)
		addResult(&summary, result.Status)
		if r.Reporter != nil {
			fmt.Fprintf(r.Reporter, "%s %-18s duration=%s log=%s", result.Target.Identity(), result.Status, result.Duration().Round(time.Millisecond), result.LogPath)
			if result.Err != nil {
				fmt.Fprintf(r.Reporter, " error=%v", result.Err)
			}
			fmt.Fprintln(r.Reporter)
		}
	}
	if r.Reporter != nil {
		fmt.Fprintf(r.Reporter, "summary total=%d success=%d remote_failure=%d connection_failure=%d transfer_failure=%d timeout=%d cancelled=%d\n", summary.Total, summary.Success, summary.RemoteFailure, summary.ConnectionFailure, summary.TransferFailure, summary.Timeout, summary.Cancelled)
	}
	return collected, summary, nil
}

func (r Runner) runOne(parent context.Context, job Job) Result {
	started := time.Now()
	result := Result{Target: job.Target, StartedAt: started, ExitCode: -1}
	path := filepath.Join(r.LogDir, job.Target.LogID()+".log")
	result.LogPath = path
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		result.Status, result.Err, result.FinishedAt = StatusConnect, fmt.Errorf("open host log: %w", err), time.Now()
		return result
	}
	defer file.Close()
	fmt.Fprintf(file, "target=%s\nstarted_at=%s\n", job.Target.Identity(), started.UTC().Format(time.RFC3339Nano))

	ctx, cancel := context.WithTimeout(parent, r.Timeout)
	defer cancel()
	status, exitCode, executeErr := r.Executor.Execute(ctx, job, file)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		status, executeErr = StatusTimeout, context.DeadlineExceeded
	} else if errors.Is(ctx.Err(), context.Canceled) {
		status, executeErr = StatusCancelled, context.Canceled
	}
	result.Status, result.ExitCode, result.Err, result.FinishedAt = status, exitCode, executeErr, time.Now()
	fmt.Fprintf(file, "\nfinished_at=%s\nduration=%s\nstatus=%s\nexit_code=%d\n", result.FinishedAt.UTC().Format(time.RFC3339Nano), result.Duration(), result.Status, result.ExitCode)
	return result
}

func addResult(summary *Summary, status Status) {
	switch status {
	case StatusSuccess:
		summary.Success++
	case StatusRemoteFail:
		summary.RemoteFailure++
	case StatusTransfer:
		summary.TransferFailure++
	case StatusTimeout:
		summary.Timeout++
	case StatusCancelled:
		summary.Cancelled++
	default:
		summary.ConnectionFailure++
	}
}
