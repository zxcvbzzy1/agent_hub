package fake

import (
	"context"
	"maps"
	"slices"

	"agenthub/internal/infra/interfaces"
)

// ApproveForConversation 实现 interfaces.PermissionGateway。
func (f *AgentFlow) ApproveForConversation(_ context.Context, _, id string) (map[string]any, error) {
	f.Remembered = append(f.Remembered, id)
	return f.Questions[id], nil
}

// ListPermissions 实现 interfaces.PermissionGateway。
func (f *AgentFlow) ListPermissions(_ context.Context, conversationID string) (interfaces.Permissions, error) {
	return f.Permissions[conversationID], nil
}

// UpdatePermissions 实现 interfaces.PermissionGateway。
func (f *AgentFlow) UpdatePermissions(_ context.Context, conversationID, runID string, changes interfaces.PermissionChanges) error {
	current := f.Permissions[conversationID]
	if changes.FullAccess != nil {
		current.FullAccess = *changes.FullAccess
	}
	if current.Tools == nil {
		current.Tools = map[string]string{}
	}
	maps.Copy(current.Tools, changes.Tools)
	f.Permissions[conversationID] = current
	f.Released = append(f.Released, runID)
	return nil
}

// RevokePermission 实现 interfaces.PermissionGateway。
func (f *AgentFlow) RevokePermission(_ context.Context, conversationID, permissionID string) error {
	current := f.Permissions[conversationID]
	current.Items = slices.DeleteFunc(current.Items, func(one map[string]any) bool { return one["id"] == permissionID })
	f.Permissions[conversationID] = current
	return nil
}

// CopyPermissions 实现 interfaces.PermissionGateway。只有第一次有效。
func (f *AgentFlow) CopyPermissions(_ context.Context, sourceID, targetID string) error {
	if _, found := f.Permissions[targetID]; !found {
		source := f.Permissions[sourceID]
		source.Items, source.Tools = slices.Clone(source.Items), maps.Clone(source.Tools)
		f.Permissions[targetID] = source
	}
	return nil
}

// DeletePermissions 实现 interfaces.PermissionGateway。
func (f *AgentFlow) DeletePermissions(_ context.Context, conversationID string) error {
	delete(f.Permissions, conversationID)
	return nil
}
