// SPDX-License-Identifier: Unlicense OR MIT

package app

import (
	"image"
	"testing"

	"gioui.org/gpu"
	"gioui.org/op"
)

// outOfDateContext is a surface whose size the window system has not caught
// up with yet, as XWayland's lags a ConfigureNotify.
type outOfDateContext struct{ refreshes int }

func (c *outOfDateContext) API() gpu.API                            { return nil }
func (c *outOfDateContext) RenderTarget() (gpu.RenderTarget, error) { return nil, nil }
func (c *outOfDateContext) Present() error                          { return nil }
func (c *outOfDateContext) Refresh(image.Point) error               { c.refreshes++; return errOutOfDate }
func (c *outOfDateContext) Release()                                {}
func (c *outOfDateContext) Lock() error                             { return nil }
func (c *outOfDateContext) Unlock()                                 {}

func TestOutOfDateRefreshRetries(t *testing.T) {
	ctx := new(outOfDateContext)
	w := &Window{ctx: ctx}
	if err := w.validateAndProcess(image.Pt(800, 600), true, new(op.Ops), nil); err != nil {
		t.Fatal(err)
	}
	if !w.hasNextFrame {
		t.Fatal("a refresh the surface was not ready for asked for no next frame; the window stays unpainted")
	}
	if err := w.validateAndProcess(image.Pt(800, 600), false, new(op.Ops), nil); err != nil {
		t.Fatal(err)
	}
	if ctx.refreshes != 2 {
		t.Fatalf("refreshes = %d, want 2: the next frame must refresh the surface again", ctx.refreshes)
	}
}

// sizedContext is a surface with a framebuffer of its own size, as a Vulkan
// swapchain has.
type sizedContext struct {
	outOfDateContext
	size image.Point
}

func (c *sizedContext) Refresh(size image.Point) error { c.refreshes++; c.size = size; return nil }

func TestFrameOfANewSizeRefreshesTheSurface(t *testing.T) {
	ctx := new(sizedContext)
	w := &Window{ctx: ctx, nocontext: true}
	for i, f := range []struct {
		size      image.Point
		sync      bool
		refreshes int
	}{
		{image.Pt(800, 600), true, 1},
		{image.Pt(800, 600), false, 1},
		{image.Pt(900, 600), false, 2},
		{image.Pt(900, 600), false, 2},
		{image.Pt(800, 600), false, 3},
	} {
		if err := w.validateAndProcess(f.size, f.sync, new(op.Ops), nil); err != nil {
			t.Fatal(err)
		}
		if ctx.size != f.size {
			t.Fatalf("frame %d of %v drawn on a surface of %v", i, f.size, ctx.size)
		}
		if ctx.refreshes != f.refreshes {
			t.Fatalf("frame %d: refreshes = %d, want %d", i, ctx.refreshes, f.refreshes)
		}
	}
}
