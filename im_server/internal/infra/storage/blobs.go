// Package storage 把附件和上传产物保存在本地目录。
package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"

	"github.com/google/uuid"

	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

const (
	dirMode  = 0o700
	shardLen = 2
)

// Blobs 按编号保存内容。所有操作都限制在一个目录里。
type Blobs struct{ root *os.Root }

var _ interfaces.BlobStore = (*Blobs)(nil)

// Open 打开保存目录下的一个分区，例如附件和产物各用一个。
func Open(directory, area string) (*Blobs, error) {
	full := path.Join(directory, area)
	if err := os.MkdirAll(full, dirMode); err != nil {
		return nil, fmt.Errorf("create storage directory: %w", err)
	}
	root, err := os.OpenRoot(full)
	if err != nil {
		return nil, fmt.Errorf("open storage directory: %w", err)
	}
	return &Blobs{root: root}, nil
}

// Close 关闭目录。
func (b *Blobs) Close(context.Context) error {
	if err := b.root.Close(); err != nil {
		return fmt.Errorf("close storage directory: %w", err)
	}
	return nil
}

// location 用编号的最后两位分目录，避免一个目录里文件过多。
func location(id string) (string, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return "", fault.NotFound("文件不存在")
	}
	name := parsed.String()
	return path.Join(name[len(name)-shardLen:], name), nil
}

// Save 先写临时文件再改名，中途失败不会留下不完整的内容。
func (b *Blobs) Save(ctx context.Context, id string, content io.Reader, limit int64) (size int64, digest string, err error) {
	target, err := location(id)
	if err != nil {
		return 0, "", err
	}
	if err := b.root.MkdirAll(path.Dir(target), dirMode); err != nil {
		return 0, "", fmt.Errorf("create blob directory: %w", err)
	}
	temporary := target + ".part"
	file, err := b.root.Create(temporary)
	if err != nil {
		return 0, "", fmt.Errorf("create blob: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, ignoreMissing(b.root.Remove(temporary)))
		}
	}()
	sum := sha256.New()
	size, err = io.Copy(io.MultiWriter(file, sum), io.LimitReader(content, limit+1))
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return 0, "", fmt.Errorf("write blob: %w", err)
	}
	if size > limit {
		return 0, "", fault.New(fault.KindTooLarge, fmt.Sprintf("文件不能超过 %d MiB", limit>>20))
	}
	if err := ctx.Err(); err != nil {
		return 0, "", fmt.Errorf("save blob: %w", err)
	}
	if err := b.root.Rename(temporary, target); err != nil {
		return 0, "", fmt.Errorf("finish blob: %w", err)
	}
	return size, hex.EncodeToString(sum.Sum(nil)), nil
}

// Open 打开内容。返回的对象也实现了 io.Seeker，下载时支持断点续传。
func (b *Blobs) Open(_ context.Context, id string) (io.ReadCloser, error) {
	target, err := location(id)
	if err != nil {
		return nil, err
	}
	file, err := b.root.Open(target)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fault.NotFound("文件内容不存在")
	}
	if err != nil {
		return nil, fmt.Errorf("open blob: %w", err)
	}
	return file, nil
}

// Delete 删除内容，不存在时不报错。
func (b *Blobs) Delete(_ context.Context, id string) error {
	target, err := location(id)
	if err != nil {
		return err
	}
	return ignoreMissing(b.root.Remove(target))
}

func ignoreMissing(err error) error {
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("remove blob: %w", err)
}
