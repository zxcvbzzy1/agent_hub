// Package mongostore 用 MongoDB 实现各个仓储接口。
package mongostore

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	usersCollection         = "im_users"
	sessionsCollection      = "im_sessions"
	conversationsCollection = "im_conversations"
	messagesCollection      = "im_messages"
	actionsCollection       = "im_message_actions"
	runsCollection          = "im_runs"
	eventsCollection        = "im_events"
	favoritesCollection     = "im_favorites"
	filesCollection         = "im_files"
	fileLinksCollection     = "im_conversation_files"
	artifactsCollection     = "im_artifacts"
	usernameIndex           = "uniq_username"
	emailIndex              = "uniq_email"
)

// Client 持有一个数据库连接。
type Client struct {
	client *mongo.Client
	db     *mongo.Database
}

// Connect 建立连接并确认数据库可用。
func Connect(ctx context.Context, url, database string) (*Client, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(url).SetAppName("im_server").SetRegistry(newRegistry()).
		SetBSONOptions(&options.BSONOptions{NilSliceAsEmpty: true, NilMapAsEmpty: true}))
	if err != nil {
		return nil, fmt.Errorf("connect mongo: %w", err)
	}
	c := &Client{client: client, db: client.Database(database)}
	if err := c.Ping(ctx); err != nil {
		_ = client.Disconnect(context.WithoutCancel(ctx))
		return nil, err
	}
	return c, nil
}

// Ping 检查主节点是否可用。
func (c *Client) Ping(ctx context.Context) error {
	if err := c.client.Ping(ctx, readpref.Primary()); err != nil {
		return fmt.Errorf("ping mongo: %w", err)
	}
	return nil
}

// Close 断开连接。
func (c *Client) Close(ctx context.Context) error {
	if err := c.client.Disconnect(ctx); err != nil {
		return fmt.Errorf("disconnect mongo: %w", err)
	}
	return nil
}
