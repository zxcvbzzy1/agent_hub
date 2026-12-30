package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"agenthub/internal/shared/event"
)

func TestExtensionsAreTypedAndSeparate(t *testing.T) {
	c := NewCtx(t.Context(), "u", Request{})
	first, second := NewKey[int]("x"), NewKey[int]("x")
	_, found := first.Get(c)
	assert.False(t, found)
	first.Set(c, 1)
	value, found := first.Get(c)
	assert.True(t, found)
	assert.Equal(t, 1, value)
	_, found = second.Get(c)
	assert.False(t, found, "名称相同的键也互不影响")
}

func TestEventsAreTakenOnce(t *testing.T) {
	c := NewCtx(t.Context(), "u", Request{})
	c.Emit(event.Event{Name: "a"})
	assert.Len(t, c.TakeEvents(), 1)
	assert.Empty(t, c.TakeEvents())
}
