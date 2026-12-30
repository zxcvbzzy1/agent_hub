package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"agenthub/internal/shared/fault"
)

func TestCheckImport(t *testing.T) {
	assert.NoError(t, CheckImport([]ImportFile{{Path: "src/a.go"}, {Path: ".env.example"}}))
	for _, path := range []string{"", "/a", "../a", "a/../b", "a//b", "a/", `a\b`, "C:/a", "a\x00"} {
		assert.True(t, fault.Is(CheckImport([]ImportFile{{Path: path}}), fault.KindInvalid), path)
	}
	assert.Error(t, CheckImport(nil))
	assert.Error(t, CheckImport([]ImportFile{{Path: "a"}, {Path: "a"}}))
	large := ImportFile{Path: "a", Size: ImportLimits.FileBytes + 1}
	assert.True(t, fault.Is(CheckImport([]ImportFile{large}), fault.KindTooLarge))
}

func TestFillTitles(t *testing.T) {
	value := map[string]any{"items": []any{map[string]any{"conversation_id": "a"}, map[string]any{"conversation_id": "b"}}}
	FillTitles(value, map[string]string{"a": "标题"})
	items := value["items"].([]any)
	assert.Equal(t, "标题", items[0].(map[string]any)["conversation_name"])
	assert.Equal(t, deletedConversation, items[1].(map[string]any)["conversation_name"])
}
