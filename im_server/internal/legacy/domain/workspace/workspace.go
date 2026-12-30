// Package workspace 定义目录导入的规则。
package workspace

import (
	"io"
	"strings"

	"agenthub/internal/shared/fault"
)

// Limits 是目录导入的上限。
type Limits struct {
	FileBytes  int64 `json:"file_bytes"`
	TotalBytes int64 `json:"total_bytes"`
	Files      int   `json:"files"`
}

// ImportLimits 是当前使用的上限。
var ImportLimits = Limits{FileBytes: 20 << 20, TotalBytes: 200 << 20, Files: 5000}

// ImportFile 是目录里的一个文件，Path 是相对路径。
type ImportFile struct {
	Path string
	Size int64
	Open func() (io.ReadCloser, error)
}

// Ref 指向 agent_flow 里的一个工作目录。
type Ref struct {
	ID      string
	OwnerID string
}

// ValidateImport 检查文件清单。
func ValidateImport(files []ImportFile) error {
	if len(files) == 0 {
		return fault.Invalid("目录里没有文件")
	}
	if len(files) > ImportLimits.Files {
		return fault.New(fault.KindTooLarge, "目录里的文件数量超过上限")
	}
	seen := make(map[string]bool, len(files))
	var total int64
	for _, item := range files {
		if !validPath(item.Path) {
			return fault.Invalid("导入路径必须是目录内的相对路径: " + item.Path)
		}
		if seen[item.Path] {
			return fault.Invalid("导入路径重复: " + item.Path)
		}
		seen[item.Path] = true
		total += item.Size
		if item.Size > ImportLimits.FileBytes || total > ImportLimits.TotalBytes {
			return fault.New(fault.KindTooLarge, "目录导入超过文件大小或总大小限制")
		}
	}
	return nil
}

func validPath(path string) bool {
	if path == "" || strings.ContainsAny(path, "\\:\x00") {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}
