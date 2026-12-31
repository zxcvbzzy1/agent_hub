package flow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain"
)

func TestRunUndoesInReverseOrder(t *testing.T) {
	broken := errors.New("坏了")
	var order []string
	record := func(name string, result error) domain.Step {
		return domain.Step{Name: name, Run: func(*domain.Ctx) error { order = append(order, name); return result },
			Undo: func(c *domain.Ctx) error { order = append(order, "undo "+name); return c.Err() }}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c := domain.NewCtx(ctx, "u", domain.Request{})

	err := run(c, record("a", nil), step("没有退回", func(*domain.Ctx) error { return nil }), record("b", nil), record("c", broken), record("d", nil))
	require.ErrorIs(t, err, broken)
	require.NotErrorIs(t, err, context.Canceled, "退回时不受取消影响")
	assert.ErrorContains(t, err, "c: ", "错误里有出错的步骤")
	assert.Equal(t, []string{"a", "b", "c", "undo b", "undo a"}, order)

	order = nil
	require.NoError(t, run(c, record("a", nil), record("b", domain.ErrDone), record("c", nil)), "提前结束不是失败")
	assert.Equal(t, []string{"a", "b", "undo a"}, order)
}
