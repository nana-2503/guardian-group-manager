package bot

import (
	"context"
	"testing"
	"time"
)

func TestLimiterQueueAndTimeout(t *testing.T) {
	l := newLimiter(1)
	ctx := context.Background()
	if !l.Acquire(ctx) {
		t.Fatal("first acquire should succeed")
	}

	short, cancel := context.WithTimeout(ctx, 60*time.Millisecond)
	defer cancel()
	if l.Acquire(short) {
		t.Fatal("second acquire should time out")
	}

	l.Release()
	if !l.Acquire(ctx) {
		t.Fatal("acquire after release should succeed")
	}
	l.Release()
}

func TestLimiterHandsSlotToWaiter(t *testing.T) {
	l := newLimiter(1)
	ctx := context.Background()
	if !l.Acquire(ctx) {
		t.Fatal("first acquire should succeed")
	}

	got := make(chan bool, 1)
	go func() { got <- l.Acquire(ctx) }()
	time.Sleep(30 * time.Millisecond)
	l.Release()
	select {
	case ok := <-got:
		if !ok {
			t.Fatal("waiter should receive slot")
		}
	case <-time.After(time.Second):
		t.Fatal("waiter not woken")
	}
	l.Release()
}

func TestLimiterDynamicLimit(t *testing.T) {
	l := newLimiter(1)
	ctx := context.Background()
	if !l.Acquire(ctx) {
		t.Fatal("acquire")
	}
	l.SetLimit(3)
	if !l.Acquire(ctx) || !l.Acquire(ctx) {
		t.Fatal("raised limit should allow more slots")
	}
	// 用满 3 个名额后应排队超时。
	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if l.Acquire(short) {
		t.Fatal("limit should still apply")
	}
	l.Release()
	l.Release()
	l.Release()
}
