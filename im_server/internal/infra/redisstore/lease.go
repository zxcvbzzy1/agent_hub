package redisstore

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	leaseTTL   = 15 * time.Second
	leaseRenew = 5 * time.Second
)

var (
	renewScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then return redis.call('PEXPIRE', KEYS[1], ARGV[2]) end
return 0`)
	releaseScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then return redis.call('DEL', KEYS[1]) end
return 0`)
)

// Leases 保证同一项工作同时只有一个进程在做。
type Leases struct{ client *Client }

// NewLeases 创建租约。
func NewLeases(client *Client) *Leases { return &Leases{client: client} }

// Hold 拿到租约后执行 work，并定时续期。租约被别人占用时返回 false；续期失败时取消 work。
func (l *Leases) Hold(ctx context.Context, name string, work func(ctx context.Context) error) (bool, error) {
	key, owner := l.client.Key("lease:"+name), uuid.NewString()
	acquired, err := l.client.rdb.SetNX(ctx, key, owner, leaseTTL).Result()
	if err != nil {
		return false, fmt.Errorf("acquire lease: %w", err)
	}
	if !acquired {
		return false, nil
	}
	workCtx, cancel := context.WithCancel(ctx)
	renewed := make(chan struct{})
	go func() {
		defer close(renewed)
		defer cancel()
		l.renew(workCtx, key, owner)
	}()
	err = work(workCtx)
	cancel()
	<-renewed
	// 释放失败时租约会自己过期。
	_ = releaseScript.Run(context.WithoutCancel(ctx), l.client.rdb, []string{key}, owner).Err()
	return true, err
}

// renew 定时续期，租约丢失时返回。短暂的网络错误在过期之前会重试。
func (l *Leases) renew(ctx context.Context, key, owner string) {
	ticker := time.NewTicker(leaseRenew)
	defer ticker.Stop()
	deadline := time.Now().Add(leaseTTL)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		held, err := renewScript.Run(ctx, l.client.rdb, []string{key}, owner, leaseTTL.Milliseconds()).Int()
		if err == nil && held == 1 {
			deadline = time.Now().Add(leaseTTL)
			continue
		}
		if err == nil || time.Now().After(deadline.Add(-leaseRenew)) {
			return
		}
	}
}
