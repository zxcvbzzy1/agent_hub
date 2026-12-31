package mongo

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
)

type cardDoc struct {
	AgentID       string   `bson:"agent_id"`
	Name          string   `bson:"name"`
	Type          string   `bson:"type"`
	ParentAgentID string   `bson:"parent_agent_id"`
	Temporary     bool     `bson:"temporary"`
	Lead          bool     `bson:"lead"`
	Status        string   `bson:"status"`
	Step          string   `bson:"step"`
	Error         string   `bson:"error"`
	Executions    []string `bson:"executions"`
	Confirmations []string `bson:"confirmations"`
}

type runDoc struct {
	ID              string         `bson:"_id"`
	ConversationID  string         `bson:"conversation_id"`
	MessageID       string         `bson:"message_id"`
	OwnerID         string         `bson:"owner_id"`
	Mode            string         `bson:"mode"`
	Prompt          string         `bson:"prompt"`
	LeadAgentID     string         `bson:"lead_agent_id"`
	AvailableAgents []string       `bson:"available_agent_ids"`
	RequiredAgents  []string       `bson:"required_agent_ids"`
	WorkspaceID     string         `bson:"workspace_id"`
	MemoryWrite     bool           `bson:"memory_write"`
	Knowledge       knowledgeDoc   `bson:"knowledge"`
	Status          string         `bson:"status"`
	CancelRequested bool           `bson:"cancel_requested"`
	Final           string         `bson:"final"`
	Error           string         `bson:"error"`
	ErrorCode       string         `bson:"error_code"`
	Plan            map[string]any `bson:"plan"`
	Health          map[string]any `bson:"execution_health"`
	Agents          []cardDoc      `bson:"agents"`
	Launched        bool           `bson:"launched"`
	Cursor          string         `bson:"cursor"`
	CreatedAt       clock.Seconds  `bson:"created_at"`
	StartedAt       clock.Seconds  `bson:"started_at"`
	FinishedAt      clock.Seconds  `bson:"finished_at"`
	UpdatedAt       clock.Seconds  `bson:"updated_at"`
}

func cardDocs(cards []interfaces.CardRecord) []cardDoc {
	docs := make([]cardDoc, 0, len(cards))
	for _, card := range cards {
		docs = append(docs, cardDoc(card))
	}
	return docs
}

func newRunDoc(r interfaces.RunRecord) runDoc {
	return runDoc{
		ID: r.ID, ConversationID: r.ConversationID, MessageID: r.MessageID, OwnerID: r.OwnerID, Mode: r.Mode, Prompt: r.Prompt,
		LeadAgentID: r.LeadAgentID, AvailableAgents: r.AvailableAgents, RequiredAgents: r.RequiredAgents,
		WorkspaceID: r.WorkspaceID, MemoryWrite: r.MemoryWrite, Knowledge: knowledgeDoc(r.Knowledge), Status: r.Status, CancelRequested: r.CancelRequested,
		Final: r.Final, Error: r.Error, ErrorCode: r.ErrorCode, Plan: r.Plan, Health: r.Health, Agents: cardDocs(r.Agents),
		Launched: r.Launched, Cursor: r.Cursor, CreatedAt: r.CreatedAt, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt,
		UpdatedAt: r.UpdatedAt,
	}
}

func (d runDoc) item() interfaces.RunRecord {
	cards := make([]interfaces.CardRecord, 0, len(d.Agents))
	for _, card := range d.Agents {
		cards = append(cards, interfaces.CardRecord(card))
	}
	return interfaces.RunRecord{
		ID: d.ID, ConversationID: d.ConversationID, MessageID: d.MessageID, OwnerID: d.OwnerID, Mode: d.Mode, Prompt: d.Prompt,
		LeadAgentID: d.LeadAgentID, AvailableAgents: d.AvailableAgents, RequiredAgents: d.RequiredAgents,
		WorkspaceID: d.WorkspaceID, MemoryWrite: d.MemoryWrite, Knowledge: interfaces.KnowledgeScope(d.Knowledge), Status: d.Status, CancelRequested: d.CancelRequested,
		Final: d.Final, Error: d.Error, ErrorCode: d.ErrorCode, Plan: d.Plan, Health: d.Health, Agents: cards,
		Launched: d.Launched, Cursor: d.Cursor, CreatedAt: d.CreatedAt, StartedAt: d.StartedAt, FinishedAt: d.FinishedAt,
		UpdatedAt: d.UpdatedAt,
	}
}

