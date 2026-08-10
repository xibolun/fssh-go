package runner

import (
	"context"
	"io"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xibolun/fssh-go/internal/inventory"
)

type trackingExecutor struct {
	active atomic.Int64
	max    atomic.Int64
	delay  time.Duration
}

func (e *trackingExecutor) Execute(ctx context.Context, _ Job, _ io.Writer) (Status, int, error) {
	active := e.active.Add(1)
	defer e.active.Add(-1)
	for {
		max := e.max.Load()
		if active <= max || e.max.CompareAndSwap(max, active) {
			break
		}
	}
	select {
	case <-ctx.Done():
		return StatusCancelled, -1, ctx.Err()
	case <-time.After(e.delay):
		return StatusSuccess, 0, nil
	}
}

func TestRunnerBoundsConcurrencyAndLogs(t *testing.T) {
	executor := &trackingExecutor{delay: time.Millisecond}
	jobs := make([]Job, 1000)
	for i := range jobs {
		jobs[i].Target = inventory.Target{User: "root", Host: "host-" + string(rune(i+1000)), Port: 22}
	}
	run := Runner{Concurrency: 100, Timeout: time.Second, LogDir: t.TempDir(), Executor: executor, Reporter: io.Discard}
	results, summary, err := run.Run(context.Background(), jobs)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1000 || summary.Success != 1000 || executor.max.Load() > 100 {
		t.Fatalf("results=%d summary=%+v max=%d", len(results), summary, executor.max.Load())
	}
	info, err := os.Stat(results[0].LogPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("log mode=%o", info.Mode().Perm())
	}
}

func TestRunnerTimeout(t *testing.T) {
	executor := &trackingExecutor{delay: time.Second}
	job := Job{Target: inventory.Target{User: "root", Host: "host", Port: 22}}
	run := Runner{Concurrency: 1, Timeout: time.Millisecond, LogDir: t.TempDir(), Executor: executor}
	_, summary, err := run.Run(context.Background(), []Job{job})
	if err != nil || summary.Timeout != 1 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
}
