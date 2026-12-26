// SPDX-License-Identifier: Unlicense OR MIT

package gpu

import (
	"image"
	"math"

	"gioui.org/internal/f32"
	"gioui.org/internal/ops"
	"gioui.org/internal/scene"
)

// roundedMinArea is the least pixels a draw has for it to be split along the
// corners of a rounded clip: below it the stencil costs less than the up to
// six draws more.
const roundedMinArea = 128 * 128

// roundedRect is a filled path that is clip.RRect's, in the path's space.
// Its corners are squares of radius, its largest.
type roundedRect struct {
	rect   f32.Rectangle
	radius float32
}

// roundedTiles splits a rounded rectangle's pixels at the squares around its
// corners: only those need its stencil, the others it covers whole. The zero
// value is no rounded rectangle.
type roundedTiles struct {
	// inner is outer inset by the squares' size.
	outer, inner image.Rectangle
}

// roundedRectOf returns the rounded rectangle the commands of a filled path
// draw under t. It reports false for any other path, and for a t that turns,
// shears, mirrors or stretches it.
func roundedRectOf(path []byte, t f32.Affine2D) (roundedRect, bool) {
	sx, hx, ox, hy, sy, oy := t.Elems()
	if hx != 0 || hy != 0 || sx != sy || sx <= 0 {
		return roundedRect{}, false
	}
	// The sides come N, E, S and W, each followed by its corner's curve
	// unless that corner is square.
	var side [4][2]f32.Point
	var corner [4]bool
	for i := range side {
		cmd, ok := nextCommand(&path)
		if !ok || cmd.Op() != scene.OpLine {
			return roundedRect{}, false
		}
		side[i][0], side[i][1] = scene.DecodeLine(cmd)
		if len(path) == 0 || ops.DecodeCommand(path[4:]).Op() != scene.OpCubic {
			continue
		}
		cmd, _ = nextCommand(&path)
		from, ctrl0, ctrl1, to := scene.DecodeCubic(cmd)
		at := f32.Pt(to.X, from.Y)
		if i%2 == 1 {
			at = f32.Pt(from.X, to.Y)
		}
		if from != side[i][1] || !inBox(ctrl0, from, at) || !inBox(ctrl1, at, to) {
			return roundedRect{}, false
		}
		corner[i] = true
	}
	n, e, s, w := side[0], side[1], side[2], side[3]
	if len(path) != 0 ||
		n[0].Y != n[1].Y || e[0].X != e[1].X || s[0].Y != s[1].Y || w[0].X != w[1].X ||
		n[0].X > n[1].X || e[0].Y > e[1].Y || s[0].X < s[1].X || w[0].Y < w[1].Y {
		return roundedRect{}, false
	}
	r := roundedRect{rect: f32.Rect(w[0].X, n[0].Y, e[0].X, s[0].Y)}
	for i, c := range [4][2]f32.Point{
		{f32.Pt(r.rect.Max.X, r.rect.Min.Y).Sub(n[1]), e[0].Sub(f32.Pt(r.rect.Max.X, r.rect.Min.Y))},
		{r.rect.Max.Sub(e[1]), r.rect.Max.Sub(s[0])},
		{s[1].Sub(f32.Pt(r.rect.Min.X, r.rect.Max.Y)), f32.Pt(r.rect.Min.X, r.rect.Max.Y).Sub(w[0])},
		{w[1].Sub(r.rect.Min), n[0].Sub(r.rect.Min)},
	} {
		d := max(c[0].X, c[0].Y, c[1].X, c[1].Y)
		if min(c[0].X, c[0].Y, c[1].X, c[1].Y) < 0 || corner[i] != (d > 0) {
			return roundedRect{}, false
		}
		r.radius = max(r.radius, d)
	}
	r.rect.Min = f32.Pt(r.rect.Min.X*sx+ox, r.rect.Min.Y*sx+oy)
	r.rect.Max = f32.Pt(r.rect.Max.X*sx+ox, r.rect.Max.Y*sx+oy)
	r.radius *= sx
	return r, true
}

// nextCommand takes the first command off path.
func nextCommand(path *[]byte) (scene.Command, bool) {
	p := *path
	if len(p) < scene.CommandSize+4 {
		return scene.Command{}, false
	}
	*path = p[scene.CommandSize+4:]
	return ops.DecodeCommand(p[4:]), true
}

