package flow_test

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
	"agenthub/internal/flow"
	"agenthub/internal/shared/fault"
)

func TestRateReply(t *testing.T) {
	a := newApp(t)
	_, started := a.start(t, text("做"))
	a.w.Flow.Stream, a.w.Flow.Result = finishedStream(), finished("好")
	require.NoError(t, a.tracker.Follow(t.Context(), started.Run.ID))
	reply := a.from(chat.SenderAgent)[0]

	saved, err := a.RateMessage(t.Context(), user, reply.ID, "good")
	require.NoError(t, err)
	assert.Equal(t, "good", saved.Metadata["rating"])
	assert.Equal(t, chat.SourceReply, saved.Metadata["source"], "保留原来的附加信息")
	assert.Equal(t, "good", a.message(t, reply.ID).Metadata["rating"])
	assert.Equal(t, "good", a.w.Flow.Ratings[started.Run.ID])
	assert.Contains(t, a.w.Events.Names(), "message.updated")

	saved, err = a.RateMessage(t.Context(), user, reply.ID, "")
	require.NoError(t, err)
	assert.NotContains(t, saved.Metadata, "rating")
	assert.Empty(t, a.w.Flow.Ratings[started.Run.ID])

	_, err = a.RateMessage(t.Context(), "other", reply.ID, "good")
	assert.True(t, fault.Is(err, fault.KindNotFound), "不能评价别人的回复")
	for id, rating := range map[string]string{started.Run.MessageID: "good", reply.ID: "很好"} {
		_, err = a.RateMessage(t.Context(), user, id, rating)
		assert.True(t, fault.Is(err, fault.KindInvalid), rating)
	}
	assert.Empty(t, a.w.Flow.Ratings[started.Run.ID])
}

func TestExportTrainingData(t *testing.T) {
	a := newApp(t)
	conversationID, first := a.start(t, text("一"))
	a.finish(t, first.Run.ID, "好")
	second, err := a.StartTask(t.Context(), user, flow.Start{ConversationID: conversationID,
		Draft: chat.MessageDraft{ConversationID: conversationID, Parts: text("二")}})
	require.NoError(t, err)
	query := task.TrainingQuery{Format: "openai_sft", IncludeFailed: true}

	item, err := a.PreviewTrainingExport(t.Context(), user, conversationID, query)
	require.NoError(t, err)
	assert.Equal(t, 2, item["rows"])
	assert.ElementsMatch(t, []string{first.Run.ID, second.Run.ID}, a.w.Flow.Exports[0].RunIDs)
	assert.True(t, a.w.Flow.Exports[0].IncludeFailed)

	query.RunIDs = []string{first.Run.ID}
	content, err := a.ExportTrainingData(t.Context(), user, "", query)
	require.NoError(t, err)
	raw, err := io.ReadAll(content)
	require.NoError(t, err)
	assert.Equal(t, "zip", string(raw))
	assert.Equal(t, query, a.w.Flow.Exports[1])

	_, err = a.PreviewTrainingExport(t.Context(), "other", conversationID, query)
	assert.True(t, fault.Is(err, fault.KindNotFound), "不能导出别人的会话")
	_, err = a.PreviewTrainingExport(t.Context(), user, a.conversation(t, chat.ConversationDraft{}), query)
	assert.True(t, fault.Is(err, fault.KindInvalid), "空会话给出原因")
	assert.Len(t, a.w.Flow.Exports, 2)
}
