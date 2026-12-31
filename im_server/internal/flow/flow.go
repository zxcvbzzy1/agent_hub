// Package flow 组织跨业务的流程：发消息、启动和跟踪任务、删除会话等。
//
// 每个流程是一串步骤，步骤由各个业务提供，通过 domain.Ctx 交换数据。这里只决定顺序，不写业务规则。
package flow

import (
	"context"
	"errors"
	"fmt"

	"agenthub/internal/domain"
)

// run 按顺序执行步骤。某一步失败时，按相反的顺序退回前面步骤占用的资源。
func run(c *domain.Ctx, steps ...domain.Step) error {
	for i, step := range steps {
		err := step.Run(c)
		if err == nil {
			continue
		}
		undone := undo(c, steps[:i])
		if errors.Is(err, domain.ErrDone) {
			return undone
		}
		return errors.Join(fmt.Errorf("%s: %w", step.Name, err), undone)
	}
	return nil
}

func undo(c *domain.Ctx, steps []domain.Step) error {
	// 请求已经取消时也要退回。
	original := c.Context
	c.Context = context.WithoutCancel(original)
	defer func() { c.Context = original }()
	var errs []error
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].Undo == nil {
			continue
		}
		if err := steps[i].Undo(c); err != nil {
			errs = append(errs, fmt.Errorf("undo %s: %w", steps[i].Name, err))
		}
	}
	return errors.Join(errs...)
}

func step(name string, action func(c *domain.Ctx) error) domain.Step {
	return domain.Step{Name: name, Run: action}
}
