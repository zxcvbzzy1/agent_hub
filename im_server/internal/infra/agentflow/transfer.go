package agentflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"time"

	"google.golang.org/grpc"

	pb "agenthub/gen/agentflow/v1"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

const (
	chunkBytes  = 256 << 10
	idleTimeout = 30 * time.Second
)

// BlobOpener 读取保存在本服务的文件内容。
type BlobOpener interface {
	Open(ctx context.Context, id string) (io.ReadCloser, error)
}

// InputFiles 管理 agent_flow 里的附件副本，已经有的不重复上传。
type InputFiles struct {
	client *Client
	blobs  BlobOpener
}

// NewInputFiles 创建附件副本的管理，内容从 blobs 读取。
func NewInputFiles(client *Client, blobs BlobOpener) *InputFiles {
	return &InputFiles{client: client, blobs: blobs}
}

// Upload 上传 agent_flow 还没有的文件。
func (u *InputFiles) Upload(ctx context.Context, ownerID string, files []interfaces.FileRecord) error {
	if len(files) == 0 {
		return nil
	}
	request := &pb.ListMissingInputFilesRequest{OwnerId: ownerID}
	records := make(map[string]interfaces.FileRecord, len(files))
	for _, item := range files {
		records[item.ID] = item
		request.Files = append(request.Files, &pb.InputFileRef{FileId: item.ID, Sha256: item.SHA256})
	}
	response, err := u.client.workspaces.ListMissingInputFiles(ctx, request)
	if err != nil {
		return err
	}
	for _, id := range response.GetFileIds() {
		if err := u.upload(ctx, ownerID, records[id]); err != nil {
			return err
		}
	}
	return nil
}

func (u *InputFiles) upload(ctx context.Context, ownerID string, item interfaces.FileRecord) error {
	content, err := u.blobs.Open(ctx, item.ID)
	if err != nil {
		return fmt.Errorf("open attachment: %w", err)
	}
	defer func() { _ = content.Close() }()
	_, err = send(ctx, content, sender[pb.UploadInputFileRequest, pb.UploadInputFileResponse]{
		open: u.client.workspaces.UploadInputFile,
		header: &pb.UploadInputFileRequest{Item: &pb.UploadInputFileRequest_Header{Header: &pb.UploadInputFileHeader{
			OwnerId: ownerID, FileId: item.ID, Name: item.Name, MimeType: item.MimeType}}},
		chunk: func(data []byte) *pb.UploadInputFileRequest {
			return &pb.UploadInputFileRequest{Item: &pb.UploadInputFileRequest_Chunk{Chunk: data}}
		},
		digest: func(sum string) *pb.UploadInputFileRequest {
			return &pb.UploadInputFileRequest{Item: &pb.UploadInputFileRequest_Sha256{Sha256: sum}}
		},
	})
	return err
}

// DeleteInputFile 删除 agent_flow 里的附件副本。
func (u *InputFiles) DeleteInputFile(ctx context.Context, ownerID, fileID string) error {
	_, err := u.client.workspaces.DeleteInputFile(ctx, &pb.DeleteInputFileRequest{OwnerId: ownerID, FileId: fileID})
	return err
}

// sender 描述一种分块上传：先发 header，再发内容，最后发摘要。
type sender[Req, Res any] struct {
	open   func(ctx context.Context, options ...grpc.CallOption) (grpc.ClientStreamingClient[Req, Res], error)
	header *Req
	chunk  func([]byte) *Req
	digest func(string) *Req
}

// send 发送一个文件，返回服务端的结果。连续 30 秒没有进展时中断。
func send[Req, Res any](ctx context.Context, content io.Reader, s sender[Req, Res]) (*Res, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	idle := time.AfterFunc(idleTimeout, cancel)
	defer idle.Stop()
	stream, err := s.open(ctx)
	if err != nil {
		return nil, translate(err)
	}
	err = stream.Send(s.header)
	sum, buffer := sha256.New(), make([]byte, chunkBytes)
	for err == nil {
		var size int
		size, err = io.ReadFull(content, buffer)
		if size > 0 {
			_, _ = sum.Write(buffer[:size])
			if sendErr := stream.Send(s.chunk(buffer[:size])); sendErr != nil {
				err = sendErr
			}
			idle.Reset(idleTimeout)
		}
	}
	if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, fmt.Errorf("send file: %w", translate(err))
	}
	// 服务端提前结束时 Send 返回 io.EOF，真正的原因由 CloseAndRecv 返回。
	if err := stream.Send(s.digest(hex.EncodeToString(sum.Sum(nil)))); err != nil && !errors.Is(err, io.EOF) {
		return nil, translate(err)
	}
	idle.Reset(idleTimeout)
	response, err := stream.CloseAndRecv()
	if err != nil {
		return nil, translate(err)
	}
	return response, nil
}

// chunk 是分块下载的一条响应，最后一条是摘要。
type chunk interface {
	GetChunk() []byte
	GetSha256() string
}

// download 把分块的响应变成一个 Reader，结束时检查摘要。
type download struct {
	receive func() (chunk, error)
	cancel  context.CancelFunc
	idle    *time.Timer
	sum     hash.Hash
	pending []byte
	done    bool
}

// newDownload 先读第一块，让部署不存在这类错误在打开时就返回。firstTimeout 是等待第一块的时间。
func newDownload[Res any, Ptr interface {
	*Res
	chunk
}](stream grpc.ServerStreamingClient[Res], cancel context.CancelFunc, firstTimeout time.Duration) (io.ReadCloser, error) {
	d := &download{cancel: cancel, idle: time.AfterFunc(firstTimeout, cancel), sum: sha256.New(),
		receive: func() (chunk, error) {
			response, err := stream.Recv()
			return Ptr(response), err //nolint:wrapcheck // 由 next 转换
		}}
	if err := d.next(); err != nil {
		_ = d.Close()
		return nil, err
	}
	return d, nil
}

func (d *download) next() error {
	response, err := d.receive()
	if errors.Is(err, io.EOF) {
		return fault.New(fault.KindUnavailable, "下载中断，请重试")
	}
	if err != nil {
		return translate(err)
	}
	d.idle.Reset(idleTimeout)
	if want := response.GetSha256(); want != "" {
		if hex.EncodeToString(d.sum.Sum(nil)) != want {
			return fault.New(fault.KindUnavailable, "下载内容不完整，请重试")
		}
		d.done = true
		return nil
	}
	d.pending = response.GetChunk()
	_, _ = d.sum.Write(d.pending)
	return nil
}

func (d *download) Read(target []byte) (int, error) {
	for len(d.pending) == 0 {
		if d.done {
			return 0, io.EOF
		}
		if err := d.next(); err != nil {
			return 0, err
		}
	}
	size := copy(target, d.pending)
	d.pending = d.pending[size:]
	return size, nil
}

func (d *download) Close() error {
	d.idle.Stop()
	d.cancel()
	return nil
}
