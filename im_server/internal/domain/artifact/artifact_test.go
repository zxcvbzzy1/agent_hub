package artifact

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExport(t *testing.T) {
	cases := []struct {
		item          Inline
		name, content string
	}{
		{Inline{Type: "document", Title: "说明", Content: "正文", Format: "md"}, "说明.md", "正文"},
		{Inline{Type: "document", Title: "a/b:c.txt", Content: "x"}, "a_b_c.txt", "x"},
		{Inline{Type: "diff", After: "新"}, "diff-3.diff", "新"},
		{Inline{Type: "web", URL: "http://x"}, "web-3.url.txt", "http://x"},
		{Inline{Type: "web", Title: "页", HTML: "<p>"}, "页.html", "<p>"},
		{Inline{Type: "image", URL: "data:image/svg+xml;base64,PHN2Zz4="}, "image-3.svg", "<svg>"},
		{Inline{Type: "image", URL: "http://x/a.png"}, "image-3.url.txt", "http://x/a.png"},
		{Inline{Type: "deploy", Title: "站点", URL: "http://x"}, "站点.txt", "http://x"},
	}
	for _, c := range cases {
		name, content := c.item.Export(3)
		assert.Equal(t, c.name, name)
		assert.Equal(t, c.content, string(content))
	}
}

func TestContentID(t *testing.T) {
	assert.Equal(t, "id", Inline{Type: "image", URL: "http://host/api/im/artifacts/id?x=1"}.ContentID())
	assert.Empty(t, Inline{Type: "image", URL: "http://host/other"}.ContentID())
	assert.Empty(t, Inline{Type: "web", URL: "/api/im/artifacts/id"}.ContentID())
}
