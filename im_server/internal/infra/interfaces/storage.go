package interfaces

import (
	"context"
	"io"
)

// BlobStore 按编号保存文件内容。
type BlobStore interface {
	// Save 超过 limit 时返回 TooLarge，不留下内容。
	Save(ctx context.Context, id string, content io.Reader, limit int64) (size int64, sha256 string, err error)
	Open(ctx context.Context, id string) (io.ReadCloser, error)
	// Delete 删除内容，不存在时不报错。
	Delete(ctx context.Context, id string) error
}
