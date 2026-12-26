// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import "testing"

// A path that leaves the screen and comes back takes another slot than its
// first, and the first, free but still carrying the path's key, dropped the
// new entry from the index at the end of every frame.
func TestOpCacheKeepsAKeyThatCameBack(t *testing.T) {
	c := newOpCache()
	k, other := opKey{hash: 1}, opKey{hash: 2}
	c.put(k, opCacheValue{})
	c.put(other, opCacheValue{})
	c.frame()
	c.frame()
	if _, ok := c.get(k); ok {
		t.Fatal("a key no frame used is still cached")
	}
	c.put(k, opCacheValue{})
	for range 3 {
		c.frame()
		if _, ok := c.get(k); !ok {
			t.Fatal("a key every frame uses is gone from the cache")
		}
	}
}

func TestOpCacheReusesFreeSlots(t *testing.T) {
	c := newOpCache()
	for i := range 100 {
		c.put(opKey{hash: uint64(i + 1)}, opCacheValue{})
		c.frame()
	}
	if n := len(c.cache); n > 2 {
		t.Errorf("one live key at a time took %d slots, want 2: this frame's and the last one's", n)
	}
}