func inBox(p, a, b f32.Point) bool {
	return min(a.X, b.X) <= p.X && p.X <= max(a.X, b.X) && min(a.Y, b.Y) <= p.Y && p.Y <= max(a.Y, b.Y)
}

// tiles splits r's pixels, r moved by off. It returns none when r's sides
// fall between pixels, which leaves them for the stencil to blend, and when
// its corners meet.
func (r roundedRect) tiles(off f32.Point) roundedTiles {
	at := r.rect.Add(off)
	outer := at.Round()
	inner := outer.Inset(int(math.Ceil(float64(r.radius))))
	if f32.FRect(outer) != at || inner.Empty() {
		return roundedTiles{}
	}
	return roundedTiles{outer: outer, inner: inner}
}

func (t roundedTiles) ok() bool { return !t.inner.Empty() }

func (t roundedTiles) corners() [4]image.Rectangle {
	o, in := t.outer, t.inner
	return [4]image.Rectangle{
		image.Rect(o.Min.X, o.Min.Y, in.Min.X, in.Min.Y),
		image.Rect(in.Max.X, o.Min.Y, o.Max.X, in.Min.Y),
		image.Rect(o.Min.X, in.Max.Y, in.Min.X, o.Max.Y),
		image.Rect(in.Max.X, in.Max.Y, o.Max.X, o.Max.Y),
	}
}

// whole is what corners leaves of the rectangle.
func (t roundedTiles) whole() [3]image.Rectangle {
	o, in := t.outer, t.inner
	return [3]image.Rectangle{
		image.Rect(in.Min.X, o.Min.Y, in.Max.X, in.Min.Y),
		image.Rect(o.Min.X, in.Min.Y, o.Max.X, in.Max.Y),
		image.Rect(in.Min.X, in.Max.Y, in.Max.X, o.Max.Y),
	}
}

// needsStencil is whether a draw over clip meets one of the corners.
func (t roundedTiles) needsStencil(clip image.Rectangle) bool {
	for _, c := range t.corners() {
		if c.Overlaps(clip) {
			return true
		}
	}
	return false
}

// splitClip calls paint for the parts of a draw over clip under the clips of
// p, each part with the paths that decide its coverage: a rounded rectangle
// is left out of the parts it covers whole.
func (d *drawOps) splitClip(p *pathOp, clip image.Rectangle, paint func(p *pathOp, clip image.Rectangle)) {
	d.clipStack = d.clipStack[:0]
	split := false
	for q := p; q != nil; q = q.parent {
		if q.path {
			d.clipStack = append(d.clipStack, q)
			split = split || q.tiles.ok()
		}
	}
	if !split {
		paint(p, clip)
		return
	}
	d.splitUnder(nil, len(d.clipStack), clip, paint)
}

// splitUnder is splitClip for the n innermost paths of d.clipStack, those
// around them settled as parent.
func (d *drawOps) splitUnder(parent *pathOp, n int, clip image.Rectangle, paint func(p *pathOp, clip image.Rectangle)) {
	if clip.Empty() {
		return
	}
	if n == 0 {
		paint(parent, clip)
		return
	}
	p := d.clipStack[n-1]
	switch t := p.tiles; {
	case t.ok() && !t.needsStencil(clip):
		d.splitUnder(parent, n-1, clip, paint)
	case t.ok() && clip.Dx()*clip.Dy() >= roundedMinArea:
		for i, c := range t.corners() {
			if c := c.Intersect(clip); !c.Empty() {
				d.splitUnder(d.pathUnder(p, parent, 1+i), n-1, c, paint)
			}
		}
		for _, w := range t.whole() {
			d.splitUnder(parent, n-1, w.Intersect(clip), paint)
		}
	default:
		d.splitUnder(d.pathUnder(p, parent, 0), n-1, clip, paint)
	}
}

// pathUnder is p clipped by parent instead of its own. Each tile has its own,
// so that the atlas holds a stencil for each corner and not one over them all.
func (d *drawOps) pathUnder(p, parent *pathOp, tile int) *pathOp {
	for _, q := range p.under {
		if q.parent == parent && q.tile == tile {
			return q
		}
	}
	q := d.newPathOp()
	*q = *p
	q.parent, q.tile, q.under = parent, tile, nil
	p.under = append(p.under, q)
	d.pathOps = append(d.pathOps, q)
	return q
}
