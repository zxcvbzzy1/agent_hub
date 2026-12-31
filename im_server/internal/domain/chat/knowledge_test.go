package chat

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/infra/interfaces"
)

func TestKnowledgeScope(t *testing.T) {
	old := &Conversation{data: interfaces.ConversationRecord{}}
	assert.Equal(t, KnowledgeScope{Mode: "all", BaseIDs: []string{}}, old.View().Knowledge, "以前的会话可以查全部")

	chosen := KnowledgeScope{Mode: "selected", BaseIDs: []string{"b"}}
	require.NoError(t, old.change(ConversationChanges{Knowledge: &chosen}, 1))
	assert.Equal(t, chosen, old.View().Knowledge)
	for _, wrong := range []KnowledgeScope{{}, {Mode: "other"}, {Mode: "selected"}, {Mode: "selected", BaseIDs: make([]string, 101)}} {
		require.Error(t, old.change(ConversationChanges{Knowledge: &wrong}, 1))
	}
	assert.Equal(t, chosen, old.View().Knowledge)

	copied, err := newConversation("c", "u", ConversationDraft{}, old, "react", 1)
	require.NoError(t, err)
	assert.Equal(t, chosen, copied.View().Knowledge, "复制会话时沿用")
	require.NoError(t, copied.change(ConversationChanges{Knowledge: &KnowledgeScope{Mode: "off", BaseIDs: []string{"b"}}}, 1))
	assert.Equal(t, KnowledgeScope{Mode: "off", BaseIDs: []string{}}, copied.View().Knowledge)
	assert.Equal(t, chosen, old.View().Knowledge)
}
