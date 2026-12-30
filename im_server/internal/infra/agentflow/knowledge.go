package agentflow

import (
	"context"
	"io"

	pb "agenthub/gen/agentflow/v1"

	"agenthub/internal/infra/interfaces"
)

var documentStatuses = map[pb.KnowledgeDocumentStatus]string{
	pb.KnowledgeDocumentStatus_KNOWLEDGE_DOCUMENT_STATUS_WAITING:   "waiting",
	pb.KnowledgeDocumentStatus_KNOWLEDGE_DOCUMENT_STATUS_PARSING:   "parsing",
	pb.KnowledgeDocumentStatus_KNOWLEDGE_DOCUMENT_STATUS_EMBEDDING: "embedding",
	pb.KnowledgeDocumentStatus_KNOWLEDGE_DOCUMENT_STATUS_READY:     "ready",
	pb.KnowledgeDocumentStatus_KNOWLEDGE_DOCUMENT_STATUS_FAILED:    "failed",
}

func toKnowledgeBase(item *pb.KnowledgeBase) interfaces.KnowledgeBaseRecord {
	return interfaces.KnowledgeBaseRecord{ID: item.GetBaseId(), Name: item.GetName(), Description: item.GetDescription(),
		DocumentCount: int(item.GetDocumentCount()), ReadyCount: int(item.GetReadyCount()), Size: item.GetSize(),
		CreatedAt: seconds(item.GetCreatedAt()), UpdatedAt: seconds(item.GetUpdatedAt())}
}

func toKnowledgeDocument(item *pb.KnowledgeDocument) interfaces.KnowledgeDocumentRecord {
	return interfaces.KnowledgeDocumentRecord{ID: item.GetDocumentId(), BaseID: item.GetBaseId(), Name: item.GetName(),
		Size: item.GetSize(), Status: documentStatuses[item.GetStatus()], Error: item.GetError(),
		EmbeddingError: item.GetEmbeddingError(), ChunkCount: int(item.GetChunkCount()), PageCount: int(item.GetPageCount()),
		CreatedAt: seconds(item.GetCreatedAt()), UpdatedAt: seconds(item.GetUpdatedAt())}
}

func toKnowledgeChunk(item *pb.KnowledgeChunk) interfaces.KnowledgeChunkRecord {
	return interfaces.KnowledgeChunkRecord{Position: int(item.GetPosition()), Heading: item.GetHeading(),
		Page: int(item.GetPage()), Text: item.GetText()}
}

type baseHolder interface{ GetBase() *pb.KnowledgeBase }

func knowledgeBaseOf(response baseHolder, err error) (interfaces.KnowledgeBaseRecord, error) {
	if err != nil {
		return interfaces.KnowledgeBaseRecord{}, err
	}
	return toKnowledgeBase(response.GetBase()), nil
}

// knowledgeScope 转换会话的设置。关闭时返回 nil，agent_flow 不会提供查资料的工具。
func knowledgeScope(scope interfaces.KnowledgeScope) *pb.KnowledgeScope {
	switch scope.Mode {
	case interfaces.KnowledgeAll:
		return &pb.KnowledgeScope{All: true}
	case interfaces.KnowledgeSelected:
		return &pb.KnowledgeScope{BaseIds: scope.BaseIDs}
	default:
		return nil
	}
}

// ListKnowledgeBases 返回自己的知识库。
func (c *Client) ListKnowledgeBases(ctx context.Context, ownerID string) ([]interfaces.KnowledgeBaseRecord, error) {
	response, err := c.knowledge.ListKnowledgeBases(ctx, &pb.ListKnowledgeBasesRequest{OwnerId: ownerID})
	if err != nil {
		return nil, err
	}
	items := make([]interfaces.KnowledgeBaseRecord, 0, len(response.GetBases()))
	for _, item := range response.GetBases() {
		items = append(items, toKnowledgeBase(item))
	}
	return items, nil
}

