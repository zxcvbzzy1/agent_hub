package agentflow

import (
	"context"
	"io"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	pb "agenthub/gen/agentflow/v1"
	"agenthub/internal/infra/interfaces"
)

// exportTimeout 是等待导出文件生成的时间。全部内容写完后才开始下载。
const exportTimeout = 10 * time.Minute

func trainingQuery(ownerID string, query interfaces.TrainingQuery) *pb.TrainingQuery {
	message := &pb.TrainingQuery{OwnerId: ownerID, Format: query.Format, RunIds: query.RunIDs,
		IncludeFailed: query.IncludeFailed, IncludeReasoning: query.IncludeReasoning}
	if !query.Since.IsZero() {
		message.Since = timestamppb.New(query.Since)
	}
	if !query.Until.IsZero() {
		message.Until = timestamppb.New(query.Until)
	}
	return message
}

// PreviewTrainingExport 统计能导出多少训练数据。
func (c *Client) PreviewTrainingExport(ctx context.Context, ownerID string, query interfaces.TrainingQuery) (map[string]any, error) {
	response, err := c.training.PreviewTrainingExport(ctx, &pb.PreviewTrainingExportRequest{Query: trainingQuery(ownerID, query)})
	if err != nil {
		return nil, err
	}
	return object(response.GetItem()), nil
}

// ExportTrainingData 导出训练数据，返回 ZIP。
func (c *Client) ExportTrainingData(ctx context.Context, ownerID string, query interfaces.TrainingQuery) (io.ReadCloser, error) {
	ctx, cancel := context.WithCancel(ctx)
	stream, err := c.training.ExportTrainingData(ctx, &pb.ExportTrainingDataRequest{Query: trainingQuery(ownerID, query)})
	if err != nil {
		cancel()
		return nil, translate(err)
	}
	return newDownload(stream, cancel, exportTimeout)
}
