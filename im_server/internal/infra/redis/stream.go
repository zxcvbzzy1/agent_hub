package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"agenthub/internal/infra/interfaces"
)

const (
	streamLength = 2000
	streamTTL    = 24 * time.Hour
	readBlock    = 5 * time.Second
	readBatch    = 100
	fieldName    = "name"
	fieldBody    = "body"
)

// appendScript 写入事件，并让事件流和它的代次一起过期。
var appendScript = redis.NewScript(`
redis.call('SET', KEYS[2], ARGV[1], 'NX')
redis.call('XADD', KEYS[1], 'MAXLEN', '~', ARGV[2], '*', 'name', ARGV[4], 'body', ARGV[5])
redis.call('EXPIRE', KEYS[1], ARGV[3])
redis.call('EXPIRE', KEYS[2], ARGV[3])
return 1`)

// Stream 用 Redis Stream 推送会话的事件，每个会话一条。
// 游标是「代次/编号」，事件流被清空后代次改变，旧游标随之失效。
type Stream struct{ client *Client }

// NewStream 创建事件流。
func NewStream(client *Client) *Stream { return &Stream{client: client} }

func (s *Stream) keys(conversationID string) (stream, generation string) {
	stream = s.client.Key("events:" + conversationID)
	return stream, stream + ":generation"
}

// Append 写入一条事件。
func (s *Stream) Append(ctx context.Context, conversationID, name string, body json.RawMessage) error {
	stream, generation := s.keys(conversationID)
	err := appendScript.Run(ctx, s.client.rdb, []string{stream, generation},
		uuid.NewString(), streamLength, int(streamTTL.Seconds()), name, string(body)).Err()
	if err != nil {
		return fmt.Errorf("append stream: %w", err)
	}
	return nil
}

// Resume 检查游标。游标仍然有效时从那里继续，否则返回当前末尾。
func (s *Stream) Resume(ctx context.Context, conversationID, cursor string) (string, bool, error) {
	stream, generationKey := s.keys(conversationID)
	generation, err := s.client.rdb.Get(ctx, generationKey).Result()
	if errors.Is(err, redis.Nil) {
		return "/0", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read stream generation: %w", err)
	}
	if saved, id, ok := strings.Cut(cursor, "/"); ok && saved == generation && id != "" {
		// 游标指向的事件已经被裁剪时，中间可能有遗漏，需要重新加载。
		found, err := s.client.rdb.XRangeN(ctx, stream, id, id, 1).Result()
		if err == nil && len(found) == 1 {
			return cursor, true, nil
		}
		if err != nil && !isBadID(err) {
			return "", false, fmt.Errorf("check stream cursor: %w", err)
		}
	}
	last, err := s.client.rdb.XRevRangeN(ctx, stream, "+", "-", 1).Result()
	if err != nil {
		return "", false, fmt.Errorf("read stream tail: %w", err)
	}
	if len(last) == 0 {
		return generation + "/0", false, nil
	}
	return generation + "/" + last[0].ID, false, nil
}

func isBadID(err error) bool { return strings.Contains(err.Error(), "Invalid stream ID") }

// Read 从指定位置持续返回新事件，直到 ctx 取消。事件流被清空后先返回 Reset。
func (s *Stream) Read(ctx context.Context, conversationID, position string) iter.Seq2[interfaces.EventFrame, error] {
	return func(yield func(interfaces.EventFrame, error) bool) {
		stream, generationKey := s.keys(conversationID)
		generation, last, _ := strings.Cut(position, "/")
		for ctx.Err() == nil {
			result, err := s.client.rdb.XRead(ctx, &redis.XReadArgs{
				Streams: []string{stream, last}, Count: readBatch, Block: readBlock}).Result()
			if err != nil && !errors.Is(err, redis.Nil) {
				if ctx.Err() == nil {
					yield(interfaces.EventFrame{}, fmt.Errorf("read stream: %w", err))
				}
				return
			}
			current, err := s.client.rdb.Get(ctx, generationKey).Result()
			if err != nil && !errors.Is(err, redis.Nil) {
				yield(interfaces.EventFrame{}, fmt.Errorf("read stream generation: %w", err))
				return
			}
			if generation != "" && current != generation {
				// 重新连接会拿到完整历史，这里只需要结束。
				yield(interfaces.EventFrame{Kind: interfaces.FrameReset}, nil)
				return
			}
			generation = current
			for _, item := range flatten(result) {
				if !yield(frame(generation, item), nil) {
					return
				}
				last = item.ID
			}
		}
	}
}

func flatten(result []redis.XStream) []redis.XMessage {
	if len(result) == 0 {
		return nil
	}
	return result[0].Messages
}

func frame(generation string, item redis.XMessage) interfaces.EventFrame {
	name, _ := item.Values[fieldName].(string)
	body, _ := item.Values[fieldBody].(string)
	return interfaces.EventFrame{Kind: interfaces.FrameEvent, Cursor: generation + "/" + item.ID, Name: name, Body: json.RawMessage(body)}
}

// Reset 清空事件流，正在订阅的页面会重新加载。
func (s *Stream) Reset(ctx context.Context, conversationID string) error {
	stream, generation := s.keys(conversationID)
	if err := s.client.rdb.Del(ctx, stream, generation).Err(); err != nil {
		return fmt.Errorf("reset stream: %w", err)
	}
	return nil
}
