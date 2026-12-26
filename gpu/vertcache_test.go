// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import (
	"image"
	"runtime"
	"testing"
	"weak"

	"gioui.org/f32"
	"gioui.org/gpu/internal/driver"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// bufferDevice is a device that only makes buffers.
type bufferDevice struct{ driver.Device }

type nullBuffer struct{ driver.Buffer }

func (nullBuffer) Release() {}

func (bufferDevice) NewImmutableBuffer(driver.BufferBinding, []byte) (driver.Buffer, error) {
	return nullBuffer{}, nil
}

// framePaths collects and builds a frame of n paths, none of them in an
// earlier frame of another seed.
func framePaths(d *drawOps, n, seed int) {
	var o op.Ops
	for i := range n {
		var p clip.Path
		p.Begin(&o)
		p.MoveTo(f32.Pt(float32(i), float32(seed)))
		p.LineTo(f32.Pt(float32(i+20), 30))
		p.LineTo(f32.Pt(float32(i), 50))
		p.Close()
		stack := clip.Outline{Path: p.End()}.Op().Push(&o)
		paint.PaintOp{}.Add(&o)
		stack.Pop()
	}
	view := image.Pt(1000, 1000)
	d.reset(view)
	d.collect(&o, view)
	d.buildPaths(bufferDevice{})
	d.pathCache.frame()
}

// A frame that outgrows the vertex cache moves it to a larger array, and the
// array left behind is garbage once the frames after it are drawn.
func TestVertCacheLetsGoOfTheArrayItOutgrew(t *testing.T) {
	d := &drawOps{pathCache: newOpCache()}
	framePaths(d, 100, 1)
	outgrown := weak.Make(&d.vertCache[0])
	framePaths(d, 5000, 2)
	if outgrown.Value() == &d.vertCache[0] {
		t.Fatal("the larger frame fits the first array: the test outgrows nothing")
	}
	framePaths(d, 1, 3)
	runtime.GC()
	if outgrown.Value() != nil {
		t.Error("the outgrown array is still reachable two frames later")
	}
	runtime.KeepAlive(d)
}

func TestVertCacheShrinksAfterAPeak(t *testing.T) {
	d := &drawOps{pathCache: newOpCache()}
	framePaths(d, 20000, 0)
	peak := cap(d.vertCache)
	if peak <= vertCacheKeep {
		t.Fatalf("the peak holds %d bytes, want over the %d always kept", peak, vertCacheKeep)
	}
	for i := range vertCacheIdle - 1 {
		framePaths(d, 1, i+1)
	}
	if got := cap(d.vertCache); got != peak {
		t.Errorf("the cache went from %d to %d bytes before %d small frames: the next peak grows it again", peak, got, vertCacheIdle)
	}
	framePaths(d, 1, -1)
	framePaths(d, 1, -2)
	if got := cap(d.vertCache); got > vertCacheKeep {
		t.Errorf("after %d small frames the cache holds %d bytes, want at most %d", vertCacheIdle, got, vertCacheKeep)
	}
}

func TestVertCacheKeepsItsSizeUnderSteadyUse(t *testing.T) {
	d := &drawOps{pathCache: newOpCache()}
	framePaths(d, 20000, 0)
	first := &d.vertCache[0]
	for i := range 2 * vertCacheIdle {
		n := 1
		if i%(vertCacheIdle/2) == 0 {
			n = 20000
		}
		framePaths(d, n, i+1)
	}
	if &d.vertCache[0] != first {
		t.Error("a cache filled every few frames was allocated again")
	}
}

// BenchmarkFramesAfterAPeak builds small frames after one of 60,000 paths,
// and reports the heap still live at the end.
func BenchmarkFramesAfterAPeak(b *testing.B) {
	d := &drawOps{pathCache: newOpCache()}
	framePaths(d, 60000, 1)
	b.ReportAllocs()
	for b.Loop() {
		framePaths(d, 1000, 2)
	}
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	b.ReportMetric(float64(m.HeapAlloc)/(1<<20), "live-MB")
	runtime.KeepAlive(d)
}
