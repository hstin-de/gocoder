package geocoder

import (
	"strings"
	"sync"
)

// Bound retained memory even for very broad prefixes. Only small pages of
// document IDs and scores are cached. Names are decoded for the requested page.
const cacheCapacity = 4096

type cacheKey struct {
	query, lang string
	limit       int
}

type cachedHit struct {
	doc  int64
	rank int
}

type cacheEntry struct {
	hits  []cachedHit
	found int
}

type resultCache struct {
	sync.RWMutex
	entries map[cacheKey]cacheEntry
	order   []cacheKey
	next    int
}

func (c *resultCache) get(k cacheKey) (cacheEntry, bool) {
	c.RLock()
	defer c.RUnlock()
	v, ok := c.entries[k]
	return v, ok
}

func (c *resultCache) put(k cacheKey, nodes []Node, found int) {
	v := cacheEntry{hits: make([]cachedHit, len(nodes)), found: found}
	for i, n := range nodes {
		v.hits[i] = cachedHit{n.DocumentID, n.Rank}
	}
	c.Lock()
	defer c.Unlock()
	if c.entries == nil {
		c.entries = make(map[cacheKey]cacheEntry)
	}
	if _, ok := c.entries[k]; ok {
		return
	}
	// Fiber may reuse request storage immediately after the handler returns.
	k.query = strings.Clone(k.query)
	k.lang = strings.Clone(k.lang)
	if len(c.order) < cacheCapacity {
		c.order = append(c.order, k)
	} else {
		delete(c.entries, c.order[c.next])
		c.order[c.next] = k
		c.next = (c.next + 1) % cacheCapacity
	}
	c.entries[k] = v
}
