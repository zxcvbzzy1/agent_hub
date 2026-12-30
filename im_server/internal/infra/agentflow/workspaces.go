package agentflow

import (
	"context"
	"io"

	pb "agenthub/gen/agentflow/v1"
	"agenthub/internal/legacy/domain/deployment"
	"agenthub/internal/legacy/domain/workspace"
)

func toRef(ref workspace.Ref) *pb.WorkspaceRef {
	return &pb.WorkspaceRef{WorkspaceId: ref.ID, OwnerId: ref.OwnerID}
}

// CreateWorkspace 创建工作目录。path 为空时由系统分配，否则使用 agent_flow 所在机器上的已有目录。
func (c *Client) CreateWorkspace(ctx context.Context, ownerID, path string) (string, error) {
	response, err := c.workspaces.CreateWorkspace(ctx, &pb.CreateWorkspaceRequest{OwnerId: ownerID, Path: path})
	if err != nil {
		return "", err
	}
	return response.GetWorkspaceId(), nil
}

// DeleteWorkspace 删除工作目录。系统分配的目录会清除文件。
func (c *Client) DeleteWorkspace(ctx context.Context, ownerID, workspaceID string) error {
	_, err := c.workspaces.DeleteWorkspace(ctx, &pb.DeleteWorkspaceRequest{
		Workspace: toRef(workspace.Ref{ID: workspaceID, OwnerID: ownerID})})
	return err
}

// WriteFile 写入文件，同名文件会被替换。
func (c *Client) WriteFile(ctx context.Context, ref workspace.Ref, path string, content io.Reader) error {
	return send(ctx, content, sender[pb.WriteFileRequest, pb.WriteFileResponse]{
		open: c.workspaces.WriteFile,
		header: &pb.WriteFileRequest{Item: &pb.WriteFileRequest_Header{
			Header: &pb.WriteFileHeader{Workspace: toRef(ref), Path: path}}},
		chunk: func(data []byte) *pb.WriteFileRequest {
			return &pb.WriteFileRequest{Item: &pb.WriteFileRequest_Chunk{Chunk: data}}
		},
		digest: func(sum string) *pb.WriteFileRequest {
			return &pb.WriteFileRequest{Item: &pb.WriteFileRequest_Sha256{Sha256: sum}}
		},
	})
}

// ApplyEdit 写入智能体提出的修改。
func (c *Client) ApplyEdit(ctx context.Context, ref workspace.Ref, editID string) (map[string]any, error) {
	return result(c.workspaces.ApplyEdit(ctx, &pb.ApplyEditRequest{Workspace: toRef(ref), EditId: editID}))
}

// SaveText 保存文字内容。
func (c *Client) SaveText(ctx context.Context, ref workspace.Ref, path, content, baseSHA string) (map[string]any, error) {
	return result(c.workspaces.SaveText(ctx, &pb.SaveTextRequest{Workspace: toRef(ref), Path: path, Content: content, BaseSha256: baseSHA}))
}

// FileHistory 返回文件的历史版本。
func (c *Client) FileHistory(ctx context.Context, ref workspace.Ref, path string) (map[string]any, error) {
	return result(c.workspaces.GetFileHistory(ctx, &pb.GetFileHistoryRequest{Workspace: toRef(ref), Path: path}))
}

// RevertFile 恢复到指定版本。
func (c *Client) RevertFile(ctx context.Context, ref workspace.Ref, path string, version int) (map[string]any, error) {
	return result(c.workspaces.RevertFile(ctx, &pb.RevertFileRequest{Workspace: toRef(ref), Path: path, Version: small(version)}))
}

func toDeployment(item *pb.Deployment) deployment.Deployment {
	return deployment.Deployment{
		ID: item.GetDeploymentId(), RunID: item.GetRunId(), AgentID: item.GetAgentId(), Kind: item.GetKind(),
		Title: item.GetTitle(), URL: item.GetUrl(), Port: int(item.GetPort()), Status: item.GetStatus(),
		Command: item.GetCommand(), Entry: item.GetEntry(), Error: item.GetError(),
		CreatedAt: seconds(item.GetCreatedAt()), LastSeen: seconds(item.GetLastSeen()),
	}
}

// ListDeployments 返回自己的部署。
func (c *Client) ListDeployments(ctx context.Context, ownerID string) ([]deployment.Deployment, error) {
	response, err := c.workspaces.ListDeployments(ctx, &pb.ListDeploymentsRequest{OwnerId: ownerID})
	if err != nil {
		return nil, err
	}
	items := make([]deployment.Deployment, 0, len(response.GetDeployments()))
	for _, item := range response.GetDeployments() {
		items = append(items, toDeployment(item))
	}
	return items, nil
}

// StopDeployment 停止部署。
func (c *Client) StopDeployment(ctx context.Context, ownerID, id string) (deployment.Deployment, error) {
	response, err := c.workspaces.StopDeployment(ctx, &pb.StopDeploymentRequest{OwnerId: ownerID, DeploymentId: id})
	if err != nil {
		return deployment.Deployment{}, err
	}
	return toDeployment(response.GetDeployment()), nil
}

// RestartDeployment 重新启动部署。
func (c *Client) RestartDeployment(ctx context.Context, ownerID, id string) (deployment.Deployment, error) {
	response, err := c.workspaces.RestartDeployment(ctx, &pb.RestartDeploymentRequest{OwnerId: ownerID, DeploymentId: id})
	if err != nil {
		return deployment.Deployment{}, err
	}
	return toDeployment(response.GetDeployment()), nil
}

// KeepAliveDeployment 告诉 agent_flow 部署还在使用。
func (c *Client) KeepAliveDeployment(ctx context.Context, ownerID, id string) error {
	_, err := c.workspaces.KeepAliveDeployment(ctx, &pb.KeepAliveDeploymentRequest{OwnerId: ownerID, DeploymentId: id})
	return err
}

// DownloadDeployment 下载部署的文件，返回 ZIP。
func (c *Client) DownloadDeployment(ctx context.Context, ownerID, id string) (io.ReadCloser, error) {
	ctx, cancel := context.WithCancel(ctx)
	stream, err := c.workspaces.DownloadDeployment(ctx, &pb.DownloadDeploymentRequest{OwnerId: ownerID, DeploymentId: id})
	if err != nil {
		cancel()
		return nil, translate(err)
	}
	return newDownload(stream, cancel)
}
