// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

func layersOf(draw func(o *op.Ops)) *drawOps {
	d := &drawOps{pathCache: newOpCache()}
	o := new(op.Ops)
	draw(o)
	view := image.Pt(1000, 1000)
	d.reset(view)
	d.collect(o, view)
	return d
}

func fillRect(o *op.Ops, r image.Rectangle) {
	paint.FillShape(o, color.NRGBA{R: 200, G: 40, B: 90, A: 255}, clip.Rect(r).Op())
}

func TestALayerOfDrawsApartNeedsNoTexture(t *testing.T) {
	d := layersOf(func(o *op.Ops) {
		defer paint.PushOpacity(o, .5).Pop()
		fillRect(o, image.Rect(0, 0, 100, 100))
		func() {
			defer paint.PushOpacity(o, .25).Pop()
			fillRect(o, image.Rect(100, 0, 200, 100))
		}()
	})
	if len(d.layers) != 0 {
		t.Fatalf("%d layers are left, want none", len(d.layers))
	}
	for i, want := range []float32{.5, .125} {
		if m := d.imageOps[i].material; m.opacity != want || m.opaque {
			t.Errorf("draw %d has opacity %v, opaque %v, want %v and not", i, m.opacity, m.opaque, want)
		}
	}
}

func TestALayerOfDrawsThatMeetIsKept(t *testing.T) {
	d := layersOf(func(o *op.Ops) {
		defer paint.PushOpacity(o, .5).Pop()
		fillRect(o, image.Rect(0, 0, 100, 100))
		fillRect(o, image.Rect(99, 99, 200, 200))
	})
	if len(d.layers) != 1 || d.layers[0].opEnd != 2 || d.imageOps[0].material.opacity != 1 {
		t.Fatalf("draws that share a pixel were folded: layers %+v", d.layers)
	}
}

// A fade over a fade that has to be kept covers it still.
func TestADrawUnderAPathKeepsALayerOfItsSize(t *testing.T) {
	circle := image.Rect(300, 300, 340, 340)
	d := layersOf(func(o *op.Ops) {
		defer paint.PushOpacity(o, .5).Pop()
		func() {
			defer paint.PushOpacity(o, .25).Pop()
			fillRect(o, image.Rect(0, 0, 100, 100))
			paint.FillShape(o, color.NRGBA{A: 255}, clip.Ellipse(circle).Op(o))
		}()
	})
	if len(d.layers) != 2 {
		t.Fatalf("%d layers, want the outer one and the circle's", len(d.layers))
	}
	outer, own := d.layers[0], d.layers[1]
	if want := image.Rect(0, 0, 340, 340); outer.clip != want || outer.opStart != 0 || outer.opEnd != 2 {
		t.Errorf("the outer layer is %+v, want it over %v", outer, want)
	}
	if own.clip != circle || own.opStart != 1 || own.opEnd != 2 || own.parent != 0 || own.opacity != .25 {
		t.Errorf("the circle's layer is %+v, want it over %v alone", own, circle)
	}
	if m := d.imageOps[0].material; m.opacity != .25 {
		t.Errorf("the rectangle has opacity %v, want .25", m.opacity)
	}
}
