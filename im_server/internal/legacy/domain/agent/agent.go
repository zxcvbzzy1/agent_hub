// Package agent 定义智能体，以及怎样为一次任务选择智能体。
package agent

import (
	"slices"

	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/clock"
)

// 内置智能体的编号，与 agent_flow 一致。
const (
	DefaultLeadID    = "default_executor"
	DefaultPlannerID = "default_planner"
)

// 智能体的类型。
const (
	TypeExecutor = "executor"
	TypePlanner  = "planner"
)

// Agent 是用户可以看到的智能体。
type Agent struct {
	ID         string         `json:"agent_id"`
	Name       string         `json:"name"`
	Type       string         `json:"agent_type"`
	ContextID  string         `json:"context_id"`
	RolePrompt string         `json:"role_prompt"`
	Metadata   map[string]any `json:"metadata"`
	OwnerID    string         `json:"owner_user_id"`
	Builtin    bool           `json:"builtin"`
	ToolNames  []string       `json:"tool_names"`
	ToolFields []string       `json:"tool_fields"`
	CreatedAt  clock.Seconds  `json:"created_at"`
	UpdatedAt  clock.Seconds  `json:"updated_at"`
}

// Draft 是新建智能体的内容。
type Draft struct {
	Name       string
	Type       string
	RolePrompt string
	Metadata   map[string]any
	Tools      *ToolSelection
}

// Changes 是对智能体的修改，nil 表示不变。
type Changes struct {
	Name       *string
	RolePrompt *string
	Metadata   map[string]any
	Tools      *ToolSelection
}

// ToolSelection 是智能体可以使用的工具。
type ToolSelection struct {
	Names  []string `json:"tool_names"`
	Fields []string `json:"tool_fields"`
}

// Tool 是工具目录里的一项。
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Field       string         `json:"field"`
	InputSchema map[string]any `json:"input_schema"`
}

// BuilderTurn 是创建助手对话里的一条内容。
type BuilderTurn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// BuilderReply 是创建助手的回复和当前草稿。
type BuilderReply struct {
	Reply string         `json:"reply"`
	Draft map[string]any `json:"draft"`
	Ready bool           `json:"ready"`
}

// Lineup 是一次任务的主智能体、可以参与的智能体和必须参与的智能体。
type Lineup struct {
	LeadID    string
	Available []string
	Required  []string
}

// SelectLineup 决定由谁处理一条消息。
// 点名一个时由它作为主智能体；点名多个时主智能体不变，被点名的必须参与。
// 计划模式由规划智能体带队，原来的主智能体作为执行者参与。
func SelectLineup(mode run.Mode, lead string, members, mentions []string, visible []Agent) Lineup {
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
			pool = append(pool, item.ID)
		}
	}
	if mode == run.ModePlan && types[lead] != TypePlanner {
		pool, lead = append([]string{lead}, pool...), DefaultPlannerID
	} else if mode != run.ModePlan && types[lead] == TypePlanner {
		lead = DefaultLeadID
	}
	available := executors(append(slices.Clone(required), pool...), types, lead)
	return Lineup{LeadID: lead, Available: available, Required: executors(required, types, lead)}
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
