// SPDX-License-Identifier: Unlicense OR MIT

//go:build (linux || freebsd) && !novulkan

package vulkan

import (
	"bytes"
	"image"
	"image/color"
	"testing"
	"unsafe"

	"gioui.org/gpu/internal/driver"
	"gioui.org/internal/byteslice"
	"gioui.org/internal/vk"
	"gioui.org/shader"
	"gioui.org/shader/gio"
)

const cell = 4

// strip draws textures side by side in cells of a framebuffer, through the
// textured blit pipeline.
type strip struct {
	b     *Backend
	pipe  *Pipeline
	quad  driver.Buffer
	unif  driver.Buffer
	fbo   driver.Texture
	cells int
}

func newBackend(t testing.TB) *Backend {
	t.Helper()
	inst, err := vk.CreateInstance()
	if err != nil {
		t.Skipf("Vulkan not supported: %v", err)
	}
	t.Cleanup(func() { vk.DestroyInstance(inst) })
	phys, fam, err := vk.ChoosePhysicalDevice(inst, 0)
	if err != nil {
		t.Skipf("no Vulkan device: %v", err)
	}
	dev, err := vk.CreateDeviceAndQueue(phys, fam)
	if err != nil {
		t.Skipf("no Vulkan device: %v", err)
	}
	t.Cleanup(func() { vk.DestroyDevice(dev) })
	d, err := newVulkanDevice(driver.Vulkan{
		PhysDevice:  unsafe.Pointer(phys),
		Device:      unsafe.Pointer(dev),
		Format:      int(vk.FORMAT_R8G8B8A8_SRGB),
		QueueFamily: fam,
	})
	if err != nil {
		t.Fatal(err)
	}
	b := d.(*Backend)
	t.Cleanup(b.Release)
	return b
}

func must[T any](t testing.TB) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func newStrip(t testing.TB, b *Backend, cells int) *strip {
	t.Helper()
	b.BeginFrame(nil, false, image.Point{})
	defer b.EndFrame()
	vsh := must[driver.VertexShader](t)(b.NewVertexShader(gio.Shader_blit_vert))
	defer vsh.Release()
	fsh := must[driver.FragmentShader](t)(b.NewFragmentShader(gio.Shader_blit_frag[2]))
	defer fsh.Release()
	s := &strip{b: b, cells: cells}
	s.pipe = must[driver.Pipeline](t)(b.NewPipeline(driver.PipelineDesc{
		VertexShader:   vsh,
		FragmentShader: fsh,
		VertexLayout: driver.VertexLayout{
			Inputs: []driver.InputDesc{
				{Type: shader.DataTypeFloat, Size: 2},
				{Type: shader.DataTypeFloat, Size: 2, Offset: 4 * 2},
			},
			Stride: 4 * 4,
		},
		BlendDesc:   driver.BlendDesc{SrcFactor: driver.BlendFactorOne, DstFactor: driver.BlendFactorOneMinusSrcAlpha},
		PixelFormat: driver.TextureFormatSRGBA,
		Topology:    driver.TopologyTriangleStrip,
	})).(*Pipeline)
	s.quad = must[driver.Buffer](t)(b.NewImmutableBuffer(driver.BufferBindingVertices, byteslice.Slice([]float32{
		-1, -1, 0, 0,
		+1, -1, 1, 0,
		-1, +1, 0, 1,
		+1, +1, 1, 1,
	})))
	// The blit's transform, uv transform rows and opacity.
	s.unif = must[driver.Buffer](t)(b.NewBuffer(driver.BufferBindingUniforms, 16*4))
	s.unif.Upload(byteslice.Slice([]float32{
		1, 1, 0, 0,
		1, 0, 0, 0,
		0, 1, 0, 0,
		1, 0, 0, 0,
	}))
	s.fbo = must[driver.Texture](t)(b.NewTexture(driver.TextureFormatSRGBA, cells*cell, cell, driver.FilterNearest, driver.FilterNearest, driver.BufferBindingFramebuffer))
	t.Cleanup(func() {
		s.fbo.Release()
		s.quad.Release()
		s.pipe.Release()
	})
	return s
}

// texture is w pixels of c.
func (s *strip) texture(t testing.TB, w int, c color.RGBA) driver.Texture {
	t.Helper()
	tex := must[driver.Texture](t)(s.b.NewTexture(driver.TextureFormatSRGBA, w, 1, driver.FilterNearest, driver.FilterNearest, driver.BufferBindingTexture))
	tex.Upload(image.Point{}, image.Pt(w, 1), bytes.Repeat([]byte{c.R, c.G, c.B, c.A}, w), 0)
	return tex
}

// draw draws texs from cell from on, as the renderer draws: everything bound
// again before each.
func (s *strip) draw(from int, load driver.LoadAction, texs ...driver.Texture) {
	for _, tex := range texs {
		s.b.PrepareTexture(tex)
	}
	s.b.BeginRenderPass(s.fbo, driver.LoadDesc{Action: load})
	for i, tex := range texs {
		s.b.Viewport((from+i)*cell, 0, cell, cell)
		s.b.BindTexture(0, tex)
		s.b.BindPipeline(s.pipe)
		s.b.BindVertexBuffer(s.quad, 0)
		s.b.BindUniforms(s.unif)
		s.b.DrawArrays(0, 4)
	}
	s.b.EndRenderPass()
}

