package agent

import (
	"context"
	"fmt"
	"io"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
)

// MaxKnowledgeFile 是一份资料的大小上限，和 agent_flow 一致。
const MaxKnowledgeFile = 50 << 20

// KnowledgeBase 是一个知识库。
type KnowledgeBase struct {
	ID            string        `json:"base_id"`
	Name          string        `json:"name"`
	Description   string        `json:"description"`
	DocumentCount int           `json:"document_count"`
	ReadyCount    int           `json:"ready_count"`
	Size          int64         `json:"size"`
	CreatedAt     clock.Seconds `json:"created_at"`
	UpdatedAt     clock.Seconds `json:"updated_at"`
}

// KnowledgeChanges 是对知识库的修改，nil 表示不变。
type KnowledgeChanges = interfaces.KnowledgeBaseChanges

// KnowledgeRef 指向知识库里的一份资料。
type KnowledgeRef = interfaces.KnowledgeDocumentRef

// KnowledgeDocument 是一份资料。
type KnowledgeDocument struct {
	ID             string        `json:"document_id"`
	BaseID         string        `json:"base_id"`
	Name           string        `json:"name"`
	Size           int64         `json:"size"`
	Status         string        `json:"status"`
	Error          string        `json:"error"`
	EmbeddingError string        `json:"embedding_error"`
	ChunkCount     int           `json:"chunk_count"`
	PageCount      int           `json:"page_count"`
	CreatedAt      clock.Seconds `json:"created_at"`
	UpdatedAt      clock.Seconds `json:"updated_at"`
}

// KnowledgeUpload 是上传的结果。Existed 表示已经有内容相同的资料，返回的是原来那份。
type KnowledgeUpload struct {
	KnowledgeDocument
	Existed bool `json:"existed"`
}

// KnowledgeChunk 是资料里的一段。
type KnowledgeChunk struct {
	Position int    `json:"position"`
	Heading  string `json:"heading"`
	Page     int    `json:"page"`
	Text     string `json:"text"`
}

// KnowledgePreview 是资料和它的一部分内容。
type KnowledgePreview struct {
	Document KnowledgeDocument `json:"document"`
	Chunks   []KnowledgeChunk  `json:"chunks"`
}

// KnowledgeHit 是检索到的一段资料。
type KnowledgeHit struct {
	BaseID       string         `json:"base_id"`
	DocumentID   string         `json:"document_id"`
	DocumentName string         `json:"document_name"`
	Chunk        KnowledgeChunk `json:"chunk"`
	KeywordScore float64        `json:"keyword_score"`
	Similarity   float64        `json:"similarity"`
	ByKeyword    bool           `json:"by_keyword"`
	ByVector     bool           `json:"by_vector"`
}

// KnowledgeResult 是检索结果。Notice 是需要告诉用户的情况。
type KnowledgeResult struct {
	Hits   []KnowledgeHit `json:"hits"`
	Notice string         `json:"notice"`
}

// KnowledgeService 管理自己的知识库和资料。数据都在 agent_flow，这里只转换格式。
type KnowledgeService struct {
	bases     interfaces.KnowledgeBases
	documents interfaces.KnowledgeDocuments
}

// NewKnowledgeService 创建知识库服务。
func NewKnowledgeService(bases interfaces.KnowledgeBases, documents interfaces.KnowledgeDocuments) *KnowledgeService {
	return &KnowledgeService{bases: bases, documents: documents}
}

// List 返回自己的知识库。
func (s *KnowledgeService) List(ctx context.Context, userID string) ([]KnowledgeBase, error) {
	records, err := s.bases.ListKnowledgeBases(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list knowledge bases: %w", err)
	}
	items := make([]KnowledgeBase, 0, len(records))
	for _, record := range records {
		items = append(items, KnowledgeBase(record))
	}
	return items, nil
}

// Create 新建知识库。
func (s *KnowledgeService) Create(ctx context.Context, userID, name, description string) (KnowledgeBase, error) {
	record, err := s.bases.CreateKnowledgeBase(ctx, userID, name, description)
	return KnowledgeBase(record), wrap("create knowledge base", err)
}

