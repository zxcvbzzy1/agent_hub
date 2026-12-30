package plugins

import (
	"agenthub/internal/domain/task"
	"agenthub/internal/kernel"
)

// modePlugin 提供计划模式：先列出计划，再逐步执行。普通模式是任务业务自带的，不能关闭。
type modePlugin struct{}

func (modePlugin) Name() string { return "mode" }

func (modePlugin) Register(r *kernel.Registry) { kernel.Add[task.Mode](r, task.Modes, planMode{}) }

type planMode struct{}

func (planMode) Name() string { return "plan" }

// Lead 由规划者带队，原来的主智能体作为执行者参与。
func (planMode) Lead(id, agentType string) (string, bool) {
	if agentType == task.TypePlanner {
		return id, false
	}
	return task.DefaultPlannerID, true
}
