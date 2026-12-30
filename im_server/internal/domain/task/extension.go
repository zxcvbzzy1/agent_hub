package task

import (
	"agenthub/internal/domain"
	"agenthub/internal/kernel"
	"agenthub/internal/shared/fault"
)

// Interaction 处理一类需要用户处理的事项，例如智能体的提问和创建方案。没有对应类型的按工具审批处理。
type Interaction interface {
	// Kind 与 agent_flow 确认记录里的 kind 一致。
	Kind() string
	// AnswerID 返回保存回答的消息编号，相同的事项得到相同的结果。
	AnswerID(itemID string) string
	// Sync 处理与事项有关的运行事件，内容在 Task.Event。
	Sync(c *domain.Ctx) error
	// Answered 在 agent_flow 接受回答以后保存它，内容在 Task.Item。
	Answered(c *domain.Ctx) error
	// Close 在任务结束后关闭还没有处理的事项。
	Close(c *domain.Ctx) error
}

// ContextSource 在启动任务时提供固定上下文，追加到 Ctx.Pinned。
type ContextSource interface {
	Name() string
	Load(c *domain.Ctx) error
}

// 任务业务的扩展点。执行方式见 Modes。
var (
	Interactions   = kernel.NewPoint[Interaction]("task.interaction")
	ContextSources = kernel.NewPoint[ContextSource]("task.context-source")
)

// KindQuestion 是智能体的提问。没有登记过的类型是工具审批。
const KindQuestion = "question"

func findInteraction(registry *kernel.Registry, kind string) (Interaction, bool) {
	for _, one := range kernel.All(registry, Interactions) {
		if one.Kind() == kind {
			return one, true
		}
	}
	return nil, false
}

// Question 返回处理提问的能力，没有启用时返回错误。
func (s *Service) Question() (Interaction, error) {
	question, found := findInteraction(s.deps.Registry, KindQuestion)
	if !found {
		return nil, fault.Invalid("没有启用提问功能")
	}
	return question, nil
}

// LoadContext 收集固定上下文。
func (s *Service) LoadContext(c *domain.Ctx) error {
	for _, source := range kernel.All(s.deps.Registry, ContextSources) {
		if err := source.Load(c); err != nil {
			return wrap("load context "+source.Name(), err)
		}
	}
	return nil
}

// SyncInteraction 把与事项有关的事件交给对应的类型处理。
func (s *Service) SyncInteraction(c *domain.Ctx) error {
	e := runEvent(c.Task.Event)
	if !e.confirmation() {
		return nil
	}
	if one, found := findInteraction(s.deps.Registry, e.text("kind")); found {
		return wrap("sync "+one.Kind(), one.Sync(c))
	}
	return nil
}

// CloseInteractions 关闭任务里还没有处理的事项。
func (s *Service) CloseInteractions(c *domain.Ctx) error {
	for _, one := range kernel.All(s.deps.Registry, Interactions) {
		if err := one.Close(c); err != nil {
			return wrap("close "+one.Kind(), err)
		}
	}
	return nil
}
