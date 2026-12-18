package main

import (
	"image"
	"image/color"
	"math"
	"sort"
)

// subSamples is how many scanlines one pixel row is sampled on. Every sample
// contributes its exact horizontal coverage, so edges are antialiased.
const subSamples = 8

// crossing is an edge crossing a scanline.
type crossing struct {
	x   float64
	dir int
}

// raster draws shapes into an image.
type raster struct {
	w, h      int
	img       *image.NRGBA
	cov       []float64
	crossings []crossing
}

// newRaster returns an empty canvas of the given size.
func newRaster(w, h int) *raster {
	return &raster{
		w:   w,
		h:   h,
		img: image.NewNRGBA(image.Rect(0, 0, w, h)),
		cov: make([]float64, w),
	}
}

// fillPolys draws the union of the polygons, colored by paint.
func (r *raster) fillPolys(polys [][]point, paint func(x, y float64) color.NRGBA) {
	if len(polys) == 0 {
		return
	}
	b := boundsOf(polys)
	y0 := max(0, int(math.Floor(b.minY)))
	y1 := min(r.h-1, int(math.Ceil(b.maxY)))
	for y := y0; y <= y1; y++ {
		clear(r.cov)
		for s := 0; s < subSamples; s++ {
			r.addCoverage(polys, float64(y)+(float64(s)+0.5)/subSamples)
		}
		for x := 0; x < r.w; x++ {
			a := r.cov[x]
			if a <= 0 {
				continue
			}
			if a > 1 {
				a = 1
			}
			r.blend(x, y, paint(float64(x)+0.5, float64(y)+0.5), a)
		}
	}
}

// addCoverage adds the coverage of the scanline at height y to the row.
func (r *raster) addCoverage(polys [][]point, y float64) {
	cs := r.crossings[:0]
	for _, poly := range polys {
		if len(poly) < 3 {
			continue
		}
		for i := range poly {
			p0 := poly[i]
			p1 := poly[(i+1)%len(poly)]
			if p0.y == p1.y {
				continue
			}
			if (p0.y <= y) == (p1.y <= y) {
				continue
			}
			t := (y - p0.y) / (p1.y - p0.y)
			dir := 1
			if p1.y < p0.y {
				dir = -1
			}
			cs = append(cs, crossing{x: p0.x + t*(p1.x-p0.x), dir: dir})
		}
	}
	r.crossings = cs
	if len(cs) < 2 {
		return
	}
	sort.Slice(cs, func(i, j int) bool { return cs[i].x < cs[j].x })
	winding := 0
	for i := 0; i+1 < len(cs); i++ {
		winding += cs[i].dir
		if winding == 0 {
			continue
		}
		r.addSpan(cs[i].x, cs[i+1].x)
	}
}

// addSpan adds the coverage of one span of a scanline to the row.
func (r *raster) addSpan(xa, xb float64) {
	if xb <= xa {
		return
	}
	xa = max(xa, 0)
	xb = min(xb, float64(r.w))
	if xb <= xa {
		return
	}
	first := int(math.Floor(xa))
	last := int(math.Ceil(xb)) - 1
	if first == last {
		r.cov[first] += (xb - xa) / subSamples
		return
	}
	r.cov[first] += (float64(first+1) - xa) / subSamples
	for px := first + 1; px < last; px++ {
		r.cov[px] += 1.0 / subSamples
	}
	r.cov[last] += (xb - float64(last)) / subSamples
}

