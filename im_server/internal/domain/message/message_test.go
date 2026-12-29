package message

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func filePart(id string) Part { return Part{Type: PartFile, FileID: id} }

func TestDraftValidate(t *testing.T) {
	many := make([]Part, 0, MaxAttachments+1)
	for i := range MaxAttachments + 1 {
		many = append(many, filePart(string(rune('a'+i))))
	}
	bad := map[string][]Part{
		"没有内容": nil, "只有空白": {{Type: PartText, Text: " \n"}}, "未知类型": {{Type: "html", Text: "x"}},
		"附件没有编号": {filePart("")}, "附件重复": {filePart("a"), filePart("a")}, "附件太多": many,
	}
	for name, parts := range bad {
		assert.Error(t, Draft{Parts: parts}.Validate(), name)
	}
	assert.NoError(t, Draft{Parts: []Part{filePart("a")}}.Validate())
	assert.NoError(t, Draft{Parts: []Part{{Type: PartText, Text: "你好"}}}.Validate())
}

func TestSameAsIgnoresServerFields(t *testing.T) {
	draft := Draft{ConversationID: "c", Parts: []Part{filePart("a")}}
	saved := Message{ConversationID: "c", Parts: []Part{{Type: PartFile, FileID: "a", Name: "报告.pdf", Size: 3}}}
	assert.True(t, draft.SameAs(saved))
	saved.Parts[0].FileID = "b"
	assert.False(t, draft.SameAs(saved))
}

func TestRunnable(t *testing.T) {
	assert.NoError(t, Message{SenderType: SenderUser}.Runnable())
	assert.Error(t, Message{SenderType: SenderAgent}.Runnable())
	assert.Error(t, Message{SenderType: SenderUser, Metadata: map[string]any{"source": SourceAnswer}}.Runnable())
}
