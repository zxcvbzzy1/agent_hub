// Package agent 是智能体业务：智能体、工具、技能、部署、长期记忆和工作目录。数据都保存在 agent_flow。
package agent

import "agenthub/internal/shared/clock"

// TypeExecutor 是没有指定类型时使用的智能体类型。
const TypeExecutor = "executor"

// 这里是智能体业务对外的 JSON 格式。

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

// ToolSelection 是智能体可以使用的工具。
type ToolSelection struct {
	Names  []string
	Fields []string
}

// Draft 是新建智能体的内容。
type Draft struct {
	Name       string
	Type       string
	RolePrompt string
	Metadata   map[string]any
	Tools      ToolSelection
}

// Changes 是对智能体的修改，nil 表示不变。
type Changes struct {
	Name       *string
	RolePrompt *string
	Metadata   map[string]any
	Tools      *ToolSelection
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

// Tool 是工具目录里的一项。
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Field       string         `json:"field"`
	InputSchema map[string]any `json:"input_schema"`
}

// Skill 是一个技能。技能对所有人可见，只有创建者可以修改。
type Skill struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Content     string   `json:"content"`
	Tags        []string `json:"tags"`
	OwnerID     string   `json:"owner_id"`
	Builtin     bool     `json:"builtin"`
}

// Deployment 是智能体部署的网页或服务。
type Deployment struct {
	ID        string        `json:"deployment_id"`
	RunID     string        `json:"run_id"`
	AgentID   string        `json:"agent_id"`
	Kind      string        `json:"kind"`
	Title     string        `json:"title"`
	URL       string        `json:"url"`
	Port      int           `json:"port"`
	Status    string        `json:"status"`
	Command   string        `json:"command"`
	Entry     string        `json:"entry"`
	Error     string        `json:"error"`
	CreatedAt clock.Seconds `json:"created_at"`
	LastSeen  clock.Seconds `json:"last_seen"`
}
