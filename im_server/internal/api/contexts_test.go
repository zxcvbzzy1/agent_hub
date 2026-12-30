package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"agenthub/internal/domain/agent"
)

type stubContexts struct {
	ContextService
	choices []agent.ContextChoice
}

func (s *stubContexts) SaveLayout(_ context.Context, _, _ string, choices []agent.ContextChoice) (agent.ContextLayout, error) {
	s.choices = choices
	return agent.ContextLayout{Items: []agent.ContextSource{{ProviderID: "skill", Stable: true}}, Customized: true}, nil
}

func TestSaveContextLayout(t *testing.T) {
	contexts := &stubContexts{}
	server := newServer(t, Deps{Contexts: contexts})
	put := func(body string) (int, string) {
		response := send(t, server, http.MethodPut, "/api/im/agents/a/context-layout", strings.NewReader(body), nil)
		raw, err := io.ReadAll(response.Body)
		require.NoError(t, err)
		return response.StatusCode, string(raw)
	}
	code, body := put(`{"items":[{"provider_id":"history","enabled":true},{"provider_id":"skill","enabled":false}]}`)
	assert.Equal(t, http.StatusOK, code)
	assert.JSONEq(t, `{"item":{"items":[{"provider_id":"skill","enabled":false,"required":false,"stable":true}],"customized":true}}`, body)
	assert.Equal(t, []agent.ContextChoice{{ProviderID: "history", Enabled: true}, {ProviderID: "skill"}}, contexts.choices)
	// 没有写明开关时拒绝，避免误关。
	code, _ = put(`{"items":[{"provider_id":"history"}]}`)
	assert.Equal(t, http.StatusUnprocessableEntity, code)
}
