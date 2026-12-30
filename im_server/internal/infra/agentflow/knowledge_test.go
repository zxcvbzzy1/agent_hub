package agentflow

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "agenthub/gen/agentflow/v1"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

// fakeKnowledge 把收到的内容长度放在返回的资料里。
type fakeKnowledge struct {
	pb.UnimplementedKnowledgeServiceServer
}

func (fakeKnowledge) UploadKnowledgeDocument(stream grpc.ClientStreamingServer[pb.UploadKnowledgeDocumentRequest, pb.UploadKnowledgeDocumentResponse]) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	header, sum, size := first.GetHeader(), sha256.New(), int64(0)
	if header.GetBaseId() == "missing" {
		return status.Error(codes.NotFound, "知识库不存在")
	}
	for {
		item, err := stream.Recv()
		if err != nil {
			return err
		}
		if item.GetSha256() != "" {
			if hex.EncodeToString(sum.Sum(nil)) != item.GetSha256() {
				return status.Error(codes.InvalidArgument, "摘要不一致")
			}
			return stream.SendAndClose(&pb.UploadKnowledgeDocumentResponse{Existed: true, Document: &pb.KnowledgeDocument{
				DocumentId: "d", BaseId: header.GetBaseId(), Name: header.GetName(), Size: size,
				Status: pb.KnowledgeDocumentStatus_KNOWLEDGE_DOCUMENT_STATUS_WAITING}})
		}
		_, _ = sum.Write(item.GetChunk())
		size += int64(len(item.GetChunk()))
	}
}

func (fakeKnowledge) DownloadKnowledgeDocument(request *pb.DownloadKnowledgeDocumentRequest, stream grpc.ServerStreamingServer[pb.DownloadKnowledgeDocumentResponse]) error {
	if request.GetOwnerId() != "u" {
		return status.Error(codes.NotFound, "资料不存在")
	}
	sum := sha256.Sum256([]byte("内容"))
	return errors.Join(
		stream.Send(&pb.DownloadKnowledgeDocumentResponse{Item: &pb.DownloadKnowledgeDocumentResponse_Document{
			Document: &pb.KnowledgeDocument{Name: "手册.pdf"}}}),
		stream.Send(&pb.DownloadKnowledgeDocumentResponse{Item: &pb.DownloadKnowledgeDocumentResponse_Chunk{Chunk: []byte("内容")}}),
		stream.Send(&pb.DownloadKnowledgeDocumentResponse{Item: &pb.DownloadKnowledgeDocumentResponse_Sha256{
			Sha256: hex.EncodeToString(sum[:])}}))
}

func TestKnowledgeUpload(t *testing.T) {
	client := connect(t, &fakeRuns{}, &fakeWorkspaces{})
	big := strings.Repeat("a", 3*chunkBytes+1)
	item, existed, err := client.UploadKnowledgeDocument(t.Context(), "u", "b", "手册.pdf", strings.NewReader(big))
	require.NoError(t, err)
	assert.True(t, existed)
	assert.Equal(t, interfaces.KnowledgeDocumentRecord{ID: "d", BaseID: "b", Name: "手册.pdf", Size: int64(len(big)), Status: "waiting"}, item)
	_, _, err = client.UploadKnowledgeDocument(t.Context(), "u", "missing", "a", strings.NewReader(big))
	assert.True(t, fault.Is(err, fault.KindNotFound), "提前结束时也返回服务端给出的原因")
}

func TestKnowledgeDownload(t *testing.T) {
	client := connect(t, &fakeRuns{}, &fakeWorkspaces{})
	item, content, err := client.DownloadKnowledgeDocument(t.Context(), interfaces.KnowledgeDocumentRef{OwnerID: "u"})
	require.NoError(t, err)
	raw, err := io.ReadAll(content)
	require.NoError(t, err)
	require.NoError(t, content.Close())
	assert.Equal(t, "手册.pdf:内容", item.Name+":"+string(raw))
	_, _, err = client.DownloadKnowledgeDocument(t.Context(), interfaces.KnowledgeDocumentRef{OwnerID: "other"})
	assert.True(t, fault.Is(err, fault.KindNotFound))
}

func TestKnowledgeScope(t *testing.T) {
	assert.True(t, knowledgeScope(interfaces.KnowledgeScope{Mode: interfaces.KnowledgeAll}).GetAll())
	assert.Nil(t, knowledgeScope(interfaces.KnowledgeScope{Mode: interfaces.KnowledgeOff, BaseIDs: []string{"b"}}))
	assert.Nil(t, knowledgeScope(interfaces.KnowledgeScope{}), "升级前启动的任务不查知识库")
}
