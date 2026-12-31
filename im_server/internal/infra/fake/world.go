// Package fake 是 infra 接口的内存实现，只在测试里使用。行为与真实的实现一致，不需要 MongoDB、Redis 和 agent_flow。
package fake

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"agenthub/internal/shared/fault"
)

// World 保存一次测试的全部数据。
type World struct {
	Conversations *Conversations
	Messages      *Messages
	Favorites     *Favorites
	Runs          *Runs
	Files         *Files
	Links         *Links
	Artifacts     *Artifacts
	Events        *Events
	Stream        *Stream
	Blobs         *Blobs
	Flow          *AgentFlow
	Clock         *Clock
	IDs           *IDs
	Logger        *slog.Logger
}

// New 创建空的数据。
func New() *World {
	return &World{
		Conversations: &Conversations{table: newTable("会话不存在", conversationID)},
		Messages:      &Messages{table: newTable("消息不存在", messageID)},
		Favorites:     &Favorites{newTable("收藏不存在", favoriteID)},
		Runs:          &Runs{newTable("任务不存在", runID)},
		Files:         &Files{newTable("文件不存在", fileID)},
		Links:         &Links{},
		Artifacts:     &Artifacts{newTable("产物不存在", artifactID)},
		Events:        &Events{pushed: map[string]bool{}},
		Stream:        &Stream{},
		Blobs:         &Blobs{Content: map[string]string{}},
		Flow:          NewAgentFlow(),
		Clock:         &Clock{now: time.Unix(1_800_000_000, 0)},
		IDs:           &IDs{},
		Logger:        slog.New(slog.DiscardHandler),
	}
}

// Clock 是可以调整的时间。
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

// Now 返回当前时间。每次都比上一次晚一点，先后写入的数据时间不会相同。
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(time.Microsecond)
	return c.now
}

// Advance 让时间前进。
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// IDs 依次生成 id-001、id-002……
type IDs struct {
	mu   sync.Mutex
	next int
}

// NewID 返回下一个编号。
func (s *IDs) NewID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next++
	return fmt.Sprintf("id-%03d", s.next)
}

// table 按写入的顺序保存数据。
type table[T any] struct {
	mu      sync.Mutex
	items   []T
	id      func(T) string
	missing string
}

func newTable[T any](missing string, id func(T) string) *table[T] {
	return &table[T]{id: id, missing: missing}
}

func (t *table[T]) insert(item T) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if slices.ContainsFunc(t.items, func(old T) bool { return t.id(old) == t.id(item) }) {
		return fault.Conflict("数据已经存在")
	}
	t.items = append(t.items, item)
	return nil
}

func (t *table[T]) one(match func(T) bool) (T, error) {
	if found := t.find(match); len(found) > 0 {
		return found[0], nil
	}
	var zero T
	return zero, fault.NotFound(t.missing)
}

func (t *table[T]) byID(id string) (T, error) {
	return t.one(func(item T) bool { return t.id(item) == id })
}

func (t *table[T]) find(match func(T) bool) []T {
	t.mu.Lock()
	defer t.mu.Unlock()
	found := []T{}
	for _, item := range t.items {
		if match(item) {
			found = append(found, item)
		}
	}
	return found
}

// All 返回全部数据。
func (t *table[T]) All() []T { return t.find(func(T) bool { return true }) }

// change 修改符合条件的数据，返回是否修改过。
func (t *table[T]) change(match func(T) bool, update func(*T)) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	changed := false
	for i := range t.items {
		if match(t.items[i]) {
			update(&t.items[i])
			changed = true
		}
	}
	return changed
}

func (t *table[T]) remove(match func(T) bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.items = slices.DeleteFunc(t.items, match)
}

func newest[T any](items []T, limit int) []T {
	slices.Reverse(items)
	if limit > 0 && len(items) > limit {
		return items[:limit]
	}
	return items
}

func (t *table[T]) is(id string) func(T) bool {
	return func(item T) bool { return t.id(item) == id }
}

// Leases 实现租约，被占用时返回 false。
type Leases struct {
	mu   sync.Mutex
	held map[string]bool
}

// Hold 实现 interfaces.Leases。
func (l *Leases) Hold(ctx context.Context, name string, work func(ctx context.Context) error) (bool, error) {
	if !l.set(name, true) {
		return false, nil
	}
	defer l.set(name, false)
	return true, work(ctx)
}

func (l *Leases) set(name string, held bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if held && l.held[name] {
		return false
	}
	if l.held == nil {
		l.held = map[string]bool{}
	}
	l.held[name] = held
	return true
}
