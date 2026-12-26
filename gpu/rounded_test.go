// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import (
	"image"
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

var testInk = color.NRGBA{R: 200, G: 40, B: 90, A: 255}

func collectOps(draw func(o *op.Ops)) *drawOps {
	d := &drawOps{pathCache: newOpCache()}
	o := new(op.Ops)
	draw(o)
	view := image.Pt(1000, 1000)
	d.reset(view)
	d.collect(o, view)
	for _, img := range d.imageOps {
		expandPathOp(img.path, img.clip)
	}
	return d
}

// stencilled is how many pixels of the atlas d's paths take.
func (d *drawOps) stencilled() int {
	n := 0
	for _, p := range d.pathOps {
		n += p.clip.Dx() * p.clip.Dy()
	}
	return n
}

func TestARoundedClipStencilsOnlyItsCorners(t *testing.T) {
	r := image.Rect(10, 20, 910, 820)
	for name, rr := range map[string]clip.RRect{
		"every corner": clip.UniformRRect(r, 12),
		"one corner":   {Rect: r, SE: 12},
		"three radii":  {Rect: r, NW: 12, NE: 4, SW: 7},
	} {
		d := collectOps(func(o *op.Ops) { paint.FillShape(o, testInk, rr.Op(o)) })
		if got, most := d.stencilled(), 4*12*12; got == 0 || got > most {
			t.Errorf("%s: %d pixels stencilled, want at most %d", name, got, most)
		}
		covered := map[image.Point]int{}
		for _, img := range d.imageOps {
			for y := img.clip.Min.Y; y < img.clip.Max.Y; y++ {
				for x := img.clip.Min.X; x < img.clip.Max.X; x++ {
					covered[image.Pt(x, y)]++
				}
			}
		}
		if len(covered) != r.Dx()*r.Dy() {
			t.Errorf("%s: the parts cover %d pixels, want %d", name, len(covered), r.Dx()*r.Dy())
		}
		for p, n := range covered {
			if n != 1 || !p.In(r) {
				t.Fatalf("%s: %v is drawn %d times", name, p, n)
			}
		}
	}
}

func TestADrawInsideARoundedClipNeedsNoPath(t *testing.T) {
	inside := collectOps(func(o *op.Ops) {
		defer clip.UniformRRect(image.Rect(0, 0, 900, 900), 12).Push(o).Pop()
		paint.FillShape(o, testInk, clip.Rect(image.Rect(0, 12, 40, 60)).Op())
	})
	if n := len(inside.imageOps); n != 1 || inside.imageOps[0].path != nil {
		t.Errorf("a draw clear of the corners is %d draws, the first under %v", n, inside.imageOps[0].path)
	}
	nested := collectOps(func(o *op.Ops) {
		defer clip.UniformRRect(image.Rect(0, 0, 900, 900), 12).Push(o).Pop()
		defer clip.UniformRRect(image.Rect(100, 100, 140, 140), 8).Push(o).Pop()
		paint.Fill(o, testInk)
	})
	if n := len(nested.imageOps); n != 1 || nested.imageOps[0].path == nil || nested.imageOps[0].path.parent != nil {
		t.Errorf("a small rounded clip inside is %d draws, want 1 under its own path alone", n)
	}
	corner := collectOps(func(o *op.Ops) {
		defer clip.UniformRRect(image.Rect(0, 0, 900, 900), 12).Push(o).Pop()
		paint.FillShape(o, testInk, clip.Rect(image.Rect(0, 0, 40, 60)).Op())
	})
	if n := len(corner.imageOps); n != 1 || corner.imageOps[0].path == nil {
		t.Errorf("a small draw over a corner is %d draws, want 1 under the clip's path", n)
	}
}

// Paths that cover some pixel in part away from a corner keep their stencil
// over all of it.
func TestOnlyARoundedRectangleOnPixelsIsSplit(t *testing.T) {
	r := image.Rect(100, 100, 900, 900)
	rr := clip.UniformRRect(r, 12)
	id := f32.AffineId()
	for name, draw := range map[string]func(o *op.Ops){
		"between pixels": func(o *op.Ops) {
			defer op.Affine(id.Offset(f32.Pt(.5, 0))).Push(o).Pop()
			paint.FillShape(o, testInk, rr.Op(o))
		},
		"turned": func(o *op.Ops) {
			defer op.Affine(id.Rotate(f32.Pt(500, 500), .1)).Push(o).Pop()
			paint.FillShape(o, testInk, rr.Op(o))
		},
		"stretched": func(o *op.Ops) {
			defer op.Affine(id.Scale(f32.Point{}, f32.Pt(.5, 1))).Push(o).Pop()
			paint.FillShape(o, testInk, rr.Op(o))
		},
		"stroked": func(o *op.Ops) {
			paint.FillShape(o, testInk, clip.Stroke{Path: rr.Path(o), Width: 2}.Op())
		},
		"an ellipse": func(o *op.Ops) {
			paint.FillShape(o, testInk, clip.Ellipse(r).Op(o))
		},
		"a dent for a corner": func(o *op.Ops) {
			var p clip.Path
			p.Begin(o)
			p.MoveTo(f32.Pt(112, 100))
			p.LineTo(f32.Pt(888, 100))
			p.CubeTo(f32.Pt(800, 200), f32.Pt(800, 200), f32.Pt(900, 112))
			p.LineTo(f32.Pt(900, 900))
			p.LineTo(f32.Pt(100, 900))
			p.LineTo(f32.Pt(100, 100))
			p.Close()
			paint.FillShape(o, testInk, clip.Outline{Path: p.End()}.Op())
		},
		"a second contour": func(o *op.Ops) {
			var p clip.Path
			p.Begin(o)
			for _, q := range []f32.Point{f32.Pt(100, 100), f32.Pt(300, 300)} {
				p.MoveTo(q)
				p.LineTo(q.Add(f32.Pt(500, 0)))
				p.LineTo(q.Add(f32.Pt(500, 500)))
				p.LineTo(q.Add(f32.Pt(0, 500)))
				p.Close()
			}
			paint.FillShape(o, testInk, clip.Outline{Path: p.End()}.Op())
		},
	} {
		d := collectOps(draw)
		if n := len(d.imageOps); n != 1 || d.imageOps[0].path == nil {
			t.Errorf("%s: %d draws, want one under its path", name, n)
		}
	}
}
