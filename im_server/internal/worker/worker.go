// Package worker 在后台跟踪任务，并定时处理没有完成的工作。
package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/cenkalti/backoff/v5"

	"agenthub/internal/infra/interfaces"
)

const (
	pickupInterval   = 10 * time.Second
	maintainInterval = time.Minute
	pickupLimit      = 1000
	retryInitial     = 500 * time.Millisecond
	retryMax         = 15 * time.Second
)

// Follower 跟踪一个任务直到结束，返回错误表示需要重试。
type Follower interface {
	Follow(ctx context.Context, runID string) error
}

// Unfinished 列出还没有结束的任务。
type Unfinished interface {
	ListUnfinished(ctx context.Context, limit int) ([]string, error)
}

// Job 是定时执行的维护工作。
type Job struct {
	Name string
	Run  func(ctx context.Context) error
}

// Deps 是后台的依赖。
type Deps struct {
	Follower   Follower
	Unfinished Unfinished
	Leases     interfaces.Leases
	Logger     *slog.Logger
}

// Worker 为每个任务启动一个 goroutine。
type Worker struct {
	deps    Deps
	jobs    []Job
	mu      sync.Mutex
	context context.Context //nolint:containedctx // 任务的生命周期跟随后台，而不是启动它的请求
	active  map[string]bool
	running sync.WaitGroup
}

// New 创建后台。Run 之前收到的任务会在启动后被取走。
func New(deps Deps) *Worker { return &Worker{deps: deps, active: map[string]bool{}} }

// Schedule 添加定时执行的维护工作，要在 Run 之前调用。
func (w *Worker) Schedule(jobs ...Job) { w.jobs = append(w.jobs, jobs...) }

// Dispatch 开始跟踪任务，不等待结果。重复调用没有影响。
func (w *Worker) Dispatch(runID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.context == nil || w.context.Err() != nil || w.active[runID] {
		return
	}
	w.active[runID] = true
	ctx := w.context
	w.running.Go(func() {
		defer func() {
			w.mu.Lock()
			delete(w.active, runID)
			w.mu.Unlock()
		}()
		w.follow(ctx, runID)
	})
}

func (w *Worker) follow(ctx context.Context, runID string) {
	logger := w.deps.Logger.With("run_id", runID)
	wait := backoff.NewExponentialBackOff()
	wait.InitialInterval, wait.MaxInterval = retryInitial, retryMax
	for ctx.Err() == nil {
		held, err := w.deps.Leases.Hold(ctx, "run:"+runID, func(ctx context.Context) error {
			return w.deps.Follower.Follow(ctx, runID)
		})
		if held && err == nil {
			return
		}
		if !held && err == nil {
			// 别的进程正在跟踪。它异常退出时，由定时检查重新取走。
			return
		}
		if ctx.Err() != nil {
			return
		}
		delay := wait.NextBackOff()
		logger.WarnContext(ctx, "follow run interrupted, will retry", "error", err, "delay", delay.String())
		select {
		case <-ctx.Done():
		case <-time.After(delay):
		}
	}
}

// Run 取走没有结束的任务并定时维护，直到 ctx 取消，再等待全部任务退出。
func (w *Worker) Run(ctx context.Context) error {
	w.mu.Lock()
	w.context = ctx
	w.mu.Unlock()
	w.pickup(ctx)
	w.maintain(ctx)
	pickup, maintain := time.NewTicker(pickupInterval), time.NewTicker(maintainInterval)
	defer pickup.Stop()
	defer maintain.Stop()
	for {
		select {
		case <-ctx.Done():
			w.stop()
			return nil
		case <-pickup.C:
			w.pickup(ctx)
		case <-maintain.C:
			w.maintain(ctx)
		}
	}
}

// stop 先拒绝新任务，再等待进行中的退出。
func (w *Worker) stop() {
	w.mu.Lock()
	w.context = nil
	w.mu.Unlock()
	w.running.Wait()
}

func (w *Worker) pickup(ctx context.Context) {
	ids, err := w.deps.Unfinished.ListUnfinished(ctx, pickupLimit)
	if err != nil {
		w.deps.Logger.WarnContext(ctx, "list unfinished runs failed", "error", err)
		return
	}
	for _, id := range ids {
		w.Dispatch(id)
	}
}

func (w *Worker) maintain(ctx context.Context) {
	for _, job := range w.jobs {
		held, err := w.deps.Leases.Hold(ctx, "job:"+job.Name, job.Run)
		if err != nil && ctx.Err() == nil {
			w.deps.Logger.WarnContext(ctx, "maintenance failed", "job", job.Name, "held", held, "error", err)
		}
	}
}
