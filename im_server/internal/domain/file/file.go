// Package file 定义用户上传的文件。
package file

import (
	"strings"
	"time"
	"unicode/utf8"

	"agenthub/internal/domain/clock"
)

// MaxSize 是单个附件的大小上限。
const MaxSize = 100 << 20

// PendingTTL 是没有发送的文件保留的时间。
const PendingTTL = 24 * time.Hour

const maxNameBytes = 200

// 文件的状态。
const (
	StatusPending  = "pending"
	StatusAttached = "attached"
	StatusDeleting = "deleting"
	StatusDeleted  = "delete"
)

// File 是一个上传的文件。
type File struct {
	ID        string        `json:"file_id"`
	OwnerID   string        `json:"owner_user_id"`
	Name      string        `json:"original_name"`
	MimeType  string        `json:"mime_type"`
	Size      int64         `json:"size"`
	SHA256    string        `json:"-"`
	Status    string        `json:"status"`
	ExpiresAt clock.Seconds `json:"expires_at"`
	CreatedAt clock.Seconds `json:"created_at"`
}

// Available 判断文件是否还能使用。
func (f File) Available(now clock.Seconds) bool {
	return f.Status == StatusAttached || f.Status == StatusPending && f.ExpiresAt > now
}

// Page 是文件列表的一页。
type Page struct {
	Items   []File
	HasMore bool
}

// Link 记录文件用在哪条消息里。
type Link struct {
	FileID         string
	MessageID      string
	ConversationID string
	CreatedAt      clock.Seconds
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
