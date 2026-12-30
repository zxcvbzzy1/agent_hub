package task

import (
	"fmt"
	"io"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

// maxExportRuns 是一次最多导出的任务数量，和 agent_flow 的限制相同。
const maxExportRuns = 500

// TrainingQuery 选择要导出的任务和格式。格式由 agent_flow 定义。
type TrainingQuery = interfaces.TrainingQuery

// Rate 保存用户对任务结果的评价，导出训练数据时使用。
func (s *Service) Rate(c *domain.Ctx, runID, rating string) error {
	return wrap("rate run", s.deps.Gateway.RateRun(c, runID, c.User.ID, rating))
}

// SelectConversation 把查询范围设为会话里的全部任务，早的在前。会话的归属由 flow 检查。
func (s *Service) SelectConversation(c *domain.Ctx, query *TrainingQuery) error {
	records, err := s.deps.Runs.ListByConversation(c, c.Request.ConversationID, maxExportRuns+1)
	if err != nil {
		return fmt.Errorf("list runs: %w", err)
	}
	if len(records) == 0 {
		return fault.Invalid("会话里还没有任务")
	}
	if len(records) > maxExportRuns {
		return fault.Invalid(fmt.Sprintf("一次最多导出 %d 个任务，请缩小范围", maxExportRuns))
	}
	query.RunIDs = make([]string, len(records))
	for i, record := range records {
		query.RunIDs[len(records)-1-i] = record.ID
	}
	return nil
}

// PreviewExport 统计能导出多少训练数据，以及不能导出的原因。
func (s *Service) PreviewExport(c *domain.Ctx, query TrainingQuery) (map[string]any, error) {
	value, err := s.deps.Training.PreviewTrainingExport(c, c.User.ID, query)
	return value, wrap("preview training export", err)
}

// Export 导出训练数据，返回 ZIP。任务的归属由 agent_flow 检查。
func (s *Service) Export(c *domain.Ctx, query TrainingQuery) (io.ReadCloser, error) {
	content, err := s.deps.Training.ExportTrainingData(c, c.User.ID, query)
	return content, wrap("export training data", err)
}
