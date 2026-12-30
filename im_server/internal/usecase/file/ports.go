package file

import (
	"context"
	"io"
	"log/slog"
	"time"

	"agenthub/internal/legacy/domain/file"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/event"
)

// Repository 保存文件记录。查不到时返回 NotFound。
type Repository interface {
	Create(ctx context.Context, f file.File) error
	Get(ctx context.Context, id string) (file.File, error)
	GetMany(ctx context.Context, ids []string) ([]file.File, error)
	ListAttached(ctx context.Context, ownerID, before string, limit int) ([]file.File, error)
	// ListStale 返回过期的暂存文件，以及没有删除干净的文件。
	ListStale(ctx context.Context, now clock.Seconds, limit int) ([]file.File, error)
	// SetStatus 只在当前状态属于 from 时修改，返回是否修改。
	SetStatus(ctx context.Context, id string, from []string, to string, expiresAt clock.Seconds) (bool, error)
}

// LinkRepository 保存文件和消息的关系。
type LinkRepository interface {
	Add(ctx context.Context, links []file.Link) error
	RemoveByMessage(ctx context.Context, messageID string) error
	RemoveByConversation(ctx context.Context, conversationID string) error
	ListByFile(ctx context.Context, fileID string) ([]file.Link, error)
}

// MessageLookup 判断消息是否已经保存。
type MessageLookup interface {
	Exists(ctx context.Context, messageID string) (bool, error)
}

// BlobStore 保存文件内容。
type BlobStore interface {
	// Save 超过 limit 时返回 TooLarge，不留下内容。
	Save(ctx context.Context, id string, content io.Reader, limit int64) (size int64, sha256 string, err error)
	Open(ctx context.Context, id string) (io.ReadCloser, error)
	Delete(ctx context.Context, id string) error
}

// RemoteCopies 删除 agent_flow 里的副本。
type RemoteCopies interface {
	DeleteInputFile(ctx context.Context, ownerID, fileID string) error
}

// Publisher 发布业务事件。
type Publisher interface {
	Publish(ctx context.Context, e event.Event) error
}

// Deps 是用例的依赖。
type Deps struct {
	Files    Repository
	Links    LinkRepository
	Messages MessageLookup
	Blobs    BlobStore
	Remote   RemoteCopies
	Events   Publisher
	NewID    func() string
	Now      func() time.Time
	Logger   *slog.Logger
}
