// Package file 实现附件的上传、使用、下载和清理。
package file

import (
	"context"
	"fmt"
	"io"

	"agenthub/internal/legacy/domain/file"
	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

const sweepBatch = 100

var usable = []string{file.StatusPending, file.StatusAttached}

// Service 实现附件用例。
type Service struct{ deps Deps }

// New 创建用例。
func New(deps Deps) *Service { return &Service{deps: deps} }

func (s *Service) now() clock.Seconds { return clock.From(s.deps.Now()) }

// Upload 保存文件。没有随消息发出时，24 小时后自动删除。
func (s *Service) Upload(ctx context.Context, userID, name, mimeType string, content io.Reader) (file.File, error) {
	id := s.deps.NewID()
	size, digest, err := s.deps.Blobs.Save(ctx, id, content, file.MaxSize)
	if err != nil {
		return file.File{}, fmt.Errorf("save file: %w", err)
	}
	now := s.now()
	record := file.File{
		ID: id, OwnerID: userID, Name: file.CleanName(name), MimeType: mimeType, Size: size, SHA256: digest,
		Status: file.StatusPending, ExpiresAt: now.Add(file.PendingTTL), CreatedAt: now,
	}
	if err := s.deps.Files.Create(ctx, record); err != nil {
		if cleanup := s.deps.Blobs.Delete(context.WithoutCancel(ctx), id); cleanup != nil {
			s.deps.Logger.ErrorContext(ctx, "remove orphan file failed", "file_id", id, "error", cleanup)
		}
		return file.File{}, fmt.Errorf("create file: %w", err)
	}
	return record, nil
}

// List 返回用户已经发送过的文件，before 是上一页最后一个文件。
func (s *Service) List(ctx context.Context, userID, before string, limit int) (file.Page, error) {
	items, err := s.deps.Files.ListAttached(ctx, userID, before, limit+1)
	if err != nil {
		return file.Page{}, fmt.Errorf("list files: %w", err)
	}
	return file.Page{Items: items[:min(limit, len(items))], HasMore: len(items) > limit}, nil
}

// Download 打开自己的文件。
func (s *Service) Download(ctx context.Context, userID, fileID string) (file.File, io.ReadCloser, error) {
	record, err := s.owned(ctx, userID, fileID)
	if err != nil {
		return file.File{}, nil, err
	}
	if !record.Available(s.now()) {
		return file.File{}, nil, fault.New(fault.KindGone, "文件已删除或过期")
	}
	content, err := s.deps.Blobs.Open(ctx, fileID)
	if err != nil {
		return file.File{}, nil, fmt.Errorf("open file: %w", err)
	}
	return record, content, nil
}

// Delete 删除自己的文件，包括 agent_flow 里的副本。中途失败时由 Sweep 继续。
func (s *Service) Delete(ctx context.Context, userID, fileID string) (file.File, error) {
	record, err := s.owned(ctx, userID, fileID)
	if err != nil || record.Status == file.StatusDeleted {
		return record, err
	}
	if err := s.erase(ctx, record); err != nil {
		return file.File{}, err
	}
	record.Status, record.ExpiresAt = file.StatusDeleted, 0
	return record, nil
}

func (s *Service) owned(ctx context.Context, userID, fileID string) (file.File, error) {
	record, err := s.deps.Files.Get(ctx, fileID)
	if err != nil {
		return file.File{}, fmt.Errorf("get file: %w", err)
	}
	if record.OwnerID != userID {
		return file.File{}, fault.NotFound("文件不存在")
	}
	return record, nil
}

func (s *Service) erase(ctx context.Context, record file.File) error {
	from := append([]string{file.StatusDeleting}, usable...)
	if _, err := s.deps.Files.SetStatus(ctx, record.ID, from, file.StatusDeleting, record.ExpiresAt); err != nil {
		return fmt.Errorf("mark file deleting: %w", err)
	}
	if err := s.deps.Remote.DeleteInputFile(ctx, record.OwnerID, record.ID); err != nil {
		return fmt.Errorf("delete remote copy: %w", err)
	}
	if err := s.deps.Blobs.Delete(ctx, record.ID); err != nil {
		return fmt.Errorf("delete file: %w", err)
	}
	if _, err := s.deps.Files.SetStatus(ctx, record.ID, []string{file.StatusDeleting}, file.StatusDeleted, 0); err != nil {
		return fmt.Errorf("mark file deleted: %w", err)
	}
	return s.publishDeleted(ctx, record.ID)
}

func (s *Service) publishDeleted(ctx context.Context, fileID string) error {
	links, err := s.deps.Links.ListByFile(ctx, fileID)
	if err != nil {
		return fmt.Errorf("list file links: %w", err)
	}
	for _, link := range links {
		if err := s.deps.Events.Publish(ctx, event.Event{
			ID: ident.Derive(event.FileDeleted, fileID, link.ConversationID), Name: event.FileDeleted,
			ConversationID: link.ConversationID, Payload: map[string]any{"file_id": fileID},
		}); err != nil {
			return fmt.Errorf("publish file deleted: %w", err)
		}
	}
	return nil
}

// Attach 检查附件归属，占用文件并补全消息里的文件信息。消息保存后要调用 Commit，失败时调用 Release。
func (s *Service) Attach(ctx context.Context, userID string, m message.Message) (message.Message, error) {
	ids := m.FileIDs()
	if len(ids) == 0 {
		return m, nil
	}
	now := s.now()
	links := make([]file.Link, 0, len(ids))
	parts := append([]message.Part(nil), m.Parts...)
	for i, part := range parts {
		if part.Type != message.PartFile {
			continue
		}
		record, err := s.owned(ctx, userID, part.FileID)
		if fault.Is(err, fault.KindNotFound) {
			return m, fault.Invalid("只能发送自己上传的文件")
		}
		if err != nil {
			return m, err
		}
		if !record.Available(now) {
			return m, fault.New(fault.KindGone, "文件已删除或过期，请重新上传")
		}
		if record.Status == file.StatusPending {
			// 延长有效期，避免发送过程中被清理。
			if _, err := s.deps.Files.SetStatus(ctx, record.ID, usable, record.Status, now.Add(file.PendingTTL)); err != nil {
				return m, fmt.Errorf("hold file: %w", err)
			}
		}
		parts[i] = view(record)
		links = append(links, file.Link{FileID: record.ID, MessageID: m.ID, ConversationID: m.ConversationID, CreatedAt: now})
	}
	if err := s.deps.Links.Add(ctx, links); err != nil {
		return m, fmt.Errorf("link files: %w", err)
	}
	m.Parts = parts
	return m, nil
}

// Commit 在消息保存后把文件标记为已发送。
func (s *Service) Commit(ctx context.Context, m message.Message) {
	for _, id := range m.FileIDs() {
		if _, err := s.deps.Files.SetStatus(ctx, id, usable, file.StatusAttached, 0); err != nil {
			s.deps.Logger.WarnContext(ctx, "commit file failed, sweeper will recover", "file_id", id, "error", err)
		}
	}
}

// Release 取消消息对文件的引用。
func (s *Service) Release(ctx context.Context, messageID string) error {
	if err := s.deps.Links.RemoveByMessage(ctx, messageID); err != nil {
		return fmt.Errorf("release files: %w", err)
	}
	return nil
}

// Hydrate 用文件的当前状态更新消息，已经删除的文件会标记出来。
func (s *Service) Hydrate(ctx context.Context, items []message.Message) ([]message.Message, error) {
	var ids []string
	for _, item := range items {
		ids = append(ids, item.FileIDs()...)
	}
	if len(ids) == 0 {
		return items, nil
	}
	records, err := s.deps.Files.GetMany(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("get files: %w", err)
	}
	found := make(map[string]file.File, len(records))
	for _, record := range records {
		found[record.ID] = record
	}
	for i := range items {
		for j, part := range items[i].Parts {
			if part.Type == message.PartFile {
				record, ok := found[part.FileID]
				if !ok {
					record = file.File{ID: part.FileID, Name: part.Name, MimeType: part.MimeType, Size: part.Size, Status: file.StatusDeleted}
				}
				items[i].Parts[j] = view(record)
			}
		}
	}
	return items, nil
}

func view(f file.File) message.Part {
	status := f.Status
	if status == file.StatusPending {
		status = file.StatusAttached
	}
	return message.Part{
		Type: message.PartFile, FileID: f.ID, Name: f.Name, MimeType: f.MimeType, Size: f.Size,
		URL: "/api/im/files/" + f.ID + "/download", Metadata: map[string]any{"file_status": status},
	}
}

// Sweep 清理过期的暂存文件，并继续没有完成的删除。
func (s *Service) Sweep(ctx context.Context) error {
	records, err := s.deps.Files.ListStale(ctx, s.now(), sweepBatch)
	if err != nil {
		return fmt.Errorf("list stale files: %w", err)
	}
	for _, record := range records {
		if err := s.sweepOne(ctx, record); err != nil {
			s.deps.Logger.WarnContext(ctx, "sweep file failed, will retry", "file_id", record.ID, "error", err)
		}
	}
	return nil
}

func (s *Service) sweepOne(ctx context.Context, record file.File) error {
	if record.Status != file.StatusPending {
		return s.erase(ctx, record)
	}
	links, err := s.deps.Links.ListByFile(ctx, record.ID)
	if err != nil {
		return fmt.Errorf("list file links: %w", err)
	}
	for _, link := range links {
		exists, err := s.deps.Messages.Exists(ctx, link.MessageID)
		if err != nil {
			return fmt.Errorf("check message: %w", err)
		}
		if exists {
			// 消息已经保存，只是上次没来得及标记。
			_, err := s.deps.Files.SetStatus(ctx, record.ID, usable, file.StatusAttached, 0)
			return err
		}
	}
	return s.erase(ctx, record)
}
