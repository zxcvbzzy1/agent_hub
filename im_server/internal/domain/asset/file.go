// Package asset 是附件和产物业务：用户上传的附件、上传的产物，以及打包下载。
package asset

import (
	"strings"
	"time"
	"unicode/utf8"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
)

const (
	// MaxFile 是单个附件的大小上限。
	MaxFile = 100 << 20
	// PendingTTL 是没有发送的附件保留的时间。
	PendingTTL = 24 * time.Hour

	maxNameBytes = 200
)

var usable = []string{interfaces.FilePending, interfaces.FileAttached}

// File 是一个附件。上传后是暂存状态，随消息发出后一直保留，删除时先标记再清理内容。
type File struct{ data interfaces.FileRecord }

func newFile(id, ownerID, name, mimeType string, size int64, digest string, now clock.Seconds) *File {
	return &File{data: interfaces.FileRecord{
		ID: id, OwnerID: ownerID, Name: CleanName(name), MimeType: mimeType, Size: size, SHA256: digest,
		Status: interfaces.FilePending, ExpiresAt: now.Add(PendingTTL), CreatedAt: now,
	}}
}

// ID 返回编号。
func (f *File) ID() string { return f.data.ID }

// Name 返回上传时的文件名。
func (f *File) Name() string { return f.data.Name }

// checkOwner 确认附件属于用户。
func (f *File) checkOwner(userID string) error {
	if f.data.OwnerID != userID {
		return fault.NotFound("文件不存在")
	}
	return nil
}

func (f *File) pending() bool { return f.data.Status == interfaces.FilePending }

func (f *File) deleted() bool { return f.data.Status == interfaces.FileDeleted }

// available 判断附件是否还能使用。
func (f *File) available(now clock.Seconds) bool {
	return f.data.Status == interfaces.FileAttached || f.pending() && f.data.ExpiresAt > now
}

// sendable 判断附件能不能发给智能体。暂存的附件已经被消息占用，不再检查有效期。
func (f *File) sendable() bool { return f.pending() || f.data.Status == interfaces.FileAttached }

func (f *File) markDeleted() { f.data.Status, f.data.ExpiresAt = interfaces.FileDeleted, 0 }

// describe 返回其他业务能看到的说明。
func (f *File) describe() domain.File {
	return domain.File{ID: f.data.ID, Name: f.data.Name, MimeType: f.data.MimeType, Size: f.data.Size, Status: f.data.Status}
}

// CleanName 去掉路径和控制字符，并限制长度。
func CleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '/' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	for len(name) > maxNameBytes {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	if name == "" {
		return "file.bin"
	}
	return name
}
