package agent

import (
	"slices"

	"agenthub/internal/infra/interfaces"
)

const deletedConversation = "已删除的会话"

var memoryStatuses = []string{"active", "all", "deleted", "expired", "merged", "superseded", "unavailable"}

// MemoryFilter 是记忆列表的筛选条件。
type MemoryFilter = interfaces.MemoryFilter

// ValidMemoryStatus 判断记忆状态是否支持。
func ValidMemoryStatus(value string) bool { return slices.Contains(memoryStatuses, value) }

// MemoryService 查看和管理长期记忆。结果由 agent_flow 定义，原样返回。
type MemoryService struct {
	interfaces.MemoryStore
	interfaces.MemoryBatches
	interfaces.MemorySettings
}

// NewMemoryService 创建记忆服务。
func NewMemoryService(store interfaces.MemoryStore, batches interfaces.MemoryBatches, settings interfaces.MemorySettings) *MemoryService {
	return &MemoryService{MemoryStore: store, MemoryBatches: batches, MemorySettings: settings}
}

// FillTitles 给所有带 conversation_id 的内容加上 conversation_name。
func FillTitles(value any, titles map[string]string) {
	switch typed := value.(type) {
	case map[string]any:
		if id, ok := typed["conversation_id"].(string); ok {
			typed["conversation_name"] = TitleOf(titles, id)
		}
		for _, child := range typed {
			FillTitles(child, titles)
		}
	case []any:
		for _, child := range typed {
			FillTitles(child, titles)
		}
	}
}

// TitleOf 返回会话的标题，会话已经删除时返回说明。
func TitleOf(titles map[string]string, id string) string {
	if title := titles[id]; title != "" {
		return title
	}
	return deletedConversation
}
