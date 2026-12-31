package mongo

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"agenthub/internal/infra/interfaces"
)

// EnsureIndexes 创建需要的索引，可以重复执行。
func (c *Client) EnsureIndexes(ctx context.Context) error {
	for name, models := range indexPlan() {
		if _, err := c.db.Collection(name).Indexes().CreateMany(ctx, models); err != nil {
			return fmt.Errorf("create indexes on %s: %w", name, err)
		}
	}
	return nil
}

func indexPlan() map[string][]mongo.IndexModel {
	return map[string][]mongo.IndexModel{
		usersCollection: {unique(usernameIndex, "username"), unique(emailIndex, "email")},
		sessionsCollection: {
			{Keys: bson.D{{Key: "expires_at", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0).SetName("ttl_expires_at")},
			index("by_user", "user_id"),
		},
		conversationsCollection: {index("by_owner", "owner_id", "-updated_at", "-_id"), only("deleting", bson.M{"deleting": true})},
		messagesCollection: {
			index("by_conversation", "conversation_id", "-created_at", "-_id"),
			index("by_run", "run_id"), only("status", bson.M{"status": interfaces.MessageQueued}),
			{Keys: bson.D{{Key: "sender_id", Value: 1}, {Key: "client_message_id", Value: 1}},
				Options: options.Index().SetUnique(true).SetName("uniq_client_message").
					SetPartialFilterExpression(bson.M{"client_message_id": bson.M{"$exists": true}})},
		},
		actionsCollection: {index("by_message", "message_id"), index("by_conversation", "conversation_id")},
		runsCollection: {
			index("by_conversation", "conversation_id", "-created_at", "-_id"),
			index("by_owner", "owner_id", "status", "-created_at", "-_id"),
			index("by_status", "status", "created_at", "_id"),
		},
		eventsCollection: {
			index("by_conversation", "conversation_id", "-created_at", "-_id"),
			index("by_run", "run_id"),
			only("pushed", bson.M{"pushed": false}),
		},
		favoritesCollection: {index("by_conversation", "conversation_id", "created_at", "_id")},
		filesCollection:     {index("by_owner", "owner_id", "status", "-_id"), index("by_status", "status", "expires_at")},
		fileLinksCollection: {
			unique("uniq_file_message", "file_id", "message_id"),
			index("by_message", "message_id"), index("by_conversation", "conversation_id"),
		},
		artifactsCollection: {index("by_owner", "owner_id", "-created_at", "-_id")},
	}
}

// index 创建普通索引，字段名前加 - 表示倒序。
func index(name string, fields ...string) mongo.IndexModel {
	keys := bson.D{}
	for _, field := range fields {
		order := 1
		if field[0] == '-' {
			field, order = field[1:], -1
		}
		keys = append(keys, bson.E{Key: field, Value: order})
	}
	return mongo.IndexModel{Keys: keys, Options: options.Index().SetName(name)}
}

func unique(name string, fields ...string) mongo.IndexModel {
	model := index(name, fields...)
	model.Options.SetUnique(true)
	return model
}

// only 只索引符合条件的少量数据，按时间排序。
func only(field string, filter bson.M) mongo.IndexModel {
	model := index("only_"+field, field, "created_at", "_id")
	model.Options.SetPartialFilterExpression(filter)
	return model
}
