package asset

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain"
	"agenthub/internal/infra/fake"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

func TestCleanName(t *testing.T) {
	assert.Equal(t, "_.._etc_passwd", CleanName("../../etc/passwd"))
	assert.Equal(t, "file.bin", CleanName(" .. "))
	assert.Equal(t, "a_b.txt", CleanName("a\nb.txt"))
	long := CleanName(strings.Repeat("文", 100))
	assert.LessOrEqual(t, len(long), maxNameBytes)
	assert.NotContains(t, long, "\uFFFD")
}

func upload(t *testing.T) (*fake.World, *FileService, *domain.Ctx) {
	t.Helper()
	w := fake.New()
	service := NewFileService(FileDeps{Files: w.Files, Links: w.Links, Blobs: w.Blobs, Remote: w.Flow, IDs: w.IDs,
		Now: w.Clock.Now, Logger: w.Logger})
	_, err := service.Upload(t.Context(), "u", "a.txt", "text/plain", strings.NewReader("x"))
	require.NoError(t, err)
	return w, service, domain.NewCtx(t.Context(), "u", domain.Request{})
}

const id = "id-001"

func status(t *testing.T, w *fake.World) string {
	t.Helper()
	record, err := w.Files.Get(t.Context(), id)
	require.NoError(t, err)
	return record.Status
}

func sweep(t *testing.T, service *FileService, saved map[string]bool) *domain.Ctx {
	t.Helper()
	c := domain.NewCtx(t.Context(), "", domain.Request{})
	stale, err := service.FindStale(c)
	require.NoError(t, err)
	c.Chat.Saved = saved
	service.Sweep(c, stale)
	return c
}

func TestUnsentFileExpires(t *testing.T) {
	w, service, _ := upload(t)
	w.Clock.Advance(PendingTTL + time.Second)
	_, _, err := service.Download(t.Context(), "u", id)
	assert.True(t, fault.Is(err, fault.KindGone))
	sweep(t, service, nil)
	assert.Empty(t, w.Blobs.Content)
	assert.Equal(t, interfaces.FileDeleted, status(t, w))
}

func TestSweepKeepsFileOfASavedMessage(t *testing.T) {
	w, service, c := upload(t)
	require.NoError(t, service.Hold(c, "m", "c", []string{id}))
	// 消息已经保存，但进程在 Commit 之前退出。
	w.Clock.Advance(2 * PendingTTL)
	sweep(t, service, map[string]bool{"m": true})
	assert.Equal(t, interfaces.FileAttached, status(t, w))
	assert.NotEmpty(t, w.Blobs.Content)
}

func TestInterruptedDeletionIsFinishedBySweep(t *testing.T) {
	w, service, c := upload(t)
	require.NoError(t, service.Hold(c, "m", "c", []string{id}))
	service.Commit(c, []string{id})
	w.Flow.DeleteErr = fault.New(fault.KindUnavailable, "不可用")
	_, err := service.Delete(c, id)
	require.Error(t, err)
	assert.NotEmpty(t, w.Blobs.Content)
	w.Flow.DeleteErr = nil
	swept := sweep(t, service, nil)
	assert.Empty(t, w.Blobs.Content)
	assert.Len(t, swept.TakeEvents(), 1)
}

func TestReleaseOnlyBeforeCommit(t *testing.T) {
	w, service, c := upload(t)
	require.NoError(t, service.Hold(c, "m", "c", []string{id}))
	require.NoError(t, service.Release(c, "m"))
	assert.Empty(t, w.Links.Items)

	require.NoError(t, service.Hold(c, "m", "c", []string{id}))
	service.Commit(c, []string{id})
	require.NoError(t, service.Release(c, "m"))
	assert.Len(t, w.Links.Items, 1, "消息已经保存，关系要保留")
}

func TestOnlyTheOwnerCanUseAFile(t *testing.T) {
	_, service, _ := upload(t)
	other := domain.NewCtx(t.Context(), "other", domain.Request{})
	assert.True(t, fault.Is(service.Hold(other, "m", "c", []string{id}), fault.KindInvalid))
	_, err := service.Delete(other, id)
	assert.True(t, fault.Is(err, fault.KindNotFound))
}
