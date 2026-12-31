package chat

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"agenthub/internal/domain"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/kernel"
)

var types = contents{registry: kernel.NewRegistry()}

func draftOf(parts ...Part) (*Message, error) {
	return newMessage("m", "u", MessageDraft{ConversationID: "c", Parts: parts}, types, 1)
}

func filePart(id string) Part { return Part{Type: PartFile, FileID: id} }

func TestMessageContent(t *testing.T) {
	many := make([]Part, 0, MaxAttachments+1)
	for i := range MaxAttachments + 1 {
		many = append(many, filePart(string(rune('a'+i))))
	}
	bad := map[string][]Part{
		"没有内容": nil, "只有空白": {{Type: PartText, Text: " \n"}}, "未知类型": {{Type: "html", Text: "x"}},
		"插件没有启用": {{Type: "code", Text: "x"}}, "附件没有编号": {filePart("")}, "附件重复": {filePart("a"), filePart("a")}, "附件太多": many,
	}
	for name, parts := range bad {
		_, err := draftOf(parts...)
		assert.Error(t, err, name)
	}
	_, err := draftOf(filePart("a"))
	assert.NoError(t, err)
	_, err = draftOf(Part{Type: PartText, Text: "你好"})
	assert.NoError(t, err)
}

func TestSameAsIgnoresServerFields(t *testing.T) {
	message, err := draftOf(filePart("a"))
	assert.NoError(t, err)
	saved := &Message{types: types, data: interfaces.MessageRecord{ConversationID: "c",
		Parts: []Part{{Type: PartFile, FileID: "a", Name: "报告.pdf", Size: 3}}}}
	assert.True(t, saved.sameAs(message))
	saved.data.Parts[0].FileID = "b"
	assert.False(t, saved.sameAs(message))
}

func TestRunnable(t *testing.T) {
	message := func(sender, source string) *Message {
		return &Message{data: interfaces.MessageRecord{SenderType: sender, Metadata: map[string]any{"source": source}}}
	}
	assert.NoError(t, message(SenderUser, "").runnable())
	assert.Error(t, message(SenderAgent, "").runnable())
	assert.Error(t, message(SenderUser, SourceAnswer).runnable())
}

func TestDeletedFilesKeepTheirName(t *testing.T) {
	message := &Message{types: types, data: interfaces.MessageRecord{Parts: []Part{
		{Type: PartFile, FileID: "a", Name: "旧名"}, {Type: PartFile, FileID: "b"}}}}
	message.fillFiles([]domain.File{{ID: "b", Name: "b.txt", Status: interfaces.FilePending}})
	parts := message.data.Parts
	assert.Equal(t, "旧名", parts[0].Name)
	assert.Equal(t, interfaces.FileDeleted, parts[0].Metadata["file_status"])
	assert.Equal(t, interfaces.FileAttached, parts[1].Metadata["file_status"], "已经用在消息里的附件不再显示为暂存")
}

func TestArchivingUnpins(t *testing.T) {
	on := true
	c := &Conversation{}
	assert.NoError(t, c.change(ConversationChanges{Pinned: &on}, 1))
	assert.True(t, c.data.Pinned)
	assert.NoError(t, c.change(ConversationChanges{Archived: &on}, 2))
	assert.True(t, c.data.Archived)
	assert.False(t, c.data.Pinned)
}

func TestCopyKeepsOnlyTheUsersDirectory(t *testing.T) {
	source := &Conversation{data: interfaces.ConversationRecord{LeadAgentID: "lead", MemberAgentIDs: []string{"a"}, Mode: "plan",
		MemoryWrite: true, Workspace: interfaces.DirectoryRecord{Path: "/p", CustomID: "custom", ManagedID: "managed"}}}
	c, err := newConversation("n", "u", ConversationDraft{LeadAgentID: "other"}, source, "react", 1)
	assert.NoError(t, err)
	assert.Equal(t, "other", c.LeadAgentID())
	assert.Equal(t, []string{"a"}, c.MemberAgentIDs())
	assert.Equal(t, "plan", c.Mode())
	assert.Equal(t, "custom", c.WorkspaceID())
	assert.Empty(t, c.ManagedID())
	assert.Equal(t, DefaultTitle, c.data.Title)
}