// CreateKnowledgeBase 新建知识库。
func (c *Client) CreateKnowledgeBase(ctx context.Context, ownerID, name, description string) (interfaces.KnowledgeBaseRecord, error) {
	return knowledgeBaseOf(c.knowledge.CreateKnowledgeBase(ctx,
		&pb.CreateKnowledgeBaseRequest{OwnerId: ownerID, Name: name, Description: description}))
}

// UpdateKnowledgeBase 修改名称和说明。
func (c *Client) UpdateKnowledgeBase(ctx context.Context, ownerID, id string, changes interfaces.KnowledgeBaseChanges) (interfaces.KnowledgeBaseRecord, error) {
	return knowledgeBaseOf(c.knowledge.UpdateKnowledgeBase(ctx,
		&pb.UpdateKnowledgeBaseRequest{OwnerId: ownerID, BaseId: id, Name: changes.Name, Description: changes.Description}))
}

// DeleteKnowledgeBase 删除知识库和里面的全部资料。
func (c *Client) DeleteKnowledgeBase(ctx context.Context, ownerID, id string) error {
	_, err := c.knowledge.DeleteKnowledgeBase(ctx, &pb.DeleteKnowledgeBaseRequest{OwnerId: ownerID, BaseId: id})
	return err
}

// SearchKnowledge 在指定的知识库里检索。
func (c *Client) SearchKnowledge(ctx context.Context, ownerID string, baseIDs []string, query string) (interfaces.KnowledgeSearchRecord, error) {
	response, err := c.knowledge.SearchKnowledge(ctx, &pb.SearchKnowledgeRequest{OwnerId: ownerID, BaseIds: baseIDs, Query: query})
	if err != nil {
		return interfaces.KnowledgeSearchRecord{}, err
	}
	hits := make([]interfaces.KnowledgeHitRecord, 0, len(response.GetHits()))
	for _, hit := range response.GetHits() {
		hits = append(hits, interfaces.KnowledgeHitRecord{BaseID: hit.GetBaseId(), DocumentID: hit.GetDocumentId(),
			DocumentName: hit.GetDocumentName(), Chunk: toKnowledgeChunk(hit.GetChunk()), KeywordScore: hit.GetKeywordScore(),
			Similarity: hit.GetSimilarity(), ByKeyword: hit.GetByKeyword(), ByVector: hit.GetByVector()})
	}
	return interfaces.KnowledgeSearchRecord{Hits: hits, Notice: response.GetNotice()}, nil
}

// ListKnowledgeDocuments 返回知识库里的资料，新的在前。
func (c *Client) ListKnowledgeDocuments(ctx context.Context, ownerID, baseID string) ([]interfaces.KnowledgeDocumentRecord, error) {
	response, err := c.knowledge.ListKnowledgeDocuments(ctx, &pb.ListKnowledgeDocumentsRequest{OwnerId: ownerID, BaseId: baseID})
	if err != nil {
		return nil, err
	}
	items := make([]interfaces.KnowledgeDocumentRecord, 0, len(response.GetDocuments()))
	for _, item := range response.GetDocuments() {
		items = append(items, toKnowledgeDocument(item))
	}
	return items, nil
}

