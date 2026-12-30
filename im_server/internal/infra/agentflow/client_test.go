package agentflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "agenthub/gen/agentflow/v1"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

type fakeRuns struct {
	pb.UnimplementedRunServiceServer
	attempts int
	err      error
	request  *pb.StartRunRequest
	rating   *pb.RateRunRequest
}

func (f *fakeRuns) GetRun(ctx context.Context, _ *pb.GetRunRequest) (*pb.GetRunResponse, error) {
	incoming, _ := metadata.FromIncomingContext(ctx)
	if got := incoming.Get("authorization"); len(got) != 1 || got[0] != "Bearer secret" {
		return nil, status.Error(codes.Unauthenticated, "服务令牌无效")
	}
	f.attempts++
	if f.err != nil {
		return nil, f.err
	}
	if f.attempts == 1 {
		return nil, status.Error(codes.Unavailable, "正在启动")
	}
	return &pb.GetRunResponse{Run: &pb.Run{Status: pb.RunStatus_RUN_STATUS_FINISHED, Final: "好"}}, nil
}

func (f *fakeRuns) StartRun(_ context.Context, request *pb.StartRunRequest) (*pb.StartRunResponse, error) {
	f.request = request
	return &pb.StartRunResponse{}, nil
}

func (f *fakeRuns) RateRun(_ context.Context, request *pb.RateRunRequest) (*pb.RateRunResponse, error) {
	f.rating = request
	return &pb.RateRunResponse{}, nil
}

func (f *fakeRuns) WatchRun(_ *pb.WatchRunRequest, stream grpc.ServerStreamingServer[pb.WatchRunResponse]) error {
	for _, item := range []*pb.WatchRunResponse{
		{Item: &pb.WatchRunResponse_Reset_{Reset_: &pb.StreamReset{}}},
		{Cursor: "1", Item: &pb.WatchRunResponse_Event{Event: &pb.RunEvent{EventId: "e", Name: "llm.started"}}},
		{Cursor: "1", Item: &pb.WatchRunResponse_Ready{Ready: &pb.StreamReady{}}}, {Cursor: "2"},
	} {
		if err := stream.Send(item); err != nil {
			return err
		}
	}
	return f.err
}

type fakeWorkspaces struct {
	pb.UnimplementedWorkspaceServiceServer
	uploads map[string]string
	missing []string
	broken  bool
}

func (f *fakeWorkspaces) ListMissingInputFiles(context.Context, *pb.ListMissingInputFilesRequest) (*pb.ListMissingInputFilesResponse, error) {
	return &pb.ListMissingInputFilesResponse{FileIds: f.missing}, nil
}

func (f *fakeWorkspaces) UploadInputFile(stream grpc.ClientStreamingServer[pb.UploadInputFileRequest, pb.UploadInputFileResponse]) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	if f.broken {
		return status.Error(codes.InvalidArgument, "文件超过大小上限")
	}
	var content strings.Builder
	for {
		item, err := stream.Recv()
		if err != nil {
			return err
		}
		content.Write(item.GetChunk())
		if want := item.GetSha256(); want != "" {
			sum := sha256.Sum256([]byte(content.String()))
			if hex.EncodeToString(sum[:]) != want {
				return status.Error(codes.InvalidArgument, "摘要不一致")
			}
			f.uploads[first.GetHeader().GetFileId()] = content.String()
			return stream.SendAndClose(&pb.UploadInputFileResponse{})
		}
	}
}

func (f *fakeWorkspaces) DownloadDeployment(_ *pb.DownloadDeploymentRequest, stream grpc.ServerStreamingServer[pb.DownloadDeploymentResponse]) error {
	if f.broken {
		return status.Error(codes.NotFound, "部署不存在")
	}
	if err := stream.Send(&pb.DownloadDeploymentResponse{Item: &pb.DownloadDeploymentResponse_Chunk{Chunk: []byte("zip")}}); err != nil {
		return err
	}
	sum := sha256.Sum256([]byte("zip"))
	return stream.Send(&pb.DownloadDeploymentResponse{Item: &pb.DownloadDeploymentResponse_Sha256{Sha256: hex.EncodeToString(sum[:])}})
}

type fakeMetrics struct {
	pb.UnimplementedMetricsServiceServer
}

// GetModelPerformance 把收到的参数原样返回。
func (fakeMetrics) GetModelPerformance(_ context.Context, request *pb.GetModelPerformanceRequest) (*pb.GetModelPerformanceResponse, error) {
	item, err := structpb.NewStruct(map[string]any{"user": request.GetUserId(), "range": request.GetRange(),
		"offset": request.GetUtcOffsetMinutes()})
	return &pb.GetModelPerformanceResponse{Item: item}, err
}

