package main

import "math"

// point is a point in the master's coordinate space.
type point struct{ x, y float64 }

// matrix is an affine transform: [a c e; b d f].
type matrix struct{ a, b, c, d, e, f float64 }

// identity leaves coordinates untouched.
var identity = matrix{a: 1, d: 1}

// mul returns the transform that applies n and then m.
func (m matrix) mul(n matrix) matrix {
	return matrix{
		a: m.a*n.a + m.c*n.b,
		b: m.b*n.a + m.d*n.b,
		c: m.a*n.c + m.c*n.d,
		d: m.b*n.c + m.d*n.d,
		e: m.a*n.e + m.c*n.f + m.e,
		f: m.b*n.e + m.d*n.f + m.f,
	}
}

// apply maps a point through the transform.
func (m matrix) apply(p point) point {
	return point{x: m.a*p.x + m.c*p.y + m.e, y: m.b*p.x + m.d*p.y + m.f}
}

// translate returns a transform that moves by (tx, ty).
func translate(tx, ty float64) matrix {
	return matrix{a: 1, d: 1, e: tx, f: ty}
}

// scale returns a transform that scales by (sx, sy).
func scale(sx, sy float64) matrix {
	return matrix{a: sx, d: sy}
}

// bbox is an axis-aligned rectangle.
type bbox struct{ minX, minY, maxX, maxY float64 }

// width is the horizontal size of the box.
func (b bbox) width() float64 { return b.maxX - b.minX }

// height is the vertical size of the box.
func (b bbox) height() float64 { return b.maxY - b.minY }

// union returns the box that holds both boxes.
func (b bbox) union(o bbox) bbox {
	return bbox{
		minX: math.Min(b.minX, o.minX),
		minY: math.Min(b.minY, o.minY),
		maxX: math.Max(b.maxX, o.maxX),
		maxY: math.Max(b.maxY, o.maxY),
	}
}

// boundsOf is the box around a set of polygons.
func boundsOf(polys [][]point) bbox {
	b := bbox{minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
	for _, poly := range polys {
		for _, p := range poly {
			b.minX = math.Min(b.minX, p.x)
			b.minY = math.Min(b.minY, p.y)
			b.maxX = math.Max(b.maxX, p.x)
			b.maxY = math.Max(b.maxY, p.y)
		}
	}
	return b
}

// signedArea is the area of a polygon, positive when it winds counterclockwise.
func signedArea(poly []point) float64 {
	var sum float64
	for i := range poly {
		p0 := poly[i]
		p1 := poly[(i+1)%len(poly)]
		sum += p0.x*p1.y - p1.x*p0.y
	}
	return sum / 2
}

// ccw returns the polygon wound counterclockwise, so that every polygon of a
// scene shares one direction and the rasterizer unions them.
func ccw(poly []point) []point {
	if len(poly) < 3 || signedArea(poly) >= 0 {
		return poly
	}
	out := make([]point, len(poly))
	for i, p := range poly {
		out[len(poly)-1-i] = p
	}
	return out
}

// arcPoints are the points of a circular arc, from one angle to another.
func arcPoints(c point, r, from, to float64, counterclockwise bool, steps int) []point {
	if steps < 1 {
		steps = 1
	}
	pts := make([]point, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := from + (to-from)*t
		if !counterclockwise && to > from {
			ang = from - (to-from)*t
		}
		pts = append(pts, point{x: c.x + r*math.Cos(ang), y: c.y + r*math.Sin(ang)})
	}
	return pts
}

// roundedRect is the outline of a rectangle with rounded corners.
func roundedRect(x, y, w, h, rx float64) []point {
	if rx <= 0 {
		return []point{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
	}
	if rx > w/2 {
		rx = w / 2
	}
	if rx > h/2 {
		rx = h / 2
	}
	pts := []point{{x + rx, y}, {x + w - rx, y}}
	pts = append(pts, arcPoints(point{x + w - rx, y + rx}, rx, -math.Pi/2, 0, true, 24)...)
	pts = append(pts, point{x + w, y + h - rx})
	pts = append(pts, arcPoints(point{x + w - rx, y + h - rx}, rx, 0, math.Pi/2, true, 24)...)
	pts = append(pts, point{x + rx, y + h})
	pts = append(pts, arcPoints(point{x + rx, y + h - rx}, rx, math.Pi/2, math.Pi, true, 24)...)
	pts = append(pts, point{x, y + rx})
	pts = append(pts, arcPoints(point{x + rx, y + rx}, rx, math.Pi, 3*math.Pi/2, true, 24)...)
	return ccw(pts)
}

// disk is a circle, used for the round caps and joins of a stroke.
func disk(c point, r float64) []point {
	pts := make([]point, 0, 64)
	for i := 0; i < 64; i++ {
		ang := 2 * math.Pi * float64(i) / 64
		pts = append(pts, point{x: c.x + r*math.Cos(ang), y: c.y + r*math.Sin(ang)})
	}
	return ccw(pts)
}

// stadium is the outline of a segment drawn with a stroke of the given width:
// the segment widened by half the width on both sides, with round caps.
func stadium(p0, p1 point, width float64) []point {
	half := width / 2
	dx, dy := p1.x-p0.x, p1.y-p0.y
	length := math.Hypot(dx, dy)
	if length == 0 {
		return disk(p0, half)
	}
	ux, uy := dx/length, dy/length
	nx, ny := -uy, ux
	normal := math.Atan2(ny, nx)
	pts := []point{
		{p0.x + nx*half, p0.y + ny*half},
		{p1.x + nx*half, p1.y + ny*half},
	}
	// The cap at p1 sweeps away from p0, the one at p0 away from p1.
	pts = append(pts, arcPoints(p1, half, normal, normal-math.Pi, false, 24)...)
	pts = append(pts, point{p0.x - nx*half, p0.y - ny*half})
	pts = append(pts, arcPoints(p0, half, normal+math.Pi, normal+2*math.Pi, false, 24)...)
	return ccw(pts)
}

// strokePolys are the polygons of a stroked polyline: one stadium per segment
// and a disk at every inner vertex, so that round joins are filled.
func strokePolys(points []point, width float64) [][]point {
	var polys [][]point
	for i := 0; i+1 < len(points); i++ {
		polys = append(polys, stadium(points[i], points[i+1], width))
	}
	for i := 1; i+1 < len(points); i++ {
		polys = append(polys, disk(points[i], width/2))
	}
	return polys
}
