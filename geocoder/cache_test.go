package geocoder

import (
	"strconv"
	"testing"
)

func TestBoundedCache(t *testing.T) {
	var c resultCache
	for i := 0; i <= cacheCapacity; i++ {
		key := cacheKey{strconv.Itoa(i), "en", 1}
		c.put(key, []Node{{DocumentID: int64(i)}}, 100)
		c.put(key, []Node{{DocumentID: int64(i)}}, 100)
	}
	if len(c.entries) != cacheCapacity {
		t.Fatal("cache exceeded capacity")
	}
	if _, ok := c.get(cacheKey{"0", "en", 1}); ok {
		t.Fatal("oldest entry retained")
	}
	entry, ok := c.get(cacheKey{strconv.Itoa(cacheCapacity), "en", 1})
	if !ok || len(entry.hits) != 1 || entry.found != 100 {
		t.Fatal("wrong cached page")
	}
}
