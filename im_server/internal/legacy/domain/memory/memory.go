// Package memory 定义查看长期记忆时使用的条件。
package memory

// Filter 是记忆列表的筛选条件。
type Filter struct {
	Query          string
	Status         string
	ConversationID string
	Page           int
	PageSize       int
}

// ValidStatus 判断记忆状态是否支持。
func ValidStatus(value string) bool {
	switch value {
	case "active", "all", "deleted", "expired", "merged", "superseded", "unavailable":
		return true
	}
	return false
}
