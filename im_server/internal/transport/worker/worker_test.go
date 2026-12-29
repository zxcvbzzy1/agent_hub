package worker

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

type stub struct {
	mu        sync.Mutex
	followed  map[string]int
	failures  int
	block     bool
	jobs      int
	leaseBusy atomic.Bool
}

func (s *stub) Follow(ctx context.Context, id string) error {
	s.mu.Lock()
	s.followed[id]++
	fail := s.followed[id] <= s.failures
	s.mu.Unlock()
	if s.block {
		<-ctx.Done()
		return ctx.Err()
	}
	if fail {
		return errors.New("连接断开")
	}
	return nil
}

func (s *stub) ListUnfinished(context.Context, int) ([]string, error) { return []string{"old"}, nil }

func (s *stub) Hold(ctx context.Context, _ string, work func(context.Context) error) (bool, error) {
	if s.leaseBusy.Load() {
		return false, nil
	}
	return true, work(ctx)
}

func (s *stub) count(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.followed[id]
}

func start(t *testing.T, s *stub) (*Worker, func()) {
	t.Helper()
	s.followed = map[string]int{}
	w := New(Deps{Follower: s, Unfinished: s, Leases: s, Logger: slog.New(slog.DiscardHandler),
		Jobs: []Job{{Name: "job", Run: func(context.Context) error { s.jobs++; return nil }}}})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); _ = w.Run(ctx) }()
	synctest.Wait()
	return w, func() { cancel(); <-done }
}

func TestWorkerRetriesUntilFollowed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &stub{failures: 2}
		_, stop := start(t, s)
		time.Sleep(5 * time.Second)
		assert.Equal(t, 3, s.count("old"), "启动时取走没有结束的任务，失败后重试")
		assert.Equal(t, 1, s.jobs)
		stop()
	})
}

func TestDispatchRunsOnceAndStopsWithWorker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &stub{block: true}
		w, stop := start(t, s)
		w.Dispatch("new")
		w.Dispatch("new")
		synctest.Wait()
		assert.Equal(t, 1, s.count("new"))
		stop()
		w.Dispatch("late")
		synctest.Wait()
		assert.Zero(t, s.count("late"), "停止后不再接收任务，由下次启动取走")
	})
}

func TestBusyLeaseIsLeftToTheOtherProcess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &stub{}
		s.leaseBusy.Store(true)
		_, stop := start(t, s)
		time.Sleep(time.Second)
		assert.Zero(t, s.count("old"))
		s.leaseBusy.Store(false)
		time.Sleep(pickupInterval)
		synctest.Wait()
		assert.Equal(t, 1, s.count("old"), "对方退出后由定时检查取走")
		stop()
	})
}
