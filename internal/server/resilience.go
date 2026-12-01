package server

import (
	"container/list"
	"crypto/sha256"
	"github.com/TomiCaratti13/dds-pdf-extract/internal/pdf"
	"sync"
	"time"
)

type cacheEntry struct {
	key       [32]byte
	value     pdf.Result
	expiresAt time.Time
}

// ResultCache implementa un caché LRU en memoria con TTL indexado por SHA-256 del PDF.
type ResultCache struct {
	mu       sync.Mutex
	capacity int
	ttl      time.Duration
	items    map[[32]byte]*list.Element
	order    *list.List
}

func NewResultCache(capacity int, ttl time.Duration) *ResultCache {
	if capacity <= 0 || ttl <= 0 {
		return nil
	}
	return &ResultCache{
		capacity: capacity,
		ttl:      ttl,
		items:    make(map[[32]byte]*list.Element, capacity),
		order:    list.New(),
	}
}

func (c *ResultCache) Get(data []byte) (pdf.Result, bool) {
	if c == nil {
		return pdf.Result{}, false
	}
	key := sha256.Sum256(data)
	c.mu.Lock()
	defer c.mu.Unlock()
	elem, ok := c.items[key]
	if !ok {
		return pdf.Result{}, false
	}
	entry := elem.Value.(*cacheEntry)
	if time.Now().After(entry.expiresAt) {
		c.order.Remove(elem)
		delete(c.items, key)
		return pdf.Result{}, false
	}
	c.order.MoveToFront(elem)
	return entry.value, true
}

func (c *ResultCache) Put(data []byte, res pdf.Result) {
	if c == nil {
		return
	}
	key := sha256.Sum256(data)
	c.mu.Lock()
	defer c.mu.Unlock()
	if elem, ok := c.items[key]; ok {
		c.order.MoveToFront(elem)
		elem.Value.(*cacheEntry).value = res
		elem.Value.(*cacheEntry).expiresAt = time.Now().Add(c.ttl)
		return
	}
	if c.order.Len() >= c.capacity {
		oldest := c.order.Back()
		if oldest != nil {
			c.order.Remove(oldest)
			delete(c.items, oldest.Value.(*cacheEntry).key)
		}
	}
	elem := c.order.PushFront(&cacheEntry{
		key:       key,
		value:     res,
		expiresAt: time.Now().Add(c.ttl),
	})
	c.items[key] = elem
}

// TokenBucket implementa Rate Limiting en memoria (algoritmo Token Bucket).
type TokenBucket struct {
	mu         sync.Mutex
	rate       float64
	burst      float64
	tokens     float64
	lastRefill time.Time
}

func NewTokenBucket(rateRPS float64, burst int) *TokenBucket {
	if rateRPS <= 0 || burst <= 0 {
		return nil
	}
	return &TokenBucket{
		rate:       rateRPS,
		burst:      float64(burst),
		tokens:     float64(burst),
		lastRefill: time.Now(),
	}
}

func (tb *TokenBucket) Allow() bool {
	if tb == nil {
		return true
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	now := time.Now()
	elapsed := now.Sub(tb.lastRefill).Seconds()
	tb.tokens += elapsed * tb.rate
	if tb.tokens > tb.burst {
		tb.tokens = tb.burst
	}
	tb.lastRefill = now
	if tb.tokens < 1.0 {
		return false
	}
	tb.tokens -= 1.0
	return true
}
