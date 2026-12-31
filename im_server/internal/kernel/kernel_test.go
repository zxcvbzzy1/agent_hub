package kernel

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type greeter interface{ Greet() string }

type hello string

func (h hello) Greet() string        { return string(h) }
func (h hello) Name() string         { return string(h) }
func (h hello) Register(r *Registry) { Add[greeter](r, greeters, h) }

var greeters = NewPoint[greeter]("test.greeter")

func TestLoad(t *testing.T) {
	r := NewRegistry()
	require.NoError(t, r.Load([]Plugin{hello("a"), hello("b"), hello("c")}, []string{"b"}))
	assert.Equal(t, []greeter{hello("a"), hello("c")}, All(r, greeters))
	assert.Empty(t, All(NewRegistry(), greeters))
	assert.ErrorContains(t, NewRegistry().Load([]Plugin{hello("a"), hello("a")}, nil), "重复")
	assert.ErrorContains(t, NewRegistry().Load([]Plugin{hello("a")}, []string{"x"}), "没有这个插件: x")
}
