// Package kernel 管理插件和扩展点。它不了解任何业务。
//
// 业务用 NewPoint 声明扩展点，插件用 Add 提供实现，业务在使用时用 All 取出全部实现。
package kernel

import (
	"fmt"
	"slices"
)

// Point 是一个扩展点，T 是插件要实现的接口。
type Point[T any] struct{ name string }

// NewPoint 声明扩展点。name 在整个程序里不能重复，格式为「业务.能力」。
func NewPoint[T any](name string) Point[T] { return Point[T]{name: name} }

// Plugin 是一个可以单独关闭的能力。
type Plugin interface {
	Name() string
	Register(r *Registry)
}

// Registry 保存各个扩展点的实现。启动时写入，之后只读。
type Registry struct{ items map[string][]any }

// NewRegistry 创建空的登记表。
func NewRegistry() *Registry { return &Registry{items: map[string][]any{}} }

// Load 登记插件，跳过 disabled 里的。名称写错或重复时返回错误。
func (r *Registry) Load(plugins []Plugin, disabled []string) error {
	seen := map[string]bool{}
	for _, plugin := range plugins {
		name := plugin.Name()
		if seen[name] {
			return fmt.Errorf("插件名称重复: %s", name)
		}
		seen[name] = true
		if !slices.Contains(disabled, name) {
			plugin.Register(r)
		}
	}
	for _, name := range disabled {
		if !seen[name] {
			return fmt.Errorf("没有这个插件: %s", name)
		}
	}
	return nil
}

// Add 为扩展点提供一个实现。
func Add[T any](r *Registry, point Point[T], item T) {
	r.items[point.name] = append(r.items[point.name], item)
}

// All 返回扩展点的全部实现，按登记的顺序。
func All[T any](r *Registry, point Point[T]) []T {
	items := make([]T, 0, len(r.items[point.name]))
	for _, item := range r.items[point.name] {
		items = append(items, item.(T))
	}
	return items
}
