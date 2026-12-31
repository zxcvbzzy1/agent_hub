package flow

import (
	"context"

	"agenthub/internal/domain/task"
)

// ListPermissions 返回自己会话对工具审批的设置。
func (f *Flows) ListPermissions(ctx context.Context, userID, conversationID string) (task.Permissions, error) {
	if _, err := f.Conversations.Get(ctx, userID, conversationID); err != nil {
		return task.Permissions{}, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	return f.Tasks.Permissions(ctx, conversationID) //nolint:wrapcheck // 同上
}

// UpdatePermissions 修改自己会话的完全访问和工具名单，返回修改后的设置。
func (f *Flows) UpdatePermissions(ctx context.Context, userID, conversationID string,
	changes task.PermissionChanges) (task.Permissions, error) {
	if _, err := f.Conversations.Get(ctx, userID, conversationID); err != nil {
		return task.Permissions{}, err //nolint:wrapcheck // 错误里已经写明步骤
	}
	if err := f.Tasks.UpdatePermissions(ctx, conversationID, changes); err != nil {
		return task.Permissions{}, err //nolint:wrapcheck // 同上
	}
	return f.Tasks.Permissions(ctx, conversationID) //nolint:wrapcheck // 同上
}

// RevokePermission 撤销自己会话里的一项权限。
func (f *Flows) RevokePermission(ctx context.Context, userID, conversationID, permissionID string) error {
	if _, err := f.Conversations.Get(ctx, userID, conversationID); err != nil {
		return err //nolint:wrapcheck // 错误里已经写明步骤
	}
	return f.Tasks.RevokePermission(ctx, conversationID, permissionID) //nolint:wrapcheck // 同上
}
