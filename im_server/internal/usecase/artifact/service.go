// Package artifact 实现产物的上传、查看和打包下载。
package artifact

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"path"
	"time"

	"agenthub/internal/legacy/domain/artifact"
	"agenthub/internal/legacy/domain/file"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
)

const (
	listLimit      = 200
	maxBundleItems = 200
	maxDeployment  = 200 << 20
)

// Repository 保存产物记录。查不到时返回 NotFound。
type Repository interface {
	Create(ctx context.Context, a artifact.Artifact) error
	FindOwned(ctx context.Context, id, ownerID string) (artifact.Artifact, error)
	ListOwned(ctx context.Context, ownerID string, limit int) ([]artifact.Artifact, error)
}

// BlobStore 保存产物内容。
type BlobStore interface {
	Save(ctx context.Context, id string, content io.Reader, limit int64) (size int64, sha256 string, err error)
	Open(ctx context.Context, id string) (io.ReadCloser, error)
	Delete(ctx context.Context, id string) error
}

// Deployments 下载部署的文件，返回 ZIP。
type Deployments interface {
	DownloadDeployment(ctx context.Context, ownerID, deploymentID string) (io.ReadCloser, error)
}

// Deps 是用例的依赖。
type Deps struct {
	Artifacts   Repository
	Blobs       BlobStore
	Deployments Deployments
	NewID       func() string
	Now         func() time.Time
	Logger      *slog.Logger
}

// Service 实现产物用例。
type Service struct{ deps Deps }

// New 创建用例。
func New(deps Deps) *Service { return &Service{deps: deps} }

// Upload 保存产物。
func (s *Service) Upload(ctx context.Context, userID, name, contentType string, content []byte) (artifact.Artifact, error) {
	id := s.deps.NewID()
	size, _, err := s.deps.Blobs.Save(ctx, id, bytes.NewReader(content), artifact.MaxUpload)
	if err != nil {
		return artifact.Artifact{}, fmt.Errorf("save artifact: %w", err)
	}
	item := artifact.Artifact{ID: id, OwnerID: userID, Name: file.CleanName(name), ContentType: contentType, Size: size,
		CreatedAt: clock.From(s.deps.Now())}
	if err := s.deps.Artifacts.Create(ctx, item); err != nil {
		if cleanup := s.deps.Blobs.Delete(context.WithoutCancel(ctx), id); cleanup != nil {
			s.deps.Logger.ErrorContext(ctx, "remove orphan artifact failed", "artifact_id", id, "error", cleanup)
		}
		return artifact.Artifact{}, fmt.Errorf("create artifact: %w", err)
	}
	return item, nil
}

// List 返回自己上传的产物。
func (s *Service) List(ctx context.Context, userID string) ([]artifact.Artifact, error) {
	items, err := s.deps.Artifacts.ListOwned(ctx, userID, listLimit)
	if err != nil {
		return nil, fmt.Errorf("list artifacts: %w", err)
	}
	return items, nil
}

// Open 打开自己上传的产物。
func (s *Service) Open(ctx context.Context, userID, id string) (artifact.Artifact, io.ReadCloser, error) {
	item, err := s.deps.Artifacts.FindOwned(ctx, id, userID)
	if err != nil {
		return artifact.Artifact{}, nil, fmt.Errorf("find artifact: %w", err)
	}
	content, err := s.deps.Blobs.Open(ctx, id)
	if err != nil {
		return artifact.Artifact{}, nil, fmt.Errorf("open artifact: %w", err)
	}
	return item, content, nil
}

// Bundle 把消息里的产物打成一个压缩包。
func (s *Service) Bundle(ctx context.Context, userID string, items []artifact.Inline) ([]byte, error) {
	if len(items) == 0 {
		return nil, fault.Invalid("没有可打包的产物")
	}
	if len(items) > maxBundleItems {
		return nil, fault.Invalid("一次最多打包 200 个产物")
	}
	var buffer bytes.Buffer
	archive := &bundle{writer: zip.NewWriter(&buffer), used: map[string]bool{}}
	for index, item := range items {
		if err := s.add(ctx, userID, archive, index, item); err != nil {
			return nil, err
		}
	}
	if err := archive.writer.Close(); err != nil {
		return nil, fmt.Errorf("close archive: %w", err)
	}
	return buffer.Bytes(), nil
}

func (s *Service) add(ctx context.Context, userID string, archive *bundle, index int, item artifact.Inline) error {
	if item.Type == "deploy" && item.DeploymentID != "" {
		done, err := s.addDeployment(ctx, userID, archive, index, item)
		if err != nil || done {
			return err
		}
	}
	if id := item.ContentID(); id != "" {
		record, content, err := s.Open(ctx, userID, id)
		if err == nil {
			defer func() { _ = content.Close() }()
			return archive.add(index, record.Name, content)
		}
		if !fault.Is(err, fault.KindNotFound) {
			return err
		}
	}
	name, content := item.Export(index)
	return archive.add(index, name, bytes.NewReader(content))
}

// addDeployment 把部署的文件放进以标题命名的目录。部署已经不存在时返回 false，改为保存链接。
func (s *Service) addDeployment(ctx context.Context, userID string, archive *bundle, index int, item artifact.Inline) (bool, error) {
	content, err := s.deps.Deployments.DownloadDeployment(ctx, userID, item.DeploymentID)
	if fault.Is(err, fault.KindNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("download deployment: %w", err)
	}
	defer func() { _ = content.Close() }()
	raw, err := io.ReadAll(io.LimitReader(content, maxDeployment+1))
	if fault.Is(err, fault.KindNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read deployment: %w", err)
	}
	if len(raw) > maxDeployment {
		return false, fault.New(fault.KindTooLarge, "部署的文件过大，请单独下载")
	}
	source, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return false, fmt.Errorf("open deployment archive: %w", err)
	}
	folder := archive.unique(index, item.Folder(index))
	for _, entry := range source.File {
		if err := archive.copy(folder, entry); err != nil {
			return false, err
		}
	}
	return len(source.File) > 0, nil
}

type bundle struct {
	writer *zip.Writer
	used   map[string]bool
}

func (b *bundle) unique(index int, name string) string {
	if b.used[name] {
		name = fmt.Sprintf("%d_%s", index, name)
	}
	b.used[name] = true
	return name
}

func (b *bundle) add(index int, name string, content io.Reader) error {
	target, err := b.writer.Create(b.unique(index, name))
	if err != nil {
		return fmt.Errorf("create archive entry: %w", err)
	}
	if _, err := io.Copy(target, content); err != nil {
		return fmt.Errorf("write archive entry: %w", err)
	}
	return nil
}

func (b *bundle) copy(folder string, entry *zip.File) error {
	source, err := entry.Open()
	if err != nil {
		return fmt.Errorf("open archive entry: %w", err)
	}
	defer func() { _ = source.Close() }()
	target, err := b.writer.Create(path.Join(folder, entry.Name))
	if err != nil {
		return fmt.Errorf("create archive entry: %w", err)
	}
	if _, err := io.Copy(target, source); err != nil { //nolint:gosec // 压缩包来自 agent_flow，总大小已经限制
		return fmt.Errorf("copy archive entry: %w", err)
	}
	return nil
}
