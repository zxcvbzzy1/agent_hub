package fake

import (
	"context"
	"slices"
)

// ApproveForConversation 实现 interfaces.PermissionGateway。
func (f *AgentFlow) ApproveForConversation(_ context.Context, _, id string) (map[string]any, error) {
	f.Remembered = append(f.Remembered, id)
	return f.Questions[id], nil
}

// ListPermissions 实现 interfaces.PermissionGateway。
func (f *AgentFlow) ListPermissions(_ context.Context, conversationID string) ([]map[string]any, error) {
	return f.Permissions[conversationID], nil
}

// RevokePermission 实现 interfaces.PermissionGateway。
func (f *AgentFlow) RevokePermission(_ context.Context, conversationID, permissionID string) error {
	f.Permissions[conversationID] = slices.DeleteFunc(f.Permissions[conversationID],
		func(one map[string]any) bool { return one["id"] == permissionID })
	return nil
}

// CopyPermissions 实现 interfaces.PermissionGateway。只有第一次有效。
func (f *AgentFlow) CopyPermissions(_ context.Context, sourceID, targetID string) error {
	if _, found := f.Permissions[targetID]; !found {
		f.Permissions[targetID] = slices.Clone(f.Permissions[sourceID])
	}
	return nil
}

// DeletePermissions 实现 interfaces.PermissionGateway。
func (f *AgentFlow) DeletePermissions(_ context.Context, conversationID string) error {
	delete(f.Permissions, conversationID)
	return nil
}