func (s *strip) expect(t *testing.T, want ...color.RGBA) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, s.cells*cell, cell))
	if err := driver.DownloadImage(s.b, s.fbo, img); err != nil {
		t.Fatal(err)
	}
	for i, c := range want {
		if got := img.RGBAAt(i*cell+cell/2, cell/2); got != c {
			t.Errorf("cell %d is %v, want %v", i, got, c)
		}
	}
}

var (
	red  = color.RGBA{R: 0xff, A: 0xff}
	blue = color.RGBA{B: 0xff, A: 0xff}
	lime = color.RGBA{G: 0xff, A: 0xff}
)

func TestADescriptorSetIsWrittenOncePerTextureAFrame(t *testing.T) {
	b := newBackend(t)
	s := newStrip(t, b, 6)
	b.BeginFrame(s.fbo, true, image.Point{})
	defer b.EndFrame()
	r, u := s.texture(t, 1, red), s.texture(t, 1, blue)
	defer r.Release()
	defer u.Release()
	s.draw(0, driver.LoadActionClear, r, r, u, r, u, u)
	if n := s.pipe.desc.size; n != 2 {
		t.Errorf("6 draws of 2 textures wrote %d descriptor sets, want 2", n)
	}
	s.expect(t, red, red, blue, red, blue, blue)
}

// A texture's objects are used again by a texture made after it is released,
// and a set that outlived the frame would draw whatever they hold now, or
// nothing at all once they are destroyed.
func TestDescriptorSetsDoNotOutliveTheirFrame(t *testing.T) {
	b := newBackend(t)
	s := newStrip(t, b, 1)
	for i, c := range []color.RGBA{red, blue, lime} {
		b.BeginFrame(s.fbo, true, image.Point{})
		// Another size each frame, so the pool does not hand the same
		// texture back.
		tex := s.texture(t, i+1, c)
		s.draw(0, driver.LoadActionClear, tex)
		if n := len(s.pipe.desc.written); n != 1 {
			t.Errorf("frame %d knows %d descriptor sets, want its own alone", i, n)
		}
		s.expect(t, c)
		tex.Release()
		b.EndFrame()
	}
}

// Reading a frame back in its middle submits its commands, and the ones after
// go in a new command buffer, which has nothing bound.
func TestANewCommandBufferBindsAgain(t *testing.T) {
	b := newBackend(t)
	s := newStrip(t, b, 2)
	b.BeginFrame(s.fbo, true, image.Point{})
	defer b.EndFrame()
	r := s.texture(t, 1, red)
	defer r.Release()
	s.draw(0, driver.LoadActionClear, r)
	s.expect(t, red)
	if b.bound.pipe == 0 {
		t.Fatal("the draw recorded nothing as bound")
	}
	// Checked here and not by the pixels alone: a driver may happen to carry
	// the state over.
	b.ensureCmdBuf()
	if b.bound != (boundState{}) {
		t.Errorf("a new command buffer starts with %+v taken as bound", b.bound)
	}
	s.draw(1, driver.LoadActionKeep, r)
	s.expect(t, red, red)
}

// More textures than the pool starts with move the frame to a larger pool,
// and the sets of the first stay good for the rest of it.
func TestDescriptorSetsSurviveTheirPoolGrowing(t *testing.T) {
	const n = 130
	b := newBackend(t)
	s := newStrip(t, b, n+1)
	b.BeginFrame(s.fbo, true, image.Point{})
	defer b.EndFrame()
	var texs []driver.Texture
	var want []color.RGBA
	for i := range n {
		c := color.RGBA{R: uint8(i), G: uint8(255 - i), A: 0xff}
		tex := s.texture(t, 1, c)
		defer tex.Release()
		texs, want = append(texs, tex), append(want, c)
	}
	texs, want = append(texs, texs[0]), append(want, want[0])
	s.draw(0, driver.LoadActionClear, texs...)
	s.expect(t, want...)
}

// BenchmarkDrawsOfFewTextures is a frame of 200 draws that take turns between
// 4 textures, the wait for the GPU included.
func BenchmarkDrawsOfFewTextures(b *testing.B) {
	const draws = 200
	bk := newBackend(b)
	s := newStrip(b, bk, draws)
	bk.BeginFrame(nil, false, image.Point{})
	var texs []driver.Texture
	for _, c := range []color.RGBA{red, blue, lime, {A: 0xff}} {
		tex := s.texture(b, 1, c)
		defer tex.Release()
		texs = append(texs, tex)
	}
	bk.EndFrame()
	var order []driver.Texture
	for i := range draws {
		order = append(order, texs[i%len(texs)])
	}
	b.ReportAllocs()
	for b.Loop() {
		bk.BeginFrame(s.fbo, true, image.Point{})
		s.draw(0, driver.LoadActionClear, order...)
		bk.EndFrame()
	}
}
