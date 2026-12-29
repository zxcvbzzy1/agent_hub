// Package deployment 定义智能体部署的网页和服务。
package deployment

import "agenthub/internal/domain/clock"

// Deployment 是一个部署。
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
