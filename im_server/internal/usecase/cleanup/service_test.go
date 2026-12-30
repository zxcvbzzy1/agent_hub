package cleanup

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/legacy/domain/conversation"
	"agenthub/internal/legacy/domain/run"
	"agenthub/internal/shared/fault"
)

type world struct {
	conversation *conversation.Conversation
	runs         []run.Run
	steps        []string
	failAt       string
}

func (w *world) step(name string) error {
	w.steps = append(w.steps, name)
	if name == w.failAt {
		return errors.New("临时故障")
	}
	return nil
}

func (w *world) GetDeleting(context.Context, string) (conversation.Conversation, error) {
	if w.conversation == nil {
		return conversation.Conversation{}, fault.NotFound("会话不存在")
	}
	return *w.conversation, nil
}

func (w *world) ListDeleting(context.Context, int) ([]conversation.Conversation, error) {
	if w.conversation == nil {
		return nil, nil
	}
	return []conversation.Conversation{*w.conversation}, nil
}

func (w *world) Delete(context.Context, string) error {
	w.conversation = nil
	return w.step("conversation")
}
func (w *world) RemoveAgent(context.Context, string, string) error { return nil }
func (w *world) DeleteRun(_ context.Context, id string) error {
	if err := w.step("remote " + id); err != nil {
		return err
	}
	return fault.NotFound("运行不存在")
}
func (w *world) DeleteWorkspace(_ context.Context, _, id string) error {
	return w.step("workspace " + id)
}
func (w *world) RemoveByConversation(context.Context, string) error { return w.step("data") }

type runStore struct{ *world }

func (r runStore) ListByConversation(context.Context, string, int) ([]run.Run, error) {
	return r.runs, nil
}
func (r runStore) RequestCancel(_ context.Context, id string) error { return r.step("cancel " + id) }
func (r runStore) Delete(_ context.Context, id string) error {
	r.runs = r.runs[1:]
	return r.step("run " + id)
}

func newWorld() (*world, *Service) {
	w := &world{
		conversation: &conversation.Conversation{ID: "c", Deleting: true,
			Workspace: conversation.Workspace{Path: "/existing", CustomID: "custom", ManagedID: "managed"}},
		runs: []run.Run{{ID: "r1", Status: run.StatusRunning}, {ID: "r2", Status: run.StatusFinished}},
	}
	return w, New(Deps{Conversations: w, Runs: runStore{w}, Remote: w, Purgers: []Purger{w}, Logger: slog.New(slog.DiscardHandler)})
}

func TestDeleteConversation(t *testing.T) {
	w, service := newWorld()
	require.NoError(t, service.DeleteConversation(t.Context(), "c"))
	// 用户指定的已有目录 custom 不会被删除。
	assert.Equal(t, []string{"cancel r1", "remote r1", "run r1", "remote r2", "run r2", "data", "workspace managed", "conversation"}, w.steps)
	require.NoError(t, service.DeleteConversation(t.Context(), "c"), "重复删除不报错")
}

func TestInterruptedDeletionContinuesLater(t *testing.T) {
	w, service := newWorld()
	w.failAt = "remote r2"
	require.Error(t, service.DeleteConversation(t.Context(), "c"))
	require.NotNil(t, w.conversation)
	w.failAt = ""
	require.NoError(t, service.Resume(t.Context()))
	assert.Nil(t, w.conversation)
}
