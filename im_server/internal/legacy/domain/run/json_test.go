package run_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"agenthub/internal/legacy/domain/run"
)

func TestJSONNeverContainsNullLists(t *testing.T) {
	data, err := json.Marshal(run.Run{Agents: []run.Card{{AgentID: "lead"}}})
	require.NoError(t, err)
	require.Contains(t, string(data), `"pending_confirmation_ids":[]`)
	require.Contains(t, string(data), `"required_agent_ids":[]`)

	data, err = json.Marshal(&run.Run{})
	require.NoError(t, err)
	require.Contains(t, string(data), `"agents":[]`)
}
