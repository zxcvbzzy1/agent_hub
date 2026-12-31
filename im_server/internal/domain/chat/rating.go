package chat

import (
	"maps"
	"slices"

	"agenthub/internal/domain"
	"agenthub/internal/shared/event"
	"agenthub/internal/shared/fault"
)

// ratings 是对回复的评价，空表示取消。
var ratings = []string{"good", "bad", ""}

const ratingKey = "rating"

// LoadReply 读取要评价的回复，只有智能体的回复可以评价。
func (s *MessageService) LoadReply(c *domain.Ctx, rating string) error {
	if !slices.Contains(ratings, rating) {
		return fault.Invalid("不支持的评价: " + rating)
	}
	message, err := s.get(c, c.Request.MessageID)
	if err != nil {
		return err
	}
	if _, err := s.deps.owned(c, c.User.ID, message.ConversationID()); err != nil {
		return err
	}
	if message.Source() != SourceReply {
		return fault.Invalid("只能评价智能体的回复")
	}
	c.Chat.Message = message
	return nil
}

// Rate 保存评价，并通知其他打开的页面。
func (s *MessageService) Rate(c *domain.Ctx, rating string) error {
	message, err := MessageOf(c)
	if err != nil {
		return err
	}
	metadata := maps.Clone(message.Metadata())
	if rating == "" {
		delete(metadata, ratingKey)
	} else {
		metadata[ratingKey] = rating
	}
	if err := s.ReplaceMetadata(c, message, metadata); err != nil {
		return err
	}
	c.Emit(event.Event{Name: event.MessageUpdated, ConversationID: message.ConversationID(), RunID: message.RunID(),
		MessageID: message.ID(), Payload: map[string]any{"message_id": message.ID(), "metadata": metadata}})
	return nil
}
