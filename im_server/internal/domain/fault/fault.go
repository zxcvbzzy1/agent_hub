// Package fault 定义各层共用的业务错误。入口层按类型转换成状态码。
package fault

import (
	"errors"
	"fmt"
)

// Kind 是错误的类型。
type Kind int

// 业务错误的类型。没有归类的错误按内部错误处理，不把细节返回给用户。
const (
	KindInternal Kind = iota
	KindInvalid
	KindNotFound
	KindConflict
	KindGone
	KindTooLarge
	KindUnavailable
	KindTimeout
)

// Error 是可以直接展示给用户的错误。
type Error struct {
	Kind    Kind
	Message string
	Cause   error
}

func (e *Error) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

func (e *Error) Unwrap() error { return e.Cause }

// New 创建指定类型的错误。
func New(kind Kind, message string) *Error { return &Error{Kind: kind, Message: message} }

// Wrap 创建带原因的错误。原因只写进日志。
func Wrap(kind Kind, message string, cause error) *Error {
	return &Error{Kind: kind, Message: message, Cause: cause}
}

// Invalid 表示请求内容不正确。
func Invalid(message string) *Error { return New(KindInvalid, message) }

// NotFound 表示数据不存在，或者不属于当前用户。
func NotFound(message string) *Error { return New(KindNotFound, message) }

// Conflict 表示当前状态不允许这个操作。
func Conflict(message string) *Error { return New(KindConflict, message) }

// KindOf 返回错误的类型。
func KindOf(err error) Kind {
	var target *Error
	if errors.As(err, &target) {
		return target.Kind
	}
	return KindInternal
}

// Is 判断错误是不是指定类型。
func Is(err error, kind Kind) bool { return err != nil && KindOf(err) == kind }

// MessageOf 返回可以展示给用户的说明，内部错误返回空字符串。
func MessageOf(err error) string {
	var target *Error
	if errors.As(err, &target) {
		return target.Message
	}
	return ""
}
