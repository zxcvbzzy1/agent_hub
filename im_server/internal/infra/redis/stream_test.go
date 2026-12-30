package redis

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/infra/interfaces"
)

// 需要一次性的 Redis，没有设置地址时跳过。只使用本次测试的前缀。
func connect(t *testing.T) *Client {
	t.Helper()
	url := os.Getenv("IM_TEST_REDIS_URL")
	if url == "" {
		t.Skip("设置 IM_TEST_REDIS_URL 后运行")
	}
	client, err := Connect(t.Context(), url, "agenthub-test:"+uuid.NewString())
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close(context.Background()) })
	return client
}

func add(t *testing.T, s *Stream, name string) {
	t.Helper()
	require.NoError(t, s.Append(t.Context(), "c", name, json.RawMessage(`{}`)))
}

func read(t *testing.T, s *Stream, position string, count int) []interfaces.EventFrame {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var frames []interfaces.EventFrame
	for frame, err := range s.Read(ctx, "c", position) {
		require.NoError(t, err)
		if frames = append(frames, frame); len(frames) == count {
			break
		}
	}
	return frames
}

func TestStreamResume(t *testing.T) {
	s := NewStream(connect(t))
	position, resumed, err := s.Resume(t.Context(), "c", "")
	require.NoError(t, err)
	assert.False(t, resumed)
	add(t, s, "one")
	add(t, s, "two")
	frames := read(t, s, position, 2)
	assert.Equal(t, []string{"one", "two"}, []string{frames[0].Name, frames[1].Name})

	position, resumed, err = s.Resume(t.Context(), "c", frames[0].Cursor)
	require.NoError(t, err)
	assert.True(t, resumed)
	assert.Equal(t, "two", read(t, s, position, 1)[0].Name)

	for _, cursor := range []string{"other/1-0", "bad", frames[0].Cursor + "x", "/"} {
		position, resumed, err = s.Resume(t.Context(), "c", cursor)
		require.NoError(t, err, cursor)
		assert.False(t, resumed, cursor)
		assert.Equal(t, frames[1].Cursor, position)
	}
}

func TestResetInvalidatesCursorsAndReaders(t *testing.T) {
	s := NewStream(connect(t))
	add(t, s, "one")
	position, _, err := s.Resume(t.Context(), "c", "")
	require.NoError(t, err)
	require.NoError(t, s.Reset(t.Context(), "c"))
	add(t, s, "after")
	assert.Equal(t, interfaces.FrameReset, read(t, s, position, 1)[0].Kind)
	_, resumed, err := s.Resume(t.Context(), "c", position)
	require.NoError(t, err)
	assert.False(t, resumed)
}

func TestLeaseIsExclusiveAndReleased(t *testing.T) {
	leases := NewLeases(connect(t))
	failure := errors.New("出错")
	held, err := leases.Hold(t.Context(), "run", func(ctx context.Context) error {
		inner, err := leases.Hold(ctx, "run", func(context.Context) error { return nil })
		assert.False(t, inner)
		require.NoError(t, err)
		return failure
	})
	assert.True(t, held)
	require.ErrorIs(t, err, failure)
	held, err = leases.Hold(t.Context(), "run", func(context.Context) error { return nil })
	require.NoError(t, err)
	assert.True(t, held)
}