type fakeTraining struct {
	pb.UnimplementedTrainingServiceServer
}

// PreviewTrainingExport 把收到的参数原样返回。
func (fakeTraining) PreviewTrainingExport(_ context.Context, request *pb.PreviewTrainingExportRequest) (*pb.PreviewTrainingExportResponse, error) {
	query := request.GetQuery()
	item, err := structpb.NewStruct(map[string]any{"owner": query.GetOwnerId(), "format": query.GetFormat(), "runs": len(query.GetRunIds()),
		"since": query.GetSince().AsTime().Unix(), "until": query.GetUntil() != nil, "failed": query.GetIncludeFailed(),
		"reasoning": query.GetIncludeReasoning()})
	return &pb.PreviewTrainingExportResponse{Item: item}, err
}

// ExportTrainingData 发送的摘要和内容不一致。
func (fakeTraining) ExportTrainingData(_ *pb.ExportTrainingDataRequest, stream grpc.ServerStreamingServer[pb.ExportTrainingDataResponse]) error {
	if err := stream.Send(&pb.ExportTrainingDataResponse{Item: &pb.ExportTrainingDataResponse_Chunk{Chunk: []byte("zip")}}); err != nil {
		return err
	}
	return stream.Send(&pb.ExportTrainingDataResponse{Item: &pb.ExportTrainingDataResponse_Sha256{Sha256: "不一致"}})
}

func connect(t *testing.T, runs *fakeRuns, workspaces *fakeWorkspaces) *Client {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer()
	pb.RegisterRunServiceServer(server, runs)
	pb.RegisterWorkspaceServiceServer(server, workspaces)
	pb.RegisterMetricsServiceServer(server, fakeMetrics{})
	pb.RegisterTrainingServiceServer(server, fakeTraining{})
	pb.RegisterKnowledgeServiceServer(server, fakeKnowledge{})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	client, err := Dial(Options{Address: listener.Addr().String(), Token: "secret"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close(context.Background()) })
	return client
}

func TestReadsAreRetriedAndErrorsTranslated(t *testing.T) {
	runs := &fakeRuns{}
	client := connect(t, runs, &fakeWorkspaces{})
	snapshot, err := client.GetRun(t.Context(), "r")
	require.NoError(t, err)
	assert.Equal(t, interfaces.RunFinished, snapshot.Status)
	assert.Equal(t, 2, runs.attempts)
	for code, kind := range map[codes.Code]fault.Kind{
		codes.InvalidArgument: fault.KindInvalid, codes.NotFound: fault.KindNotFound, codes.FailedPrecondition: fault.KindConflict,
		codes.DeadlineExceeded: fault.KindTimeout, codes.Unavailable: fault.KindUnavailable, codes.Internal: fault.KindInternal,
	} {
		runs.err = status.Error(code, "说明")
		_, err := client.GetRun(t.Context(), "r")
		assert.Equal(t, kind, fault.KindOf(err), code.String())
	}
}

func TestStartRunCarriesTheWholeRequest(t *testing.T) {
	runs := &fakeRuns{}
	client := connect(t, runs, &fakeWorkspaces{})
	require.NoError(t, client.StartRun(t.Context(), interfaces.StartRequest{
		Run: interfaces.RunRecord{ID: "r", OwnerID: "u", ConversationID: "c", WorkspaceID: "w", LeadAgentID: "a", Mode: "plan",
			AvailableAgents: []string{"b"}, RequiredAgents: []string{"b"}, MemoryWrite: true,
			Knowledge: interfaces.KnowledgeScope{Mode: interfaces.KnowledgeSelected, BaseIDs: []string{"kb"}}},
		Prompt: "做", History: []interfaces.HistoryItem{{Role: "user", Content: "前文"}}, Files: []interfaces.InputFile{{FileID: "f", SHA256: "s"}}}))
	got := runs.request
	assert.Equal(t, pb.RunMode_RUN_MODE_PLAN, got.GetMode())
	assert.Equal(t, []string{"b"}, got.GetRequiredAgentIds())
	assert.Equal(t, "w", got.GetOptions().GetWorkspaceId())
	assert.True(t, got.GetOptions().GetMemoryWrite())
	assert.Equal(t, []string{"kb"}, got.GetOptions().GetKnowledge().GetBaseIds())
	assert.Equal(t, "c", got.GetMemoryScope().GetConversationId())
	assert.Equal(t, "前文", got.GetHistory()[0].GetContent())
	assert.Equal(t, "f", got.GetInputFiles()[0].GetFileId())
}

