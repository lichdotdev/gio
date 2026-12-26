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

// scaledImage collects a 40x30 image clipped to its left 20 columns, drawn
// under t.
func scaledImage(t f32.Affine2D) *drawOps {
	d := &drawOps{pathCache: newOpCache()}
	o := new(op.Ops)
	defer op.Affine(t).Push(o).Pop()
	defer clip.Rect(image.Rect(0, 0, 20, 30)).Push(o).Pop()
	paint.NewImageOp(image.NewRGBA(image.Rect(0, 0, 40, 30))).Add(o)
	paint.PaintOp{}.Add(o)
	view := image.Pt(400, 400)
	d.reset(view)
	d.collect(o, view)
	return d
}

func TestARectangleScaledOntoWholePixelsNeedsNoPath(t *testing.T) {
	id := f32.AffineId()
	for name, c := range map[string]struct {
		t     f32.Affine2D
		paths bool
	}{
		"scaled by a whole number":        {id.Scale(f32.Point{}, f32.Pt(3, 3)).Offset(f32.Pt(7, 5)), false},
		"halved":                          {id.Scale(f32.Point{}, f32.Pt(.5, .5)), false},
		"scaled between pixels":           {id.Scale(f32.Point{}, f32.Pt(1.03, 1.03)), true},
		"scaled and moved by a half":      {id.Scale(f32.Point{}, f32.Pt(3, 3)).Offset(f32.Pt(.5, 0)), true},
		"mirrored":                        {id.Scale(f32.Point{}, f32.Pt(-1, 1)).Offset(f32.Pt(100, 0)), true},
		"turned a quarter":                {id.Rotate(f32.Point{}, 1.5707964).Offset(f32.Pt(100, 0)), true},
		"moved by whole pixels, no scale": {id.Offset(f32.Pt(9, 9)), false},
	} {
		d := scaledImage(c.t)
		if got := len(d.pathOps) > 0; got != c.paths {
			t.Errorf("%s: stencils a path: %v, want %v", name, got, c.paths)
		}
		if len(d.imageOps) != 1 {
			t.Fatalf("%s: %d draws, want 1", name, len(d.imageOps))
		}
	}
	d := scaledImage(id.Scale(f32.Point{}, f32.Pt(3, 3)).Offset(f32.Pt(7, 5)))
	if got, want := d.imageOps[0].clip, image.Rect(7, 5, 67, 95); got != want {
		t.Errorf("the scaled clip is %v, want %v", got, want)
	}
}
