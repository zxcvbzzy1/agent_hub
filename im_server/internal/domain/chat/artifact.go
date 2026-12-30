package chat

import (
	"strings"

	"agenthub/internal/domain"
	"agenthub/internal/kernel"
)

// artifactParts 把运行过程中展示过的产物放进回复。同一个产物重复展示时保留最新的。
// 产物插件关闭时回复里没有产物。
func (s *MessageService) artifactParts(artifacts []domain.Artifact) []Part {
	if _, supported := s.deps.types().find(PartArtifact); !supported {
		return nil
	}
	var parts []Part
	index := map[string]int{}
	for _, artifact := range artifacts {
		part, key := s.artifactPart(artifact), artifactKey(artifact.Data)
		if position, seen := index[key]; seen {
			parts[position] = part
			continue
		}
		index[key] = len(parts)
		parts = append(parts, part)
	}
	return parts
}

// artifactKey 判断两次展示是不是同一个产物。
func artifactKey(data map[string]any) string {
	kind := TextOf(data, "type")
	for _, key := range []string{"deployment_id", "url"} {
		if value := TextOf(data, key); value != "" {
			return strings.Join([]string{kind, key, value}, "|")
		}
	}
	return strings.Join([]string{kind, TextOf(data, "title"), TextOf(data, "file_path"), TextOf(data, "content"),
		TextOf(data, "after"), TextOf(data, "html")}, "|")
}

func (s *MessageService) artifactPart(artifact domain.Artifact) Part {
	kind := TextOf(artifact.Data, "type")
	editable, _ := artifact.Data["editable"].(bool)
	part := Part{
		Type: PartArtifact, Title: TextOf(artifact.Data, "title"), Language: TextOf(artifact.Data, "language"),
		MimeType: TextOf(artifact.Data, "mime_type"), Metadata: map[string]any{
			"artifact": artifact.Data, "artifact_type": kind, "editable": editable,
			"artifact_source": map[string]any{"event_id": artifact.EventID, "agent_id": artifact.AgentID,
				"run_id": artifact.RunID, "created_at": artifact.CreatedAt},
		},
	}
	for _, format := range kernel.All(s.deps.Registry, ArtifactFormats) {
		if format.Name() == kind {
			format.Fill(&part, artifact.Data)
			return part
		}
	}
	part.URL = TextOf(artifact.Data, "url")
	return part
}

// TextOf 读取一个文字字段，没有或类型不对时为空。
func TextOf(data map[string]any, key string) string {
	value, _ := data[key].(string)
	return value
}