func TestWatchRun(t *testing.T) {
	runs := &fakeRuns{err: status.Error(codes.Unavailable, "停止")}
	client := connect(t, runs, &fakeWorkspaces{})
	var kinds []interfaces.StreamKind
	var last error
	for item, err := range client.WatchRun(t.Context(), "r", "", "") {
		if err != nil {
			last = err
			break
		}
		kinds = append(kinds, item.Kind)
	}
	assert.Equal(t, []interfaces.StreamKind{interfaces.StreamReset, interfaces.StreamEvent, interfaces.StreamReady, interfaces.StreamCheckpoint}, kinds)
	assert.True(t, fault.Is(last, fault.KindUnavailable))
}

type memoryBlobs map[string]string

func (m memoryBlobs) Open(_ context.Context, id string) (io.ReadCloser, error) {
	content, ok := m[id]
	if !ok {
		return nil, errors.New("missing")
	}
	return io.NopCloser(strings.NewReader(content)), nil
}

func TestUploadSendsOnlyMissingFiles(t *testing.T) {
	workspaces := &fakeWorkspaces{uploads: map[string]string{}, missing: []string{"big"}}
	client := connect(t, &fakeRuns{}, workspaces)
	big := strings.Repeat("x", 3*chunkBytes+5)
	uploader := NewInputFiles(client, memoryBlobs{"big": big, "sent": "y"})
	files := []interfaces.FileRecord{{ID: "big"}, {ID: "sent"}}
	require.NoError(t, uploader.Upload(t.Context(), "u", files))
	assert.Equal(t, map[string]string{"big": big}, workspaces.uploads)
	workspaces.broken = true
	assert.True(t, fault.Is(uploader.Upload(t.Context(), "u", files), fault.KindInvalid), "返回服务端给出的原因")
}

func TestDownload(t *testing.T) {
	workspaces := &fakeWorkspaces{}
	client := connect(t, &fakeRuns{}, workspaces)
	content, err := client.DownloadDeployment(t.Context(), "u", "d")
	require.NoError(t, err)
	raw, err := io.ReadAll(content)
	require.NoError(t, err)
	require.NoError(t, content.Close())
	assert.Equal(t, "zip", string(raw))
	workspaces.broken = true
	_, err = client.DownloadDeployment(t.Context(), "u", "d")
	assert.True(t, fault.Is(err, fault.KindNotFound))
}

func TestTrainingExport(t *testing.T) {
	client := connect(t, &fakeRuns{}, &fakeWorkspaces{})
	query := interfaces.TrainingQuery{Format: "openai_sft", RunIDs: []string{"r"}, Since: time.Unix(100, 0), IncludeFailed: true}
	item, err := client.PreviewTrainingExport(t.Context(), "u", query)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"owner": "u", "format": "openai_sft", "runs": 1.0, "since": 100.0, "until": false,
		"failed": true, "reasoning": false}, item)

	content, err := client.ExportTrainingData(t.Context(), "u", query)
	require.NoError(t, err)
	_, err = io.ReadAll(content)
	assert.ErrorContains(t, err, "不完整")
	require.NoError(t, content.Close())
}

func TestRateRun(t *testing.T) {
	runs := &fakeRuns{}
	client := connect(t, runs, &fakeWorkspaces{})
	for rating, want := range map[string]pb.RunRating{"good": pb.RunRating_RUN_RATING_GOOD, "bad": pb.RunRating_RUN_RATING_BAD,
		"": pb.RunRating_RUN_RATING_UNSPECIFIED} {
		require.NoError(t, client.RateRun(t.Context(), "r", "u", rating))
		assert.Equal(t, want, runs.rating.GetRating())
	}
	assert.Equal(t, "u", runs.rating.GetOwnerId())
}

func TestRemoteAddressNeedsTLS(t *testing.T) {
	_, err := Dial(Options{Address: "10.0.0.2:50051", Token: "x"})
	assert.ErrorContains(t, err, "tls_ca")
	for _, address := range []string{"127.0.0.1:1", "localhost:1", "[::1]:1"} {
		assert.True(t, isLoopback(address), address)
	}
}

// 西半球的时区是负数，不能被截成 0。
func TestModelPerformanceKeepsNegativeOffset(t *testing.T) {
	client := connect(t, &fakeRuns{}, &fakeWorkspaces{})
	item, err := client.GetModelPerformance(t.Context(), "u", "7d", -300)
	require.NoError(t, err)
	assert.EqualValues(t, "u", item["user"])
	assert.EqualValues(t, "7d", item["range"])
	assert.EqualValues(t, -300, item["offset"])
}