var activeStatuses = bson.M{"$in": bson.A{interfaces.RunPending, interfaces.RunRunning}}

// Runs 实现任务仓储。
type Runs struct {
	collection[runDoc, interfaces.RunRecord]
}

// NewRuns 创建任务仓储。
func NewRuns(c *Client) *Runs {
	return &Runs{collection[runDoc, interfaces.RunRecord]{col: c.db.Collection(runsCollection), toItem: runDoc.item, missing: "任务不存在"}}
}

// Insert 保存新任务。
func (r *Runs) Insert(ctx context.Context, item interfaces.RunRecord) error {
	return r.insert(ctx, newRunDoc(item))
}

// Get 返回任务。
func (r *Runs) Get(ctx context.Context, id string) (interfaces.RunRecord, error) {
	return r.findOne(ctx, bson.M{"_id": id})
}

// FindOwned 返回自己的任务。
func (r *Runs) FindOwned(ctx context.Context, id, ownerID string) (interfaces.RunRecord, error) {
	return r.findOne(ctx, bson.M{"_id": id, "owner_id": ownerID})
}

// ListByConversation 返回会话的任务，新的在前。
func (r *Runs) ListByConversation(ctx context.Context, conversationID string, limit int) ([]interfaces.RunRecord, error) {
	return r.find(ctx, bson.M{"conversation_id": conversationID}, newestFirst, limit)
}

// FindActive 返回会话里进行中的任务，有多个时返回最新的。
func (r *Runs) FindActive(ctx context.Context, conversationID string) (interfaces.RunRecord, error) {
	items, err := r.find(ctx, bson.M{"conversation_id": conversationID, "status": activeStatuses}, newestFirst, 1)
	if err != nil {
		return interfaces.RunRecord{}, err
	}
	if len(items) == 0 {
		return interfaces.RunRecord{}, fault.NotFound(r.missing)
	}
	return items[0], nil
}

// ListByOwner 返回自己进行中或已经结束的任务，新的在前。
func (r *Runs) ListByOwner(ctx context.Context, ownerID string, active bool, limit int) ([]interfaces.RunRecord, error) {
	status := activeStatuses
	if !active {
		status = bson.M{"$not": activeStatuses}
	}
	return r.find(ctx, bson.M{"owner_id": ownerID, "status": status}, newestFirst, limit)
}

// ListUnfinished 返回所有进行中的任务编号，供后台继续处理。
func (r *Runs) ListUnfinished(ctx context.Context, limit int) ([]string, error) {
	items, err := r.find(ctx, bson.M{"status": activeStatuses}, oldestFirst, limit)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids, nil
}

// MarkLaunched 记录任务已经发给 agent_flow。
func (r *Runs) MarkLaunched(ctx context.Context, id, workspaceID string) error {
	_, err := r.updateOne(ctx, bson.M{"_id": id}, bson.M{"launched": true, "workspace_id": workspaceID})
	return err
}

// RequestCancel 记录取消请求。
func (r *Runs) RequestCancel(ctx context.Context, id string) error {
	_, err := r.updateOne(ctx, bson.M{"_id": id}, bson.M{"cancel_requested": true})
	return err
}

// SaveProgress 保存任务的进度，不会清除取消标记。
func (r *Runs) SaveProgress(ctx context.Context, item interfaces.RunRecord) error {
	set := bson.M{
		"status": item.Status, "final": item.Final, "error": item.Error, "error_code": item.ErrorCode, "plan": item.Plan,
		"execution_health": item.Health, "agents": cardDocs(item.Agents), "cursor": item.Cursor,
		"started_at": item.StartedAt, "finished_at": item.FinishedAt, "updated_at": item.UpdatedAt,
	}
	if item.CancelRequested {
		set["cancel_requested"] = true
	}
	_, err := r.updateOne(ctx, bson.M{"_id": item.ID}, set)
	return err
}

// Delete 删除任务。
func (r *Runs) Delete(ctx context.Context, id string) error {
	return r.deleteMany(ctx, bson.M{"_id": id})
}
