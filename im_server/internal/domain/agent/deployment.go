package agent

import (
	"context"
	"fmt"
	"io"

	"agenthub/internal/infra/interfaces"
)

// DeploymentService 管理自己的部署。
type DeploymentService struct{ gateway interfaces.DeploymentGateway }

// NewDeploymentService 创建部署服务。
func NewDeploymentService(gateway interfaces.DeploymentGateway) *DeploymentService {
	return &DeploymentService{gateway: gateway}
}

// List 返回自己的部署。
func (s *DeploymentService) List(ctx context.Context, ownerID string) ([]Deployment, error) {
	records, err := s.gateway.ListDeployments(ctx, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list deployments: %w", err)
	}
	items := make([]Deployment, 0, len(records))
	for _, record := range records {
		items = append(items, Deployment(record))
	}
	return items, nil
}

// Stop 停止部署。
func (s *DeploymentService) Stop(ctx context.Context, ownerID, id string) (Deployment, error) {
	record, err := s.gateway.StopDeployment(ctx, ownerID, id)
	return Deployment(record), wrap("stop deployment", err)
}

// Restart 重新启动部署。
func (s *DeploymentService) Restart(ctx context.Context, ownerID, id string) (Deployment, error) {
	record, err := s.gateway.RestartDeployment(ctx, ownerID, id)
	return Deployment(record), wrap("restart deployment", err)
}

// KeepAlive 告诉 agent_flow 部署还在使用。
func (s *DeploymentService) KeepAlive(ctx context.Context, ownerID, id string) error {
	return wrap("keep deployment alive", s.gateway.KeepAliveDeployment(ctx, ownerID, id))
}

// Download 下载部署的文件，返回 ZIP。
func (s *DeploymentService) Download(ctx context.Context, ownerID, id string) (io.ReadCloser, error) {
	content, err := s.gateway.DownloadDeployment(ctx, ownerID, id)
	return content, wrap("download deployment", err)
}