// Update 修改名称和说明。
func (s *KnowledgeService) Update(ctx context.Context, userID, id string, changes KnowledgeChanges) (KnowledgeBase, error) {
	record, err := s.bases.UpdateKnowledgeBase(ctx, userID, id, changes)
	return KnowledgeBase(record), wrap("update knowledge base", err)
}

// Delete 删除知识库和里面的全部资料。
func (s *KnowledgeService) Delete(ctx context.Context, userID, id string) error {
	return wrap("delete knowledge base", s.bases.DeleteKnowledgeBase(ctx, userID, id))
}

// Search 在一个知识库里检索。别人的知识库按不存在处理，没有结果。
func (s *KnowledgeService) Search(ctx context.Context, userID, id, query string) (KnowledgeResult, error) {
	record, err := s.bases.SearchKnowledge(ctx, userID, []string{id}, query)
	if err != nil {
		return KnowledgeResult{}, fmt.Errorf("search knowledge: %w", err)
	}
	result := KnowledgeResult{Hits: make([]KnowledgeHit, 0, len(record.Hits)), Notice: record.Notice}
	for _, hit := range record.Hits {
		result.Hits = append(result.Hits, KnowledgeHit{BaseID: hit.BaseID, DocumentID: hit.DocumentID,
			DocumentName: hit.DocumentName, Chunk: KnowledgeChunk(hit.Chunk), KeywordScore: hit.KeywordScore,
			Similarity: hit.Similarity, ByKeyword: hit.ByKeyword, ByVector: hit.ByVector})
	}
	return result, nil
}

// Documents 返回知识库里的资料。
func (s *KnowledgeService) Documents(ctx context.Context, userID, id string) ([]KnowledgeDocument, error) {
	records, err := s.documents.ListKnowledgeDocuments(ctx, userID, id)
	if err != nil {
		return nil, fmt.Errorf("list knowledge documents: %w", err)
	}
	items := make([]KnowledgeDocument, 0, len(records))
	for _, record := range records {
		items = append(items, KnowledgeDocument(record))
	}
	return items, nil
}

// Upload 上传资料，处理在后台进行。
func (s *KnowledgeService) Upload(ctx context.Context, userID, id, name string, content io.Reader) (KnowledgeUpload, error) {
	record, existed, err := s.documents.UploadKnowledgeDocument(ctx, userID, id, name, content)
	return KnowledgeUpload{KnowledgeDocument: KnowledgeDocument(record), Existed: existed}, wrap("upload knowledge document", err)
}

// DeleteDocument 删除资料。
func (s *KnowledgeService) DeleteDocument(ctx context.Context, ref KnowledgeRef) error {
	return wrap("delete knowledge document", s.documents.DeleteKnowledgeDocument(ctx, ref))
}

// Retry 重新处理失败的资料，或者补上没有算完的向量。
func (s *KnowledgeService) Retry(ctx context.Context, ref KnowledgeRef) (KnowledgeDocument, error) {
	record, err := s.documents.RetryKnowledgeDocument(ctx, ref)
	return KnowledgeDocument(record), wrap("retry knowledge document", err)
}

// Preview 按顺序返回资料解析后的内容。
func (s *KnowledgeService) Preview(ctx context.Context, ref KnowledgeRef, start, limit int) (KnowledgePreview, error) {
	record, records, err := s.documents.ListKnowledgeChunks(ctx, ref, start, limit)
	if err != nil {
		return KnowledgePreview{}, fmt.Errorf("list knowledge chunks: %w", err)
	}
	preview := KnowledgePreview{Document: KnowledgeDocument(record), Chunks: make([]KnowledgeChunk, 0, len(records))}
	for _, chunk := range records {
		preview.Chunks = append(preview.Chunks, KnowledgeChunk(chunk))
	}
	return preview, nil
}

// Download 返回原文件的名称和内容。
func (s *KnowledgeService) Download(ctx context.Context, ref KnowledgeRef) (string, io.ReadCloser, error) {
	record, content, err := s.documents.DownloadKnowledgeDocument(ctx, ref)
	return record.Name, content, wrap("download knowledge document", err)
}
