package mongo

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
)

type fileDoc struct {
	ID        string        `bson:"_id"`
	OwnerID   string        `bson:"owner_id"`
	Name      string        `bson:"name"`
	MimeType  string        `bson:"mime_type"`
	Size      int64         `bson:"size"`
	SHA256    string        `bson:"sha256"`
	Status    string        `bson:"status"`
	ExpiresAt clock.Seconds `bson:"expires_at"`
	CreatedAt clock.Seconds `bson:"created_at"`
}

// Files 实现附件仓储。
type Files struct {
	collection[fileDoc, interfaces.FileRecord]
}

// NewFiles 创建附件仓储。
func NewFiles(c *Client) *Files {
	return &Files{collection[fileDoc, interfaces.FileRecord]{col: c.db.Collection(filesCollection), missing: "文件不存在",
		toItem: func(d fileDoc) interfaces.FileRecord { return interfaces.FileRecord(d) }}}
}

// Create 保存附件记录。
func (r *Files) Create(ctx context.Context, f interfaces.FileRecord) error {
	return r.insert(ctx, fileDoc(f))
}

// Get 返回附件记录。
func (r *Files) Get(ctx context.Context, id string) (interfaces.FileRecord, error) {
	return r.findOne(ctx, bson.M{"_id": id})
}

// GetMany 返回多个附件，按 ids 的顺序，重复和不存在的编号会被忽略。
func (r *Files) GetMany(ctx context.Context, ids []string) ([]interfaces.FileRecord, error) {
	found, err := r.find(ctx, bson.M{"_id": bson.M{"$in": ids}}, oldestFirst, 0)
	if err != nil {
		return nil, err
	}
	records := make(map[string]interfaces.FileRecord, len(found))
	for _, item := range found {
		records[item.ID] = item
	}
	items := make([]interfaces.FileRecord, 0, len(found))
	for _, id := range ids {
		if item, ok := records[id]; ok {
			items = append(items, item)
			delete(records, id)
		}
	}
	return items, nil
}

// ListAttached 返回已经发送过的附件，编号随时间递增，新的在前。
func (r *Files) ListAttached(ctx context.Context, ownerID, before string, limit int) ([]interfaces.FileRecord, error) {
	filter := bson.M{"owner_id": ownerID, "status": interfaces.FileAttached}
	if before != "" {
		filter["_id"] = bson.M{"$lt": before}
	}
	return r.find(ctx, filter, bson.D{{Key: "_id", Value: -1}}, limit)
}

// ListStale 返回过期的暂存附件，以及没有删除干净的附件。
func (r *Files) ListStale(ctx context.Context, now clock.Seconds, limit int) ([]interfaces.FileRecord, error) {
	return r.find(ctx, bson.M{"$or": bson.A{
		bson.M{"status": interfaces.FilePending, "expires_at": bson.M{"$lte": now}},
		bson.M{"status": interfaces.FileDeleting},
	}}, oldestFirst, limit)
}

// SetStatus 只在当前状态属于 from 时修改。
func (r *Files) SetStatus(ctx context.Context, id string, from []string, to string, expiresAt clock.Seconds) (bool, error) {
	return r.updateOne(ctx, bson.M{"_id": id, "status": bson.M{"$in": from}}, bson.M{"status": to, "expires_at": expiresAt})
}

type linkDoc struct {
	FileID         string        `bson:"file_id"`
	MessageID      string        `bson:"message_id"`
	ConversationID string        `bson:"conversation_id"`
	CreatedAt      clock.Seconds `bson:"created_at"`
}

// FileLinks 记录附件用在哪些消息里。
type FileLinks struct {
	collection[linkDoc, interfaces.LinkRecord]
}

// NewFileLinks 创建附件关系仓储。
func NewFileLinks(c *Client) *FileLinks {
	return &FileLinks{collection[linkDoc, interfaces.LinkRecord]{col: c.db.Collection(fileLinksCollection), missing: "文件关系不存在",
		toItem: func(d linkDoc) interfaces.LinkRecord { return interfaces.LinkRecord(d) }}}
}

// Add 保存关系，已经存在的不重复保存。
func (r *FileLinks) Add(ctx context.Context, links []interfaces.LinkRecord) error {
	if len(links) == 0 {
		return nil
	}
	writes := make([]mongo.WriteModel, 0, len(links))
	for _, link := range links {
		writes = append(writes, mongo.NewUpdateOneModel().SetUpsert(true).
			SetFilter(bson.M{"file_id": link.FileID, "message_id": link.MessageID}).
			SetUpdate(bson.M{"$setOnInsert": bson.M{"conversation_id": link.ConversationID, "created_at": link.CreatedAt}}))
	}
	if _, err := r.col.BulkWrite(ctx, writes, options.BulkWrite().SetOrdered(false)); err != nil {
		return fmt.Errorf("add file links: %w", err)
	}
	return nil
}

// RemoveByMessage 删除一条消息的附件关系。
func (r *FileLinks) RemoveByMessage(ctx context.Context, messageID string) error {
	return r.deleteMany(ctx, bson.M{"message_id": messageID})
}

// RemoveByConversation 删除会话的附件关系。
func (r *FileLinks) RemoveByConversation(ctx context.Context, conversationID string) error {
	return r.deleteMany(ctx, bson.M{"conversation_id": conversationID})
}

// ListByFile 返回使用这个附件的消息。
func (r *FileLinks) ListByFile(ctx context.Context, fileID string) ([]interfaces.LinkRecord, error) {
	return r.find(ctx, bson.M{"file_id": fileID}, oldestFirst, 0)
}

type artifactDoc struct {
	ID          string        `bson:"_id"`
	OwnerID     string        `bson:"owner_id"`
	Name        string        `bson:"name"`
	ContentType string        `bson:"content_type"`
	Size        int64         `bson:"size"`
	CreatedAt   clock.Seconds `bson:"created_at"`
}

// Artifacts 实现上传产物的仓储。
type Artifacts struct {
	collection[artifactDoc, interfaces.ArtifactRecord]
}

// NewArtifacts 创建产物仓储。
func NewArtifacts(c *Client) *Artifacts {
	return &Artifacts{collection[artifactDoc, interfaces.ArtifactRecord]{col: c.db.Collection(artifactsCollection), missing: "产物不存在",
		toItem: func(d artifactDoc) interfaces.ArtifactRecord { return interfaces.ArtifactRecord(d) }}}
}

// Create 保存产物记录。
func (r *Artifacts) Create(ctx context.Context, a interfaces.ArtifactRecord) error {
	return r.insert(ctx, artifactDoc(a))
}

// FindOwned 返回自己上传的产物。
func (r *Artifacts) FindOwned(ctx context.Context, id, ownerID string) (interfaces.ArtifactRecord, error) {
	return r.findOne(ctx, bson.M{"_id": id, "owner_id": ownerID})
}

// ListOwned 返回自己上传的产物，新的在前。
func (r *Artifacts) ListOwned(ctx context.Context, ownerID string, limit int) ([]interfaces.ArtifactRecord, error) {
	return r.find(ctx, bson.M{"owner_id": ownerID}, newestFirst, limit)
}
