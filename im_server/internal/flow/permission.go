package flow

import "context"

// ListPermissions 返回自己会话里已经允许的操作。
func (f *Flows) ListPermissions(ctx context.Context, userID, conversationID string) ([]map[string]any, error) {
	if _, err := f.Conversations.Get(ctx, userID, conversationID); err != nil {
		return nil, err //nolint:wrapcheck // 错误里已经写明步骤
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