// blend paints a pixel over what the canvas holds.
func (r *raster) blend(x, y int, c color.NRGBA, coverage float64) {
	srcA := float64(c.A) / 255 * coverage
	if srcA <= 0 {
		return
	}
	dst := r.img.NRGBAAt(x, y)
	dstA := float64(dst.A) / 255
	outA := srcA + dstA*(1-srcA)
	if outA <= 0 {
		r.img.SetNRGBA(x, y, color.NRGBA{})
		return
	}
	mix := func(src, dst uint8) uint8 {
		v := (float64(src)/255*srcA + float64(dst)/255*dstA*(1-srcA)) / outA
		return uint8(math.Round(v * 255))
	}
	r.img.SetNRGBA(x, y, color.NRGBA{
		R: mix(c.R, dst.R),
		G: mix(c.G, dst.G),
		B: mix(c.B, dst.B),
		A: uint8(math.Round(outA * 255)),
	})
}

// draw renders the scene at the given size. The transform maps the master
// space onto the canvas. A template draws the artwork in black on a
// transparent ground, as a menu bar template image.
func (sc *scene) draw(size int, m matrix, template bool) *image.NRGBA {
	r := newRaster(size, size)
	for _, sh := range sc.shapes {
		if template && sh.bg {
			continue
		}
		polys := transformAllPolys(sh.polys, m)
		paint := sh.paint.painter(boundsOf(sh.polys), m, template)
		r.fillPolys(polys, paint)
	}
	return r.img
}

// painter returns the function that colors the pixels of a shape.
func (p paintSpec) painter(b bbox, m matrix, template bool) func(x, y float64) color.NRGBA {
	if template {
		black := color.NRGBA{A: 255}
		return func(float64, float64) color.NRGBA { return black }
	}
	switch p.kind {
	case paintGradient:
		g := p.grad
		// The gradient runs along an axis of the bounding box of the shape.
		x0 := b.minX + g.x1*b.width()
		y0 := b.minY + g.y1*b.height()
		x1 := b.minX + g.x2*b.width()
		y1 := b.minY + g.y2*b.height()
		p0 := m.apply(point{x: x0, y: y0})
		p1 := m.apply(point{x: x1, y: y1})
		dx, dy := p1.x-p0.x, p1.y-p0.y
		length := dx*dx + dy*dy
		return func(x, y float64) color.NRGBA {
			t := 0.0
			if length > 0 {
				t = ((x-p0.x)*dx + (y-p0.y)*dy) / length
			}
			return g.colorAt(t)
		}
	default:
		c := p.color
		return func(float64, float64) color.NRGBA { return c }
	}
}

// colorAt is the color of the gradient at the given position, from 0 to 1.
func (g *gradient) colorAt(t float64) color.NRGBA {
	if len(g.stops) == 0 {
		return color.NRGBA{A: 255}
	}
	t = math.Max(0, math.Min(1, t))
	if t <= g.stops[0].offset {
		return g.stops[0].color
	}
	for i := 1; i < len(g.stops); i++ {
		prev, next := g.stops[i-1], g.stops[i]
		if t > next.offset {
			continue
		}
		span := next.offset - prev.offset
		f := 0.0
		if span > 0 {
			f = (t - prev.offset) / span
		}
		return color.NRGBA{
			R: lerpChannel(prev.color.R, next.color.R, f),
			G: lerpChannel(prev.color.G, next.color.G, f),
			B: lerpChannel(prev.color.B, next.color.B, f),
			A: lerpChannel(prev.color.A, next.color.A, f),
		}
	}
	return g.stops[len(g.stops)-1].color
}

// lerpChannel mixes two channels of a color.
func lerpChannel(a, b uint8, f float64) uint8 {
	return uint8(math.Round(float64(a) + (float64(b)-float64(a))*f))
}

// containerBox is the box of the background shape, the rounded rectangle the
// artwork sits on.
func (sc *scene) containerBox() (bbox, bool) {
	for _, sh := range sc.shapes {
		if sh.bg {
			return boundsOf(sh.polys), true
		}
	}
	return bbox{}, false
}

// artworkBox is the box of everything but the background shape.
func (sc *scene) artworkBox() bbox {
	b := bbox{minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
	for _, sh := range sc.shapes {
		if sh.bg {
			continue
		}
		b = b.union(boundsOf(sh.polys))
	}
	return b
}
