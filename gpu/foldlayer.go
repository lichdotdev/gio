// SPDX-License-Identifier: Unlicense OR MIT

package gpu

// foldLayerMax is the most draws a layer is folded into: each is compared
// with every one before it.
const foldLayerMax = 16

// foldLayer gives the opacity of layer i, the last one closed, to the draws
// in it, so that their pixels are painted once and not first into a texture.
// That comes to the same when no two of them share a pixel. A draw under a
// path keeps a layer, of its own size, since only plain ones take an opacity.
func (d *drawOps) foldLayer(i int) {
	l := d.layers[i]
	imgs := d.imageOps[l.opStart:l.opEnd]
	if i != len(d.layers)-1 || !foldable(imgs) {
		return
	}
	d.layers = d.layers[:i]
	if l.parent != -1 {
		p := &d.layers[l.parent]
		p.clip = p.clip.Union(l.clip)
	}
	for j := range imgs {
		img := &imgs[j]
		if img.path != nil && !img.path.rect {
			own := l
			own.opStart, own.opEnd, own.clip = l.opStart+j, l.opStart+j+1, img.clip
			d.layers = append(d.layers, own)
			continue
		}
		img.material.opacity *= l.opacity
		img.material.opaque = false
	}
}

// foldable is whether no two of imgs share a pixel and at least one of them
// has no path.
func foldable(imgs []imageOp) bool {
	if len(imgs) > foldLayerMax {
		return false
	}
	plain := false
	for i, img := range imgs {
		plain = plain || img.path == nil || img.path.rect
		for _, o := range imgs[:i] {
			if o.clip.Overlaps(img.clip) {
				return false
			}
		}
	}
	return plain
}
