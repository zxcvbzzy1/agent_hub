// Package redisstore 用 Redis 实现事件推送和租约。所有键都带配置里的前缀。
package redisstore

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

const poolSize = 500

// Client 持有 Redis 连接和键前缀。
type Client struct {
	rdb    *redis.Client
	prefix string
}

// Connect 建立连接并确认可用。
func Connect(ctx context.Context, url, prefix string) (*Client, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: invalid format")
	}
	// 每个打开的页面占用一个连接等待新事件。
	opts.PoolSize = poolSize
	c := &Client{rdb: redis.NewClient(opts), prefix: prefix}
	if err := c.Ping(ctx); err != nil {
		_ = c.rdb.Close()
		return nil, err
	}
	return c, nil
}

// Ping 检查 Redis 是否可用。
func (c *Client) Ping(ctx context.Context) error {
	if err := c.rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("ping redis: %w", err)
	}
	return nil
}

// Close 关闭连接。
func (c *Client) Close(context.Context) error {
	if err := c.rdb.Close(); err != nil {
		return fmt.Errorf("close redis: %w", err)
	}
	return nil
}

// Key 返回带前缀的键名。
func (c *Client) Key(name string) string { return c.prefix + ":" + name }
