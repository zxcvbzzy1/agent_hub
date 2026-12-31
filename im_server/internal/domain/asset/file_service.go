package asset

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
	"agenthub/internal/shared/ident"
)

const sweepBatch = 100

// FileDeps 是附件服务的依赖，全部来自 infra 的统一接口。
type FileDeps struct {
	Files  interfaces.FileRepository
	Links  interfaces.LinkRepository
	Blobs  interfaces.BlobStore
	Remote interfaces.InputFileGateway
	IDs    interfaces.IDGenerator
	Now    func() time.Time
	Logger *slog.Logger
}

// FileService 管理附件的上传、使用、下载和清理。
type FileService struct{ deps FileDeps }

// NewFileService 创建附件服务。
func NewFileService(deps FileDeps) *FileService { return &FileService{deps: deps} }

func (s *FileService) now() clock.Seconds { return clock.From(s.deps.Now()) }

// Upload 保存附件。没有随消息发出时，24 小时后自动删除。
func (s *FileService) Upload(ctx context.Context, userID, name, mimeType string, content io.Reader) (*File, error) {
	id := s.deps.IDs.NewID()
	size, digest, err := s.deps.Blobs.Save(ctx, id, content, MaxFile)
	if err != nil {
		return nil, fmt.Errorf("save file: %w", err)
	}
	file := newFile(id, userID, name, mimeType, size, digest, s.now())
	if err := s.deps.Files.Create(ctx, file.data); err != nil {
		if cleanup := s.deps.Blobs.Delete(context.WithoutCancel(ctx), id); cleanup != nil {
			s.deps.Logger.ErrorContext(ctx, "remove orphan file failed", "file_id", id, "error", cleanup)
		}
		return nil, fmt.Errorf("create file: %w", err)
	}
	return file, nil
}

// List 返回用户已经发送过的附件，before 是上一页最后一个附件。more 表示后面还有。
func (s *FileService) List(ctx context.Context, userID, before string, limit int) (items []*File, more bool, err error) {
	records, err := s.deps.Files.ListAttached(ctx, userID, before, limit+1)
	if err != nil {
		return nil, false, fmt.Errorf("list files: %w", err)
	}
	for _, record := range records[:min(limit, len(records))] {
		items = append(items, &File{data: record})
	}
	return items, len(records) > limit, nil
}

// Download 打开自己的附件。
func (s *FileService) Download(ctx context.Context, userID, id string) (*File, io.ReadCloser, error) {
	file, err := s.owned(ctx, userID, id)
	if err != nil {
		return nil, nil, err
	}
	if !file.available(s.now()) {
		return nil, nil, fault.New(fault.KindGone, "文件已删除或过期")
	}
	content, err := s.deps.Blobs.Open(ctx, id)
	if err != nil {
		return nil, nil, fmt.Errorf("open file: %w", err)
	}
	return file, content, nil
}

func (s *FileService) owned(ctx context.Context, userID, id string) (*File, error) {
	record, err := s.deps.Files.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get file: %w", err)
	}
	file := &File{data: record}
	return file, file.checkOwner(userID)
}

// Delete 删除自己的附件，包括 agent_flow 里的副本。中途失败时由 Sweep 继续。
func (s *FileService) Delete(c *domain.Ctx, id string) (*File, error) {
	file, err := s.owned(c, c.User.ID, id)
	if err != nil {
		return nil, err
	}
	if file.deleted() {
		return file, nil
	}
	return file, s.erase(c, file)
}

// erase 按固定顺序清理：标记、远端副本、内容、记录。每一步都可以重复执行。
func (s *FileService) erase(c *domain.Ctx, file *File) error {
	id := file.ID()
	from := append([]string{interfaces.FileDeleting}, usable...)
	if _, err := s.deps.Files.SetStatus(c, id, from, interfaces.FileDeleting, file.data.ExpiresAt); err != nil {
		return fmt.Errorf("mark file deleting: %w", err)
	}
	if err := s.deps.Remote.DeleteInputFile(c, file.data.OwnerID, id); err != nil {
		return fmt.Errorf("delete remote copy: %w", err)
	}
	if err := s.deps.Blobs.Delete(c, id); err != nil {
		return fmt.Errorf("delete file: %w", err)
	}
	links, err := s.deps.Links.ListByFile(c, id)
	if err != nil {
		return fmt.Errorf("list file links: %w", err)
	}
	if _, err := s.deps.Files.SetStatus(c, id, []string{interfaces.FileDeleting}, interfaces.FileDeleted, 0); err != nil {
		return fmt.Errorf("mark file deleted: %w", err)
	}
	file.markDeleted()
	for _, link := range links {
		c.Emit(event.Event{ID: ident.Derive(event.FileDeleted, id, link.ConversationID), Name: event.FileDeleted,
			ConversationID: link.ConversationID, Payload: map[string]any{"file_id": id}})
	}
	return nil
}

// Hold 检查附件归属，并为一条消息占用附件。消息保存后要调用 Commit，没有保存时调用 Release。
func (s *FileService) Hold(c *domain.Ctx, messageID, conversationID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	now := s.now()
	links := make([]interfaces.LinkRecord, 0, len(ids))
	files := make([]domain.File, 0, len(ids))
	for _, id := range ids {
		file, err := s.hold(c, id, now)
		if err != nil {
			return err
		}
		files = append(files, file.describe())
		links = append(links, interfaces.LinkRecord{FileID: id, MessageID: messageID, ConversationID: conversationID, CreatedAt: now})
	}
	if err := s.deps.Links.Add(c, links); err != nil {
		return fmt.Errorf("link files: %w", err)
	}
	c.Asset.Files, c.Asset.Held = files, true
	return nil
}

