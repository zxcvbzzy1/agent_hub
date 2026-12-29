// Package mongostore 用 MongoDB 实现各个仓储接口。
package mongostore

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

const (
	usersCollection    = "im_users"
	sessionsCollection = "im_sessions"
	usernameIndex      = "uniq_username"
	emailIndex         = "uniq_email"
)

// Client 持有一个数据库连接。
type Client struct {
	client *mongo.Client
	db     *mongo.Database
}

// Connect 建立连接并确认数据库可用。
func Connect(ctx context.Context, url, database string) (*Client, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(url).SetAppName("im_server"))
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

// EnsureIndexes 创建需要的索引，可以重复执行。
func (c *Client) EnsureIndexes(ctx context.Context) error {
	plan := map[string][]mongo.IndexModel{
		usersCollection: {
			{Keys: bson.D{{Key: "username", Value: 1}}, Options: options.Index().SetUnique(true).SetName(usernameIndex)},
			{Keys: bson.D{{Key: "email", Value: 1}}, Options: options.Index().SetUnique(true).SetName(emailIndex)},
		},
		sessionsCollection: {
			{Keys: bson.D{{Key: "expires_at", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0).SetName("ttl_expires_at")},
			{Keys: bson.D{{Key: "user_id", Value: 1}}, Options: options.Index().SetName("by_user")},
		},
	}
	for name, models := range plan {
		if _, err := c.db.Collection(name).Indexes().CreateMany(ctx, models); err != nil {
			return fmt.Errorf("create indexes on %s: %w", name, err)
		}
	}
	return nil
}
