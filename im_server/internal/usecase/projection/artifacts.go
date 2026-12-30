package projection

import (
	"strings"

	"agenthub/internal/legacy/domain/message"
	"agenthub/internal/legacy/domain/run"
)

const artifactPrefix = "artifacts."

// artifactParts 把运行过程中展示过的产物放进回复。同一个产物重复展示时保留最新的。
func artifactParts(events []run.Event) []message.Part {
	var parts []message.Part
	index := map[string]int{}
	for _, e := range events {
		artifact, ok := e.Payload["artifact"].(map[string]any)
		if !ok || !strings.HasPrefix(e.Name, artifactPrefix) {
			continue
		}
		part := artifactPart(e, artifact)
		key := identity(artifact)
		if position, seen := index[key]; seen {
			parts[position] = part
			continue
		}
		index[key] = len(parts)
		parts = append(parts, part)
	}
	return parts
}

func identity(artifact map[string]any) string {
	kind := field(artifact, "type")
	for _, key := range []string{"deployment_id", "url"} {
		if value := field(artifact, key); value != "" {
			return strings.Join([]string{kind, key, value}, "|")
		}
	}
	return strings.Join([]string{kind, field(artifact, "title"), field(artifact, "file_path"), field(artifact, "content"),
		field(artifact, "after"), field(artifact, "html")}, "|")
}

func artifactPart(e run.Event, artifact map[string]any) message.Part {
	kind := field(artifact, "type")
	editable, _ := artifact["editable"].(bool)
	part := message.Part{
		Type: message.PartArtifact, Title: field(artifact, "title"), Language: field(artifact, "language"),
		MimeType: field(artifact, "mime_type"), Metadata: map[string]any{
			"artifact": artifact, "artifact_type": kind, "editable": editable,
			"artifact_source": map[string]any{"event_id": e.ID, "agent_id": e.AgentID, "run_id": e.RunID, "created_at": e.CreatedAt},
		},
	}
	switch kind {
	case "document":
		part.Text = field(artifact, "content")
	case "diff":
		part.Diff = field(artifact, "after")
	default:
		part.URL = field(artifact, "url")
	}
	return part
}

func field(values map[string]any, key string) string {
	value, _ := values[key].(string)
	return value
}
