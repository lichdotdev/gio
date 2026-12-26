// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import (
	"image"
	"testing"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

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

// BenchmarkPathsThatCameBack collects frames of 200 still strokes that left
// the screen once, with 800 others that never returned, and came back.
func BenchmarkPathsThatCameBack(b *testing.B) {
	d := &drawOps{pathCache: newOpCache()}
	var o op.Ops
	frame := func(n int) {
		o.Reset()
		for i := range n {
			var p clip.Path
			p.Begin(&o)
			p.MoveTo(f32.Pt(float32(i), 0))
			p.QuadTo(f32.Pt(float32(i+10), 20), f32.Pt(float32(i+20), 0))
			p.Close()
			stack := clip.Stroke{Path: p.End(), Width: 2}.Op().Push(&o)
			paint.PaintOp{}.Add(&o)
			stack.Pop()
		}
		view := image.Pt(1200, 800)
		d.reset(view)
		d.collect(&o, view)
		d.pathCache.frame()
	}
	frame(1000)
	frame(0)
	frame(200)
	b.ReportAllocs()
	for b.Loop() {
		frame(200)
	}
}
