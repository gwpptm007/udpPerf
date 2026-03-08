package main

import (
	"sync"
	"time"
)

// TokenBucketSmooth 令牌桶(平滑版), 参考 ethr
type TokenBucketSmooth struct {
	mu       sync.Mutex
	rate     float64 // 字节每秒
	capacity float64 // 桶最大令牌
	tokens   float64 // 当前令牌数
	lastTime time.Time
}

// NewTokenBucketSmooth
// rate: 字节/秒
// capacity: 最大令牌(可设为 rate / 2 或 packetSize*threads*someFactor)
func NewTokenBucketSmooth(rate float64, capacity float64) *TokenBucketSmooth {
	if rate <= 0 {
		return nil
	}
	tb := &TokenBucketSmooth{
		rate:     rate,
		capacity: capacity,
		tokens:   capacity,
		lastTime: time.Now(),
	}
	return tb
}

// WaitToSend: 等待令牌足够发送 numBytes.
// 若不足，则平滑地sleep一段微秒级时间
func (tb *TokenBucketSmooth) WaitToSend(numBytes int) {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(tb.lastTime).Seconds()
	tb.lastTime = now

	// refill
	tb.tokens += tb.rate * elapsed
	if tb.tokens > tb.capacity {
		tb.tokens = tb.capacity
	}

	needed := float64(numBytes)
	if tb.tokens >= needed {
		tb.tokens -= needed
		return
	} else {
		short := needed - tb.tokens
		tb.tokens = 0
		// 需要等待的时间(秒)
		waitSec := short / tb.rate
		if waitSec < 0.000_001 {
			// 避免0
			waitSec = 0.000_001
		}
		tb.mu.Unlock()
		time.Sleep(time.Duration(waitSec * float64(time.Second)))
		tb.mu.Lock()
		// 更新 lastTime
		tb.lastTime = time.Now()
		// 此时令牌被消耗(视为send成功), tokens=0
	}
}
