package flow_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain/chat"
	"agenthub/internal/domain/task"
	"agenthub/internal/infra/interfaces"
	"agenthub/internal/shared/fault"
)

func TestPermissionsBelongToTheConversationOwner(t *testing.T) {
	a := newApp(t)
	id := a.conversation(t, chat.ConversationDraft{})
	a.w.Flow.Permissions[id] = interfaces.Permissions{Items: []map[string]any{{"id": "rm"}, {"id": "sudo"}}}

	_, err := a.ListPermissions(t.Context(), "other", id)
	assert.True(t, fault.Is(err, fault.KindNotFound))
	assert.True(t, fault.Is(a.RevokePermission(t.Context(), "other", id, "rm"), fault.KindNotFound))

	require.NoError(t, a.RevokePermission(t.Context(), user, id, "rm"))
	saved, err := a.ListPermissions(t.Context(), user, id)
	require.NoError(t, err)
	assert.Equal(t, []map[string]any{{"id": "sudo"}}, saved.Items)

	require.NoError(t, a.DeleteConversation(t.Context(), user, id))
	assert.Empty(t, a.w.Flow.Permissions)
}

func TestRememberChecksTheOwner(t *testing.T) {
	a := newApp(t)
	_, started := a.start(t, text("好"))
	_, err := a.Tasks.Remember(t.Context(), "other", started.Run.ID, "c")
	assert.True(t, fault.Is(err, fault.KindNotFound))
	_, err = a.Tasks.Remember(t.Context(), user, started.Run.ID, "c")
	require.NoError(t, err)
	assert.Equal(t, []string{"c"}, a.w.Flow.Remembered)
}

func TestUpdatePermissionsReleasesTheActiveRun(t *testing.T) {
	a := newApp(t)
	full := true
	changes := task.PermissionChanges{FullAccess: &full, Tools: map[string]string{"bash": "ask"}}
	id, started := a.start(t, text("好"))
	_, err := a.UpdatePermissions(t.Context(), "other", id, changes)
	assert.True(t, fault.Is(err, fault.KindNotFound))

	saved, err := a.UpdatePermissions(t.Context(), user, id, changes)
	require.NoError(t, err)
	assert.True(t, saved.FullAccess)
	assert.Equal(t, map[string]string{"bash": "ask"}, saved.Tools)

	idle := a.conversation(t, chat.ConversationDraft{})
	_, err = a.UpdatePermissions(t.Context(), user, idle, changes)
	require.NoError(t, err)
	assert.Equal(t, []string{started.Run.ID, ""}, a.w.Flow.Released)
}
