package httpapi

import (
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// handler 是除登录以外全部接口的处理器。
type handler struct {
	deps Deps
	errs errorWriter
}

func item(c *gin.Context, value any) { c.JSON(http.StatusOK, gin.H{"item": value}) }

// items 保证列表为空时返回 []，而不是 null。
func items[T any](c *gin.Context, values []T) {
	if values == nil {
		values = []T{}
	}
	c.JSON(http.StatusOK, gin.H{"items": values})
}

func (h handler) item(c *gin.Context, value any, err error) {
	if err != nil {
		h.errs.write(c, err)
		return
	}
	item(c, value)
}

// raw 直接返回 agent_flow 给出的内容，它已经带有 item 或 items。
func (h handler) raw(c *gin.Context, value map[string]any, err error) {
	if err != nil {
		h.errs.write(c, err)
		return
	}
	c.JSON(http.StatusOK, value)
}

func respondItems[T any](h handler, c *gin.Context, values []T, err error) {
	if err != nil {
		h.errs.write(c, err)
		return
	}
	items(c, values)
}

func userID(c *gin.Context) string { return currentUser(c).ID }

// number 读取整数参数，超出范围时返回 422。
func number(c *gin.Context, name string, fallback, smallest, largest int) (int, bool) {
	text := c.Query(name)
	if text == "" {
		return fallback, true
	}
	value, err := strconv.Atoi(text)
	if err != nil || value < smallest || value > largest {
		abort(c, http.StatusUnprocessableEntity, name+" 参数不正确")
		return 0, false
	}
	return value, true
}

// download 返回文件内容。支持定位的内容可以断点续传。
func download(c *gin.Context, name, contentType string, content io.ReadCloser) {
	defer func() { _ = content.Close() }()
	header := c.Writer.Header()
	header.Set("Content-Type", contentType)
	header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "private, no-store")
	if seeker, ok := content.(io.ReadSeeker); ok {
		http.ServeContent(c.Writer, c.Request, "", time.Time{}, seeker)
		return
	}
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, content)
}

func orEmpty[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}
