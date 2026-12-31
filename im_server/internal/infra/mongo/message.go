package mongo

import (
	"context"
	"fmt"
	"slices"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
)

type partDoc struct {
	Type        string         `bson:"type"`
	Text        string         `bson:"text,omitempty"`
	Language    string         `bson:"language,omitempty"`
	URL         string         `bson:"url,omitempty"`
	Name        string         `bson:"name,omitempty"`
	MimeType    string         `bson:"mime_type,omitempty"`
	Size        int64          `bson:"size,omitempty"`
	ArtifactID  string         `bson:"artifact_id,omitempty"`
	FileID      string         `bson:"file_id,omitempty"`
	Diff        string         `bson:"diff,omitempty"`
	Title       string         `bson:"title,omitempty"`
	Description string         `bson:"description,omitempty"`
	Metadata    map[string]any `bson:"metadata,omitempty"`
}

type messageDoc struct {
	ID             string         `bson:"_id"`
	ConversationID string         `bson:"conversation_id"`
	SenderType     string         `bson:"sender_type"`
	SenderID       string         `bson:"sender_id"`
	Parts          []partDoc      `bson:"parts"`
	Mentions       []string       `bson:"mentions"`
	ReplyTo        string         `bson:"reply_to"`
	QuoteOf        string         `bson:"quote_of"`
	RunID          string         `bson:"run_id"`
	Status         string         `bson:"status"`
	ClientID       string         `bson:"client_message_id,omitempty"`
	Metadata       map[string]any `bson:"metadata"`
	CreatedAt      clock.Seconds  `bson:"created_at"`
	UpdatedAt      clock.Seconds  `bson:"updated_at"`
}

