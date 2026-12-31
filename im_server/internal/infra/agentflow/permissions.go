package agentflow

import (
	"context"

	pb "agenthub/gen/agentflow/v1"
	"agenthub/internal/infra/interfaces"
)

// ApproveForConversation 允许一次操作，并在会话里记住。
func (c *Client) ApproveForConversation(ctx context.Context, runID, confirmationID string) (map[string]any, error) {
	response, err := c.permissions.ApproveForConversation(ctx,
		&pb.ApproveForConversationRequest{RunId: runID, ConfirmationId: confirmationID})
	if err != nil {
		return nil, err
	}
	return object(response.GetItem()), nil
}

// ListPermissions 返回会话对工具审批的设置。
func (c *Client) ListPermissions(ctx context.Context, conversationID string) (interfaces.Permissions, error) {
	response, err := c.permissions.ListPermissions(ctx, &pb.ListPermissionsRequest{ConversationId: conversationID})
	if err != nil {
		return interfaces.Permissions{}, err
	}
	tools := response.GetTools()
	if tools == nil {
		tools = map[string]string{}
	}
	return interfaces.Permissions{Items: objects(response.GetItems()), FullAccess: response.GetFullAccess(), Tools: tools}, nil
}

// UpdatePermissions 修改完全访问和工具名单。
func (c *Client) UpdatePermissions(ctx context.Context, conversationID, runID string, changes interfaces.PermissionChanges) error {
	_, err := c.permissions.UpdatePermissions(ctx, &pb.UpdatePermissionsRequest{ConversationId: conversationID,
		RunId: runID, FullAccess: changes.FullAccess, Tools: changes.Tools})
	return err
}

// RevokePermission 撤销一项，已经撤销时不报错。
func (c *Client) RevokePermission(ctx context.Context, conversationID, permissionID string) error {
	_, err := c.permissions.RevokePermission(ctx,
		&pb.RevokePermissionRequest{ConversationId: conversationID, PermissionId: permissionID})
	return err
}

// CopyPermissions 把来源会话的权限复制给新会话。只有第一次有效。
func (c *Client) CopyPermissions(ctx context.Context, sourceID, targetID string) error {
	_, err := c.permissions.CopyPermissions(ctx,
		&pb.CopyPermissionsRequest{SourceConversationId: sourceID, TargetConversationId: targetID})
	return err
}

// DeletePermissions 删除会话的全部权限。
func (c *Client) DeletePermissions(ctx context.Context, conversationID string) error {
	_, err := c.permissions.DeletePermissions(ctx, &pb.DeletePermissionsRequest{ConversationId: conversationID})
	return err
}
