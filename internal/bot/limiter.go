package bot

import (
	"context"
	"sync"
)

// limiter 是可动态调整上限的并发限流器。
// 排队者按先来先得获得名额，避免直接丢弃任务；等待超时由调用方决定。
type limiter struct {
	mu      sync.Mutex
	limit   int
	active  int
	waiters []chan struct{}
}

func newLimiter(limit int) *limiter {
	if limit <= 0 {
		limit = 1
	}
	return &limiter{limit: limit}
}

// SetLimit 调整并发上限；调大时立即唤醒排队者。
func (l *limiter) SetLimit(limit int) {
	if limit <= 0 {
		limit = 1
	}
	l.mu.Lock()
	l.limit = limit
	for l.active < l.limit && len(l.waiters) > 0 {
		ch := l.waiters[0]
		l.waiters = l.waiters[1:]
		l.active++
		close(ch)
	}
	l.mu.Unlock()
}

// Acquire 获取一个名额，ctx 结束仍未获得则返回 false。
func (l *limiter) Acquire(ctx context.Context) bool {
	l.mu.Lock()
	if l.active < l.limit {
		l.active++
		l.mu.Unlock()
		return true
	}
	ch := make(chan struct{})
	l.waiters = append(l.waiters, ch)
	l.mu.Unlock()

	select {
	case <-ch:
		return true
	case <-ctx.Done():
		l.mu.Lock()
		for i, w := range l.waiters {
			if w == ch {
				l.waiters = append(l.waiters[:i], l.waiters[i+1:]...)
				l.mu.Unlock()
				return false
			}
		}
		l.mu.Unlock()
		// 已在此刻被唤醒，名额已计入 active，需要让出。
		l.Release()
		return false
	}
}

// Release 释放名额，优先转交给排队者。
func (l *limiter) Release() {
	l.mu.Lock()
	if len(l.waiters) > 0 {
		ch := l.waiters[0]
		l.waiters = l.waiters[1:]
		close(ch)
	} else if l.active > 0 {
		l.active--
	}
	l.mu.Unlock()
}
