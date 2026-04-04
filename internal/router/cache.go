package router

import (
	"container/list"
	"crypto/md5"
	"fmt"
	"sync"
	"time"
)

// CacheEntry 缓存条目
type CacheEntry struct {
	Key        string
	Result     *FastAnalysisResult
	Expiration time.Time
}

// FastAnalysisCache Fast 模型分析结果缓存
type FastAnalysisCache struct {
	mu         sync.RWMutex
	items      map[string]*list.Element
	order      *list.List
	maxSize    int
	ttl        time.Duration
	hitCount   uint64
	missCount  uint64
}

// NewFastAnalysisCache 创建新的缓存
//
// 参数:
//   - maxSize: 最大缓存条目数
//   - ttl: 缓存过期时间
func NewFastAnalysisCache(maxSize int, ttl time.Duration) *FastAnalysisCache {
	if maxSize <= 0 {
		maxSize = 1000
	}
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}

	return &FastAnalysisCache{
		items:   make(map[string]*list.Element),
		order:   list.New(),
		maxSize: maxSize,
		ttl:     ttl,
	}
}

// Get 获取缓存结果
func (c *FastAnalysisCache) Get(messagesHash string) (*FastAnalysisResult, bool) {
	c.mu.RLock()
	elem, ok := c.items[messagesHash]
	c.mu.RUnlock()

	if !ok {
		c.incrementMiss()
		return nil, false
	}

	entry := elem.Value.(*CacheEntry)

	// 检查是否过期
	if time.Now().After(entry.Expiration) {
		c.mu.Lock()
		c.removeElement(elem)
		c.mu.Unlock()
		c.incrementMiss()
		return nil, false
	}

	// 移动到队首（最近使用）
	c.mu.Lock()
	c.order.MoveToFront(elem)
	c.mu.Unlock()

	c.incrementHit()
	return entry.Result, true
}

// Set 设置缓存结果
func (c *FastAnalysisCache) Set(messagesHash string, result *FastAnalysisResult) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// 如果已存在，更新值并移动到队首
	if elem, ok := c.items[messagesHash]; ok {
		entry := elem.Value.(*CacheEntry)
		entry.Result = result
		entry.Expiration = time.Now().Add(c.ttl)
		c.order.MoveToFront(elem)
		return
	}

	// 如果达到最大容量，淘汰最久未使用的
	if c.order.Len() >= c.maxSize {
		c.evictLRU()
	}

	// 添加新条目
	entry := &CacheEntry{
		Key:        messagesHash,
		Result:     result,
		Expiration: time.Now().Add(c.ttl),
	}
	elem := c.order.PushFront(entry)
	c.items[messagesHash] = elem
}

// evictLRU 淘汰最久未使用的条目
func (c *FastAnalysisCache) evictLRU() {
	elem := c.order.Back()
	if elem != nil {
		c.removeElement(elem)
	}
}

// removeElement 从缓存中移除指定元素
func (c *FastAnalysisCache) removeElement(elem *list.Element) {
	entry := elem.Value.(*CacheEntry)
	delete(c.items, entry.Key)
	c.order.Remove(elem)
}

// incrementHit 增加命中计数
func (c *FastAnalysisCache) incrementHit() {
	c.mu.Lock()
	c.hitCount++
	c.mu.Unlock()
}

// incrementMiss 增加未命中计数
func (c *FastAnalysisCache) incrementMiss() {
	c.mu.Lock()
	c.missCount++
	c.mu.Unlock()
}

// Stats 获取缓存统计
func (c *FastAnalysisCache) Stats() (hits, misses uint64, size int) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.hitCount, c.missCount, c.order.Len()
}

// Clear 清空缓存
func (c *FastAnalysisCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.items = make(map[string]*list.Element)
	c.order = list.New()
	c.hitCount = 0
	c.missCount = 0
}

// HashMessages 计算消息列表的哈希值（用于缓存键）
// 使用用户问题和历史轮数作为哈希基础
func HashMessages(userContent string, historyTurns int) string {
	data := fmt.Sprintf("%s|%d", userContent, historyTurns)
	return fmt.Sprintf("%x", md5.Sum([]byte(data)))
}
