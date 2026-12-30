package mongo

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"go.mongodb.org/mongo-driver/v2/bson"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
)

// eventDoc 保存编码后的事件，读取历史时不需要重新解析。
type eventDoc struct {
	ID             string        `bson:"_id"`
	Name           string        `bson:"name"`
	ConversationID string        `bson:"conversation_id"`
	RunID          string        `bson:"run_id"`
	MessageID      string        `bson:"message_id"`
	Body           string        `bson:"body"`
	Pushed         bool          `bson:"pushed"`
	CreatedAt      clock.Seconds `bson:"created_at"`
}

func (d eventDoc) item() interfaces.EventRecord {
	return interfaces.EventRecord{ID: d.ID, Name: d.Name, ConversationID: d.ConversationID, RunID: d.RunID, MessageID: d.MessageID,
		Body: json.RawMessage(d.Body), CreatedAt: d.CreatedAt}
}

// Events 实现业务事件仓储。
type Events struct {
	collection[eventDoc, interfaces.EventRecord]
}

// NewEvents 创建事件仓储。
func NewEvents(c *Client) *Events {
	return &Events{collection[eventDoc, interfaces.EventRecord]{col: c.db.Collection(eventsCollection), toItem: eventDoc.item, missing: "事件不存在"}}
}

// Insert 保存事件，编号重复时返回 false。
func (r *Events) Insert(ctx context.Context, record interfaces.EventRecord) (bool, error) {
	err := r.insert(ctx, eventDoc{ID: record.ID, Name: record.Name, ConversationID: record.ConversationID,
		RunID: record.RunID, MessageID: record.MessageID, Body: string(record.Body), CreatedAt: record.CreatedAt})
	if fault.Is(err, fault.KindConflict) {
		return false, nil
	}
	return err == nil, err
}

// MarkPushed 记录事件已经推送。
func (r *Events) MarkPushed(ctx context.Context, ids []string) error {
	if _, err := r.col.UpdateMany(ctx, bson.M{"_id": bson.M{"$in": ids}}, bson.M{"$set": bson.M{"pushed": true}}); err != nil {
		return fmt.Errorf("mark events pushed: %w", err)
	}
	return nil
}

// ListUnpushed 返回还没有推送的事件，旧的在前。
func (r *Events) ListUnpushed(ctx context.Context, before clock.Seconds, limit int) ([]interfaces.EventRecord, error) {
	return r.find(ctx, bson.M{"pushed": false, "created_at": bson.M{"$lt": before}}, oldestFirst, limit)
}

// ListRecent 返回会话最近的事件，按时间升序。
func (r *Events) ListRecent(ctx context.Context, conversationID string, limit int) ([]interfaces.EventRecord, error) {
	items, err := r.find(ctx, bson.M{"conversation_id": conversationID}, newestFirst, limit)
	slices.Reverse(items)
	return items, err
}

// DeleteByRun 删除一个任务的事件。
func (r *Events) DeleteByRun(ctx context.Context, runID string) error {
	return r.deleteMany(ctx, bson.M{"run_id": runID})
}

// DeleteByConversation 删除会话的事件。
func (r *Events) DeleteByConversation(ctx context.Context, conversationID string) error {
	return r.deleteMany(ctx, bson.M{"conversation_id": conversationID})
}