func (s *FileService) hold(c *domain.Ctx, id string, now clock.Seconds) (*File, error) {
	file, err := s.owned(c, c.User.ID, id)
	if fault.Is(err, fault.KindNotFound) {
		return nil, fault.Invalid("只能发送自己上传的文件")
	}
	if err != nil {
		return nil, err
	}
	if !file.available(now) {
		return nil, fault.New(fault.KindGone, "文件已删除或过期，请重新上传")
	}
	if file.pending() {
		// 延长有效期，避免发送过程中被清理。
		if _, err := s.deps.Files.SetStatus(c, id, usable, interfaces.FilePending, now.Add(PendingTTL)); err != nil {
			return nil, fmt.Errorf("hold file: %w", err)
		}
	}
	return file, nil
}

// Commit 在消息保存后把附件标记为已发送。失败时由 Sweep 补上。
func (s *FileService) Commit(c *domain.Ctx, ids []string) {
	c.Asset.Held = false
	for _, id := range ids {
		if _, err := s.deps.Files.SetStatus(c, id, usable, interfaces.FileAttached, 0); err != nil {
			s.deps.Logger.WarnContext(c, "commit file failed, sweeper will recover", "file_id", id, "error", err)
		}
	}
}

// Release 在消息没有保存时取消占用。已经 Commit 时不做任何事。
func (s *FileService) Release(c *domain.Ctx, messageID string) error {
	if !c.Asset.Held {
		return nil
	}
	c.Asset.Held = false
	return s.Detach(c, messageID)
}

// Detach 去掉附件和一条消息的关系，附件本身保留，可以重新发送。
func (s *FileService) Detach(c *domain.Ctx, messageID string) error {
	if err := s.deps.Links.RemoveByMessage(c, messageID); err != nil {
		return fmt.Errorf("release files: %w", err)
	}
	return nil
}

// Describe 读取附件的当前状态，找不到的附件不返回。
func (s *FileService) Describe(c *domain.Ctx, ids []string) error {
	c.Asset.Files = nil
	if len(ids) == 0 {
		return nil
	}
	records, err := s.deps.Files.GetMany(c, ids)
	if err != nil {
		return fmt.Errorf("get files: %w", err)
	}
	for _, record := range records {
		c.Asset.Files = append(c.Asset.Files, (&File{data: record}).describe())
	}
	return nil
}

// Send 把附件传给 agent_flow。已经删除的附件不再发送，其余内容照常执行。
func (s *FileService) Send(c *domain.Ctx, ids []string) error {
	c.Asset.Inputs = nil
	if len(ids) == 0 {
		return nil
	}
	records, err := s.deps.Files.GetMany(c, ids)
	if err != nil {
		return fmt.Errorf("get files: %w", err)
	}
	var sending []interfaces.FileRecord
	for _, record := range records {
		if (&File{data: record}).sendable() {
			sending = append(sending, record)
			c.Asset.Inputs = append(c.Asset.Inputs, domain.InputFile{FileID: record.ID, SHA256: record.SHA256})
		}
	}
	if err := s.deps.Remote.Upload(c, c.User.ID, sending); err != nil {
		return fmt.Errorf("upload files: %w", err)
	}
	return nil
}

// Unlink 删除会话的附件关系，附件本身保留。
func (s *FileService) Unlink(c *domain.Ctx) error {
	if err := s.deps.Links.RemoveByConversation(c, c.Request.ConversationID); err != nil {
		return fmt.Errorf("remove file links: %w", err)
	}
	return nil
}

// Sweeping 是一次清理里的一个附件，以及使用它的消息。
type Sweeping struct {
	file     *File
	messages []string
}

// FindStale 返回过期的暂存附件，以及没有删除干净的附件。使用它们的消息写入 Asset.MessageIDs。
func (s *FileService) FindStale(c *domain.Ctx) ([]Sweeping, error) {
	records, err := s.deps.Files.ListStale(c, s.now(), sweepBatch)
	if err != nil {
		return nil, fmt.Errorf("list stale files: %w", err)
	}
	stale := make([]Sweeping, 0, len(records))
	for _, record := range records {
		one := Sweeping{file: &File{data: record}}
		if one.file.pending() {
			links, err := s.deps.Links.ListByFile(c, record.ID)
			if err != nil {
				return nil, fmt.Errorf("list file links: %w", err)
			}
			for _, link := range links {
				one.messages = append(one.messages, link.MessageID)
			}
			c.Asset.MessageIDs = append(c.Asset.MessageIDs, one.messages...)
		}
		stale = append(stale, one)
	}
	return stale, nil
}

// Sweep 清理附件。消息已经保存、只是上次没来得及标记的附件会保留。单个失败时留到下次。
func (s *FileService) Sweep(c *domain.Ctx, stale []Sweeping) {
	for _, one := range stale {
		if err := s.sweepOne(c, one); err != nil {
			s.deps.Logger.WarnContext(c, "sweep file failed, will retry", "file_id", one.file.ID(), "error", err)
		}
	}
}

func (s *FileService) sweepOne(c *domain.Ctx, one Sweeping) error {
	for _, id := range one.messages {
		if c.Chat.Saved[id] {
			if _, err := s.deps.Files.SetStatus(c, one.file.ID(), usable, interfaces.FileAttached, 0); err != nil {
				return fmt.Errorf("keep file: %w", err)
			}
			return nil
		}
	}
	return s.erase(c, one.file)
}
