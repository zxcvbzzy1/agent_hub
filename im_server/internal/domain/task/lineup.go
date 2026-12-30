package task

import (
	"slices"
	"strings"

	"agenthub/internal/domain"
	"agenthub/internal/kernel"
	"agenthub/internal/shared/fault"
)

// 内置智能体的编号和智能体的类型，与 agent_flow 一致。
const (
	DefaultLeadID    = "default_executor"
	DefaultPlannerID = "default_planner"
	AssistantID      = "agenthub_assistant"
	TypeExecutor     = "executor"
	TypePlanner      = "planner"
)

// ModeReact 由主智能体边想边做，是任务业务自带的执行方式，其他方式由插件提供。
const ModeReact = "react"

// Mode 是一种执行方式。
type Mode interface {
	Name() string
	// Lead 决定由谁带队。joins 表示原来的主智能体改为普通成员参与。
	Lead(id, agentType string) (lead string, joins bool)
}

// Modes 是执行方式的扩展点。
var Modes = kernel.NewPoint[Mode]("task.mode")

type reactMode struct{}

func (reactMode) Name() string { return ModeReact }

// Lead 不允许规划者带队，它只能制定计划。
func (reactMode) Lead(id, agentType string) (string, bool) {
	if agentType == TypePlanner {
		return DefaultLeadID, false
	}
	return id, false
}

func modes(registry *kernel.Registry) []Mode {
	return append([]Mode{reactMode{}}, kernel.All(registry, Modes)...)
}

func findMode(registry *kernel.Registry, name string) (Mode, error) {
	all := modes(registry)
	names := make([]string, 0, len(all))
	for _, mode := range all {
		if mode.Name() == name {
			return mode, nil
		}
		names = append(names, mode.Name())
	}
	return nil, fault.Invalid("mode 必须是 " + strings.Join(names, " 或 "))
}

// Lineup 是一次任务的主智能体、可以参与的智能体和必须参与的智能体。
type Lineup struct {
	LeadID    string
	Available []string
	Required  []string
}

// selectLineup 决定由谁处理一条消息。
// 点名一个时由它作为主智能体；点名多个时主智能体不变，被点名的必须参与。
func selectLineup(mode Mode, lead string, members, mentions []string, visible []domain.VisibleAgent) Lineup {
	types := make(map[string]string, len(visible))
	for _, item := range visible {
		types[item.ID] = item.Type
	}
	if types[lead] == "" {
		lead = DefaultLeadID
	}
	required := existing(mentions, types)
	if len(required) == 1 {
		lead, required = required[0], []string{}
	}
	pool := existing(members, types)
	if len(members) == 0 {
		for _, item := range visible {
			// 内置助手用来处理新会话，需要它参与时由用户点名或加入成员。
			if item.ID != AssistantID {
				pool = append(pool, item.ID)
			}
		}
	}
	chosen, joins := mode.Lead(lead, types[lead])
	if joins {
		pool = append([]string{lead}, pool...)
	}
	available := executors(append(slices.Clone(required), pool...), types, chosen)
	return Lineup{LeadID: chosen, Available: available, Required: executors(required, types, chosen)}
}

func existing(ids []string, types map[string]string) []string {
	kept := []string{}
	for _, id := range ids {
		if types[id] != "" && !slices.Contains(kept, id) {
			kept = append(kept, id)
		}
	}
	return kept
}

func executors(ids []string, types map[string]string, lead string) []string {
	kept := []string{}
	for _, id := range ids {
		if id != lead && types[id] == TypeExecutor && !slices.Contains(kept, id) {
			kept = append(kept, id)
		}
	}
	return kept
}