func newMessageDoc(m interfaces.MessageRecord) messageDoc {
	doc := messageDoc{
		ID: m.ID, ConversationID: m.ConversationID, SenderType: m.SenderType, SenderID: m.SenderID, Mentions: m.Mentions,
		ReplyTo: m.ReplyTo, QuoteOf: m.QuoteOf, RunID: m.RunID, Status: m.Status, ClientID: m.ClientID,
		Metadata: m.Metadata, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
	for _, part := range m.Parts {
		doc.Parts = append(doc.Parts, partDoc(part))
	}
	return doc
}

func (d messageDoc) item() interfaces.MessageRecord {
	parts := make([]interfaces.PartRecord, 0, len(d.Parts))
	for _, part := range d.Parts {
		parts = append(parts, interfaces.PartRecord(part))
	}
	return interfaces.MessageRecord{
		ID: d.ID, ConversationID: d.ConversationID, SenderType: d.SenderType, SenderID: d.SenderID, Parts: parts,
		Mentions: d.Mentions, ReplyTo: d.ReplyTo, QuoteOf: d.QuoteOf, RunID: d.RunID, Status: d.Status,
		ClientID: d.ClientID, Metadata: d.Metadata, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

type actionDoc struct {
	ID             string         `bson:"_id"`
	MessageID      string         `bson:"message_id"`
	ConversationID string         `bson:"conversation_id"`
	Type           string         `bson:"type"`
	ActorID        string         `bson:"actor_id"`
	Payload        map[string]any `bson:"payload"`
	CreatedAt      clock.Seconds  `bson:"created_at"`
}

// Messages 实现消息仓储，操作记录跟随消息保存。
type Messages struct {
	collection[messageDoc, interfaces.MessageRecord]
	actions *mongo.Collection
}

// NewMessages 创建消息仓储。
func NewMessages(c *Client) *Messages {
	return &Messages{actions: c.db.Collection(actionsCollection), collection: collection[messageDoc, interfaces.MessageRecord]{
		col: c.db.Collection(messagesCollection), toItem: messageDoc.item, missing: "消息不存在"}}
}

// Insert 保存消息。
func (r *Messages) Insert(ctx context.Context, m interfaces.MessageRecord) error {
	return r.insert(ctx, newMessageDoc(m))
}

// Get 返回一条消息。
func (r *Messages) Get(ctx context.Context, id string) (interfaces.MessageRecord, error) {
	return r.findOne(ctx, bson.M{"_id": id})
}

// Exists 判断消息是否已经保存。
func (r *Messages) Exists(ctx context.Context, id string) (bool, error) {
	_, err := r.Get(ctx, id)
	if fault.Is(err, fault.KindNotFound) {
		return false, nil
	}
	return err == nil, err
}

// FindByClientID 按前端生成的编号查询，用来识别重复提交。
func (r *Messages) FindByClientID(ctx context.Context, senderID, clientID string) (interfaces.MessageRecord, error) {
	return r.findOne(ctx, bson.M{"sender_id": senderID, "client_message_id": clientID})
}

func earlierThan(m interfaces.MessageRecord) bson.A {
	return bson.A{
		bson.M{"created_at": bson.M{"$lt": m.CreatedAt}},
		bson.M{"created_at": m.CreatedAt, "_id": bson.M{"$lt": m.ID}},
	}
}

// ListWindow 返回 beforeID 之前的一页消息，按时间升序，以及更早是否还有。
func (r *Messages) ListWindow(ctx context.Context, conversationID, beforeID string, limit int) ([]interfaces.MessageRecord, bool, error) {
	filter := bson.M{"conversation_id": conversationID}
	if beforeID != "" {
		anchor, err := r.findOne(ctx, bson.M{"_id": beforeID, "conversation_id": conversationID})
		if err != nil {
			return nil, false, err
		}
		filter["$or"] = earlierThan(anchor)
	}
	items, err := r.find(ctx, filter, newestFirst, limit+1)
	if err != nil {
		return nil, false, err
	}
	page := items[:min(limit, len(items))]
	slices.Reverse(page)
	return page, len(items) > limit, nil
}

// ListBefore 返回一条消息之前的若干条消息，按时间升序。
func (r *Messages) ListBefore(ctx context.Context, m interfaces.MessageRecord, limit int) ([]interfaces.MessageRecord, error) {
	items, err := r.find(ctx, bson.M{"conversation_id": m.ConversationID, "$or": earlierThan(m)}, newestFirst, limit)
	slices.Reverse(items)
	return items, err
}

// ListByRun 返回一个任务的全部消息，包括启动它的用户消息。
func (r *Messages) ListByRun(ctx context.Context, runID string) ([]interfaces.MessageRecord, error) {
	return r.find(ctx, bson.M{"run_id": runID}, oldestFirst, 0)
}

// AssignRun 把任务关联到消息，只在 run_id 仍是 previous 时修改。
func (r *Messages) AssignRun(ctx context.Context, messageID, previous string, to interfaces.Placement) (bool, error) {
	set := bson.M{"run_id": to.RunID, "status": to.Status}
	if to.CreatedAt != 0 {
		set["created_at"] = to.CreatedAt
	}
	return r.updateOne(ctx, bson.M{"_id": messageID, "run_id": previous}, set)
}

// ListQueued 返回会话里排队的消息，按发送的顺序。
func (r *Messages) ListQueued(ctx context.Context, conversationID string) ([]interfaces.MessageRecord, error) {
	return r.find(ctx, bson.M{"conversation_id": conversationID, "status": interfaces.MessageQueued}, oldestFirst, 0)
}

// QueuedConversations 返回有消息在排队的会话。
func (r *Messages) QueuedConversations(ctx context.Context) ([]string, error) {
	var ids []string
	if err := r.col.Distinct(ctx, "conversation_id", bson.M{"status": interfaces.MessageQueued}).Decode(&ids); err != nil {
		return nil, fmt.Errorf("list queued conversations: %w", err)
	}
	return ids, nil
}

// SetRunStatus 更新消息状态，只在消息仍属于这个任务时修改。
func (r *Messages) SetRunStatus(ctx context.Context, messageID, runID, status string) error {
	_, err := r.updateOne(ctx, bson.M{"_id": messageID, "run_id": runID}, bson.M{"status": status})
	return err
}

// SetMetadata 替换消息的附加信息。
func (r *Messages) SetMetadata(ctx context.Context, id string, metadata map[string]any) error {
	_, err := r.updateOne(ctx, bson.M{"_id": id}, bson.M{"metadata": metadata})
	return err
}

// Delete 删除一条消息和它的操作记录。
func (r *Messages) Delete(ctx context.Context, id string) error {
	if _, err := r.actions.DeleteMany(ctx, bson.M{"message_id": id}); err != nil {
		return fmt.Errorf("delete message actions: %w", err)
	}
	return r.deleteMany(ctx, bson.M{"_id": id})
}

// RemoveByConversation 删除会话的全部消息和操作记录。
func (r *Messages) RemoveByConversation(ctx context.Context, conversationID string) error {
	if _, err := r.actions.DeleteMany(ctx, bson.M{"conversation_id": conversationID}); err != nil {
		return fmt.Errorf("delete conversation actions: %w", err)
	}
	return r.deleteMany(ctx, bson.M{"conversation_id": conversationID})
}

// InsertAction 保存用户对消息的操作。
func (r *Messages) InsertAction(ctx context.Context, conversationID string, a interfaces.ActionRecord) error {
	_, err := r.actions.InsertOne(ctx, actionDoc{ID: a.ID, MessageID: a.MessageID, ConversationID: conversationID,
		Type: a.Type, ActorID: a.ActorID, Payload: a.Payload, CreatedAt: a.CreatedAt})
	if err != nil {
		return fmt.Errorf("insert action: %w", err)
	}
	return nil
}

// Counts 返回各个会话的消息数。
func (r *Messages) Counts(ctx context.Context, conversationIDs []string) (map[string]int, error) {
	var rows []struct {
		ID    string `bson:"_id"`
		Count int    `bson:"count"`
	}
	if err := r.aggregate(ctx, &rows, conversationIDs,
		bson.D{{Key: "$group", Value: bson.M{"_id": "$conversation_id", "count": bson.M{"$sum": 1}}}}); err != nil {
		return nil, err
	}
	counts := make(map[string]int, len(rows))
	for _, row := range rows {
		counts[row.ID] = row.Count
	}
	return counts, nil
}

// Latest 返回各个会话的最后一条消息。
func (r *Messages) Latest(ctx context.Context, conversationIDs []string) (map[string]interfaces.MessageRecord, error) {
	var rows []struct {
		ID   string     `bson:"_id"`
		Last messageDoc `bson:"last"`
	}
	if err := r.aggregate(ctx, &rows, conversationIDs,
		bson.D{{Key: "$sort", Value: append(bson.D{{Key: "conversation_id", Value: 1}}, newestFirst...)}},
		bson.D{{Key: "$group", Value: bson.M{"_id": "$conversation_id", "last": bson.M{"$first": "$$ROOT"}}}}); err != nil {
		return nil, err
	}
	latest := make(map[string]interfaces.MessageRecord, len(rows))
	for _, row := range rows {
		latest[row.ID] = row.Last.item()
	}
	return latest, nil
}

func (r *Messages) aggregate(ctx context.Context, rows any, conversationIDs []string, stages ...bson.D) error {
	pipeline := append(mongo.Pipeline{{{Key: "$match", Value: bson.M{"conversation_id": bson.M{"$in": conversationIDs}}}}}, stages...)
	cursor, err := r.col.Aggregate(ctx, pipeline)
	if err != nil {
		return fmt.Errorf("aggregate messages: %w", err)
	}
	if err := cursor.All(ctx, rows); err != nil {
		return fmt.Errorf("read message aggregate: %w", err)
	}
	return nil
}
