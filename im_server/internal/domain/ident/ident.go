// Package ident 生成可以重复推导的编号，用来避免重试时产生重复数据。
package ident

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Derive 由固定内容推导编号，相同的输入得到相同的结果。格式与 UUID 相同。
func Derive(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	sum[6] = sum[6]&0x0f | 0x80
	sum[8] = sum[8]&0x3f | 0x80
	text := hex.EncodeToString(sum[:16])
	return strings.Join([]string{text[:8], text[8:12], text[12:16], text[16:20], text[20:]}, "-")
}
