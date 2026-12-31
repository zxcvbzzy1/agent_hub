package agent

import (
	"slices"

	"agenthub/internal/infra/interfaces"
)

// DefaultPerformanceRange 是没有指定时使用的时间范围。
const DefaultPerformanceRange = "24h"

var performanceRanges = []string{DefaultPerformanceRange, "7d", "30d"}

// ValidPerformanceRange 判断性能统计的时间范围是否支持。
func ValidPerformanceRange(value string) bool { return slices.Contains(performanceRanges, value) }

// PerformanceService 查询模型性能。指标由 agent_flow 定义，原样返回。
type PerformanceService struct{ interfaces.ModelMetrics }

// NewPerformanceService 创建性能查询服务。
func NewPerformanceService(metrics interfaces.ModelMetrics) *PerformanceService {
	return &PerformanceService{ModelMetrics: metrics}
}
