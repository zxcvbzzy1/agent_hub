package interfaces

import (
	"context"
	"io"

	"agenthub/internal/shared/clock"
)

// 会话可以查哪些知识库。
const (
	KnowledgeAll      = "all"
	KnowledgeSelected = "selected"
	KnowledgeOff      = "off"
)

// KnowledgeScope 是会话可以查的知识库，BaseIDs 只在 Mode 是 selected 时使用。
type KnowledgeScope struct {
	Mode    string
	BaseIDs []string
}

// KnowledgeBaseRecord 是一个知识库。
type KnowledgeBaseRecord struct {
	ID            string
	Name          string
	Description   string
	DocumentCount int
	ReadyCount    int
	Size          int64
	CreatedAt     clock.Seconds
	UpdatedAt     clock.Seconds
}

// KnowledgeBaseChanges 是对知识库的修改，nil 表示不变。
type KnowledgeBaseChanges struct {
	Name        *string
	Description *string
}

// KnowledgeDocumentRecord 是一份资料。Status 是 waiting、parsing、embedding、ready 或 failed。
type KnowledgeDocumentRecord struct {
	ID             string
	BaseID         string
	Name           string
	Size           int64
	Status         string
	Error          string
	EmbeddingError string
	ChunkCount     int
	PageCount      int
	CreatedAt      clock.Seconds
	UpdatedAt      clock.Seconds
}

// KnowledgeDocumentRef 指向知识库里的一份资料。
type KnowledgeDocumentRef struct {
	OwnerID    string
	BaseID     string
	DocumentID string
}

// KnowledgeChunkRecord 是资料里的一段，Position 从 0 开始。没有页码的格式 Page 为 0。
type KnowledgeChunkRecord struct {
	Position int
	Heading  string
	Page     int
	Text     string
}

// KnowledgeHitRecord 是检索到的一段资料。
type KnowledgeHitRecord struct {
	BaseID       string
	DocumentID   string
	DocumentName string
	Chunk        KnowledgeChunkRecord
	KeywordScore float64
	Similarity   float64
	ByKeyword    bool
	ByVector     bool
}

// KnowledgeSearchRecord 是检索结果。Notice 是需要告诉用户的情况，例如向量服务不可用。
type KnowledgeSearchRecord struct {
	Hits   []KnowledgeHitRecord
	Notice string
}

// KnowledgeBases 管理自己的知识库。
type KnowledgeBases interface {
	ListKnowledgeBases(ctx context.Context, ownerID string) ([]KnowledgeBaseRecord, error)
	CreateKnowledgeBase(ctx context.Context, ownerID, name, description string) (KnowledgeBaseRecord, error)
	UpdateKnowledgeBase(ctx context.Context, ownerID, id string, changes KnowledgeBaseChanges) (KnowledgeBaseRecord, error)
	DeleteKnowledgeBase(ctx context.Context, ownerID, id string) error
	SearchKnowledge(ctx context.Context, ownerID string, baseIDs []string, query string) (KnowledgeSearchRecord, error)
}

// KnowledgeDocuments 管理知识库里的资料。
type KnowledgeDocuments interface {
	ListKnowledgeDocuments(ctx context.Context, ownerID, baseID string) ([]KnowledgeDocumentRecord, error)
	// UploadKnowledgeDocument 保存后立即返回，处理在后台进行。existed 表示已经有内容相同的资料。
	UploadKnowledgeDocument(ctx context.Context, ownerID, baseID, name string, content io.Reader) (item KnowledgeDocumentRecord, existed bool, err error)
	DeleteKnowledgeDocument(ctx context.Context, ref KnowledgeDocumentRef) error
	RetryKnowledgeDocument(ctx context.Context, ref KnowledgeDocumentRef) (KnowledgeDocumentRecord, error)
	ListKnowledgeChunks(ctx context.Context, ref KnowledgeDocumentRef, start, limit int) (KnowledgeDocumentRecord, []KnowledgeChunkRecord, error)
	DownloadKnowledgeDocument(ctx context.Context, ref KnowledgeDocumentRef) (KnowledgeDocumentRecord, io.ReadCloser, error)
}