// UploadKnowledgeDocument 边接收边转发，不在本服务保存。
func (c *Client) UploadKnowledgeDocument(ctx context.Context, ownerID, baseID, name string, content io.Reader) (interfaces.KnowledgeDocumentRecord, bool, error) {
	response, err := send(ctx, content, sender[pb.UploadKnowledgeDocumentRequest, pb.UploadKnowledgeDocumentResponse]{
		open: c.knowledge.UploadKnowledgeDocument,
		header: &pb.UploadKnowledgeDocumentRequest{Item: &pb.UploadKnowledgeDocumentRequest_Header{
			Header: &pb.UploadKnowledgeDocumentHeader{OwnerId: ownerID, BaseId: baseID, Name: name}}},
		chunk: func(data []byte) *pb.UploadKnowledgeDocumentRequest {
			return &pb.UploadKnowledgeDocumentRequest{Item: &pb.UploadKnowledgeDocumentRequest_Chunk{Chunk: data}}
		},
		digest: func(sum string) *pb.UploadKnowledgeDocumentRequest {
			return &pb.UploadKnowledgeDocumentRequest{Item: &pb.UploadKnowledgeDocumentRequest_Sha256{Sha256: sum}}
		},
	})
	if err != nil {
		return interfaces.KnowledgeDocumentRecord{}, false, err
	}
	return toKnowledgeDocument(response.GetDocument()), response.GetExisted(), nil
}

// DeleteKnowledgeDocument 删除资料。
func (c *Client) DeleteKnowledgeDocument(ctx context.Context, ref interfaces.KnowledgeDocumentRef) error {
	_, err := c.knowledge.DeleteKnowledgeDocument(ctx,
		&pb.DeleteKnowledgeDocumentRequest{OwnerId: ref.OwnerID, BaseId: ref.BaseID, DocumentId: ref.DocumentID})
	return err
}

// RetryKnowledgeDocument 重新处理失败的资料，或者补上没有算完的向量。
func (c *Client) RetryKnowledgeDocument(ctx context.Context, ref interfaces.KnowledgeDocumentRef) (interfaces.KnowledgeDocumentRecord, error) {
	response, err := c.knowledge.RetryKnowledgeDocument(ctx,
		&pb.RetryKnowledgeDocumentRequest{OwnerId: ref.OwnerID, BaseId: ref.BaseID, DocumentId: ref.DocumentID})
	if err != nil {
		return interfaces.KnowledgeDocumentRecord{}, err
	}
	return toKnowledgeDocument(response.GetDocument()), nil
}

// ListKnowledgeChunks 按顺序返回资料解析后的内容。
func (c *Client) ListKnowledgeChunks(ctx context.Context, ref interfaces.KnowledgeDocumentRef, start, limit int) (interfaces.KnowledgeDocumentRecord, []interfaces.KnowledgeChunkRecord, error) {
	response, err := c.knowledge.ListKnowledgeChunks(ctx, &pb.ListKnowledgeChunksRequest{OwnerId: ref.OwnerID,
		BaseId: ref.BaseID, DocumentId: ref.DocumentID, Start: int32(start), Limit: int32(limit)}) //nolint:gosec // 接口已经限制范围
	if err != nil {
		return interfaces.KnowledgeDocumentRecord{}, nil, err
	}
	items := make([]interfaces.KnowledgeChunkRecord, 0, len(response.GetChunks()))
	for _, item := range response.GetChunks() {
		items = append(items, toKnowledgeChunk(item))
	}
	return toKnowledgeDocument(response.GetDocument()), items, nil
}

// DownloadKnowledgeDocument 下载原文件。
func (c *Client) DownloadKnowledgeDocument(ctx context.Context, ref interfaces.KnowledgeDocumentRef) (interfaces.KnowledgeDocumentRecord, io.ReadCloser, error) {
	ctx, cancel := context.WithCancel(ctx)
	stream, err := c.knowledge.DownloadKnowledgeDocument(ctx,
		&pb.DownloadKnowledgeDocumentRequest{OwnerId: ref.OwnerID, BaseId: ref.BaseID, DocumentId: ref.DocumentID})
	if err != nil {
		cancel()
		return interfaces.KnowledgeDocumentRecord{}, nil, translate(err)
	}
	first, err := stream.Recv()
	if err != nil {
		cancel()
		return interfaces.KnowledgeDocumentRecord{}, nil, translate(err)
	}
	content, err := newDownload(stream, cancel, idleTimeout)
	return toKnowledgeDocument(first.GetDocument()), content, err
}
