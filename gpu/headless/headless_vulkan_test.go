// SPDX-License-Identifier: Unlicense OR MIT

//go:build (linux || freebsd) && !novulkan

package headless

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/internal/vk"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// A window wider than 4096 pixels, the least a Vulkan device must support,
// draws a shape as wide as itself.
func TestVulkanWideClip(t *testing.T) {
	ctx, err := newVulkanContext()
	if err != nil {
		t.Skipf("Vulkan not supported: %v", err)
	}
	sz := image.Pt(5760, 200)
	if max := vk.MaxTextureSize(ctx.(*vkContext).physDev); max < sz.X {
		ctx.Release()
		t.Skipf("the device's textures stop at %d", max)
	}
	w, err := newWindow(ctx, sz.X, sz.Y)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Release()

	col := color.NRGBA{R: 0xff, A: 0xff}
	var ops op.Ops
	paint.FillShape(&ops, col, clip.Ellipse(image.Rectangle{Max: sz}).Op(&ops))
	if err := w.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: sz})
	if err := w.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	for _, x := range []int{100, sz.X / 2, sz.X - 100} {
		if got := img.RGBAAt(x, sz.Y/2); got != (color.RGBA{R: 0xff, A: 0xff}) {
			t.Errorf("at %d the shape is %v", x, got)
		}
	}
	if got := img.RGBAAt(2, 2); got.A != 0 {
		t.Errorf("the corner outside the shape is %v", got)
	}
}
