package task

import (
	"context"

	"agenthub/internal/domain"
)

// 这里是会话权限：用户在审批时选择“本会话都允许”的操作，由 agent_flow 保存和判断。会话的归属由 flow 检查。

// Remember 允许一次工具调用，并在会话里记住这类操作。范围由 agent_flow 决定。
func (s *Service) Remember(ctx context.Context, userID, id, confirmationID string) (map[string]any, error) {
	if _, err := s.Get(ctx, userID, id); err != nil {
		return nil, err
	}
	item, err := s.deps.Permissions.ApproveForConversation(ctx, id, confirmationID)
	return item, wrap("approve for conversation", err)
}

// Permissions 返回会话里已经允许的操作。
func (s *Service) Permissions(ctx context.Context, conversationID string) ([]map[string]any, error) {
	items, err := s.deps.Permissions.ListPermissions(ctx, conversationID)
	return items, wrap("list permissions", err)
}

// RevokePermission 撤销一项，下一次操作时重新询问。
func (s *Service) RevokePermission(ctx context.Context, conversationID, permissionID string) error {
	return wrap("revoke permission", s.deps.Permissions.RevokePermission(ctx, conversationID, permissionID))
}

// CopyPermissions 让新会话沿用来源会话现在的权限，之后互不影响。只有第一次有效，可以重复执行。
func (s *Service) CopyPermissions(ctx context.Context, sourceID, targetID string) error {
	return wrap("copy permissions", s.deps.Permissions.CopyPermissions(ctx, sourceID, targetID))
}

// RemovePermissions 删除会话的权限，可以重复执行。
func (s *Service) RemovePermissions(c *domain.Ctx) error {
	return wrap("delete permissions", s.deps.Permissions.DeletePermissions(c, c.Request.ConversationID))
}
