package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image/color"
	"io"
	"math"
	"strconv"
	"strings"
)

// svgNode is an element of the master SVG.
type svgNode struct {
	name     string
	attrs    map[string]string
	children []*svgNode
}

// style holds the presentation attributes an element inherits from its
// ancestors.
type style struct {
	fill        string
	stroke      string
	strokeWidth float64
	lineCap     string
	lineJoin    string
}

// gradient is a linear gradient in object bounding box units.
type gradient struct {
	x1, y1, x2, y2 float64
	stops          []gradientStop
}

// gradientStop is one color of a gradient.
type gradientStop struct {
	offset float64
	color  color.NRGBA
}

// paintKind tells a solid fill from a gradient.
type paintKind int

const (
	paintSolid paintKind = iota
	paintGradient
)

// paintSpec is how a shape is colored.
type paintSpec struct {
	kind  paintKind
	color color.NRGBA
	grad  *gradient
}

// shape is one filled piece of the artwork.
type shape struct {
	polys [][]point
	paint paintSpec
	bg    bool
}

// scene is the master artwork in the master's own coordinate space.
type scene struct {
	shapes []shape
}

// hasBackground tells whether the scene already holds the background shape.
func (sc *scene) hasBackground() bool {
	for _, sh := range sc.shapes {
		if sh.bg {
			return true
		}
	}
	return false
}

// parseSVG reads the SVG elements the master uses.
func parseSVG(data []byte) (*svgNode, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var root *svgNode
	var stack []*svgNode
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			node := &svgNode{name: t.Name.Local, attrs: map[string]string{}}
			for _, a := range t.Attr {
				node.attrs[a.Name.Local] = a.Value
			}
			if len(stack) == 0 {
				if root != nil {
					return nil, fmt.Errorf("svg has more than one root element")
				}
				root = node
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, node)
			}
			stack = append(stack, node)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, fmt.Errorf("svg has an unmatched closing element")
			}
			stack = stack[:len(stack)-1]
		}
	}
	if root == nil {
		return nil, fmt.Errorf("svg has no root element")
	}
	return root, nil
}

// buildScene turns the master SVG into the shapes to draw.
func buildScene(root *svgNode) (*scene, error) {
	gradients := map[string]*gradient{}
	collectGradients(root, gradients)
	sc := &scene{}
	style := style{fill: "black", stroke: "none", strokeWidth: 1, lineCap: "butt", lineJoin: "miter"}
	if err := walk(root, sc, rootTransform(root), style, gradients); err != nil {
		return nil, err
	}
	if len(sc.shapes) == 0 {
		return nil, fmt.Errorf("the master draws nothing")
	}
	return sc, nil
}

// collectGradients finds every linear gradient the master defines.
func collectGradients(node *svgNode, out map[string]*gradient) {
	if node.name == "linearGradient" {
		g := &gradient{x1: 0, y1: 0, x2: 1, y2: 0}
		if v, ok := node.attrs["x1"]; ok {
			g.x1 = parseFloat(v)
		}
		if v, ok := node.attrs["y1"]; ok {
			g.y1 = parseFloat(v)
		}
		if v, ok := node.attrs["x2"]; ok {
			g.x2 = parseFloat(v)
		}
		if v, ok := node.attrs["y2"]; ok {
			g.y2 = parseFloat(v)
		}
		for _, child := range node.children {
			if child.name != "stop" {
				continue
			}
			stop := gradientStop{offset: 0, color: color.NRGBA{A: 255}}
			if v, ok := child.attrs["offset"]; ok {
				stop.offset = parseFloat(v)
			}
			if v, ok := child.attrs["stop-color"]; ok {
				c, err := parseColor(v)
				if err != nil {
					continue
				}
				stop.color = c
			}
			g.stops = append(g.stops, stop)
		}
		if id, ok := node.attrs["id"]; ok {
			out[id] = g
		}
	}
	for _, child := range node.children {
		collectGradients(child, out)
	}
}

// rootTransform maps the view box onto the canvas the master declares.
func rootTransform(root *svgNode) matrix {
	m := identity
	if v, ok := root.attrs["viewBox"]; ok {
		fields := strings.Fields(v)
		if len(fields) == 4 {
			vx, vy := parseFloat(fields[0]), parseFloat(fields[1])
			vw, vh := parseFloat(fields[2]), parseFloat(fields[3])
			if vw > 0 && vh > 0 {
				sx, sy := 1.0, 1.0
				if w, ok := root.attrs["width"]; ok {
					sx = parseFloat(w) / vw
				}
				if h, ok := root.attrs["height"]; ok {
					sy = parseFloat(h) / vh
				}
				m = scale(sx, sy).mul(translate(-vx, -vy))
			}
		}
	}
	return m
}

// walk draws the elements of the master into the scene.
func walk(node *svgNode, sc *scene, m matrix, st style, gradients map[string]*gradient) error {
	switch node.name {
	case "svg", "g":
		st = inherit(st, node.attrs)
		m = m.mul(parseTransform(node.attrs["transform"]))
		for _, child := range node.children {
			if err := walk(child, sc, m, st, gradients); err != nil {
				return err
			}
		}
	case "rect":
		st = inherit(st, node.attrs)
		x := parseFloat(node.attrs["x"])
		y := parseFloat(node.attrs["y"])
		w := parseFloat(node.attrs["width"])
		h := parseFloat(node.attrs["height"])
		rx := parseFloat(node.attrs["rx"])
		poly := roundedRect(x, y, w, h, rx)
		poly = transformAll(poly, m)
		paint, ok, err := resolvePaint(st.fill, gradients, boundsOf([][]point{poly}))
		if err != nil {
			return err
		}
		if ok {
			// The first rectangle of the master is the background the
			// artwork sits on.
			sc.shapes = append(sc.shapes, shape{polys: [][]point{poly}, paint: paint, bg: !sc.hasBackground()})
		}
	case "line":
		st = inherit(st, node.attrs)
		p0 := point{parseFloat(node.attrs["x1"]), parseFloat(node.attrs["y1"])}
		p1 := point{parseFloat(node.attrs["x2"]), parseFloat(node.attrs["y2"])}
		// The stroke is drawn in the space of its shape; the transform
		// scales it with the shape.
		polys := strokePolys([]point{p0, p1}, st.strokeWidth)
		polys = transformAllPolys(polys, m)
		paint, ok, err := resolvePaint(st.stroke, gradients, boundsOf(polys))
		if err != nil {
			return err
		}
		if ok {
			sc.shapes = append(sc.shapes, shape{polys: polys, paint: paint})
		}
	case "path":
		st = inherit(st, node.attrs)
		subpaths, err := parsePath(node.attrs["d"])
		if err != nil {
			return err
		}
		if st.stroke != "" && st.stroke != "none" {
			var polys [][]point
			for _, sub := range subpaths {
				polys = append(polys, strokePolys(sub, st.strokeWidth)...)
			}
			polys = transformAllPolys(polys, m)
			paint, ok, err := resolvePaint(st.stroke, gradients, boundsOf(polys))
			if err != nil {
				return err
			}
			if ok {
				sc.shapes = append(sc.shapes, shape{polys: polys, paint: paint})
			}
		}
		if st.fill != "" && st.fill != "none" {
			for _, sub := range subpaths {
				if len(sub) < 3 {
					continue
				}
				poly := transformAll(sub, m)
				paint, ok, err := resolvePaint(st.fill, gradients, boundsOf([][]point{poly}))
				if err != nil {
					return err
				}
				if ok {
					sc.shapes = append(sc.shapes, shape{polys: [][]point{poly}, paint: paint})
				}
			}
		}
	}
	return nil
}

// inherit returns the style of a child, with its own attributes applied.
func inherit(st style, attrs map[string]string) style {
	out := st
	if v, ok := attrs["fill"]; ok {
		out.fill = v
	}
	if v, ok := attrs["stroke"]; ok {
		out.stroke = v
	}
	if v, ok := attrs["stroke-width"]; ok {
		out.strokeWidth = parseFloat(v)
	}
	if v, ok := attrs["stroke-linecap"]; ok {
		out.lineCap = v
	}
	if v, ok := attrs["stroke-linejoin"]; ok {
		out.lineJoin = v
	}
	return out
}

// resolvePaint turns a fill or stroke value into a paint.
func resolvePaint(value string, gradients map[string]*gradient, b bbox) (paintSpec, bool, error) {
	if value == "" || value == "none" {
		return paintSpec{}, false, nil
	}
	if strings.HasPrefix(value, "url(") {
		id := strings.TrimSuffix(strings.TrimPrefix(value, "url("), ")")
		id = strings.Trim(id, "#'\"")
		g, ok := gradients[id]
		if !ok {
			return paintSpec{}, false, fmt.Errorf("the master paints with unknown gradient %q", id)
		}
		return paintSpec{kind: paintGradient, grad: g}, true, nil
	}
	c, err := parseColor(value)
	if err != nil {
		return paintSpec{}, false, err
	}
	return paintSpec{kind: paintSolid, color: c}, true, nil
}

// transformAll maps a polygon through a transform.
func transformAll(poly []point, m matrix) []point {
	out := make([]point, len(poly))
	for i, p := range poly {
		out[i] = m.apply(p)
	}
	return out
}

// transformAllPolys maps every polygon of a set through a transform.
func transformAllPolys(polys [][]point, m matrix) [][]point {
	out := make([][]point, len(polys))
	for i, poly := range polys {
		out[i] = transformAll(poly, m)
	}
	return out
}

// parseTransform reads a transform attribute such as "translate(100,100) scale(1.6)".
func parseTransform(value string) matrix {
	m := identity
	if value == "" {
		return m
	}
	for _, fn := range transformFuncs(value) {
		switch fn.name {
		case "translate":
			tx, ty := fn.args[0], 0.0
			if len(fn.args) > 1 {
				ty = fn.args[1]
			}
			m = m.mul(translate(tx, ty))
		case "scale":
			sx, sy := fn.args[0], fn.args[0]
			if len(fn.args) > 1 {
				sy = fn.args[1]
			}
			m = m.mul(scale(sx, sy))
		case "rotate":
			angle := fn.args[0] * math.Pi / 180
			cos, sin := math.Cos(angle), math.Sin(angle)
			m = m.mul(matrix{a: cos, b: sin, c: -sin, d: cos})
		case "matrix":
			if len(fn.args) == 6 {
				m = m.mul(matrix{a: fn.args[0], b: fn.args[1], c: fn.args[2], d: fn.args[3], e: fn.args[4], f: fn.args[5]})
			}
		}
	}
	return m
}

// transformFunc is one function of a transform attribute.
type transformFunc struct {
	name string
	args []float64
}

// transformFuncs splits a transform attribute into its functions.
func transformFuncs(value string) []transformFunc {
	var out []transformFunc
	rest := value
	for {
		open := strings.Index(rest, "(")
		if open < 0 {
			return out
		}
		close := strings.Index(rest[open:], ")")
		if close < 0 {
			return out
		}
		close += open
		name := strings.TrimSpace(rest[:open])
		var args []float64
		for _, field := range strings.FieldsFunc(rest[open+1:close], func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t' || r == '\n'
		}) {
			args = append(args, parseFloat(field))
		}
		out = append(out, transformFunc{name: name, args: args})
		rest = rest[close+1:]
	}
}

// parsePath reads the path data of the master into subpaths.
func parsePath(d string) ([][]point, error) {
	tokens := pathTokens(d)
	var subpaths [][]point
	var current []point
	var cursor, start point
	command := ""
	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		if len(token) == 1 && isCommandLetter(token[0]) {
			command = token
			if command == "Z" || command == "z" {
				if len(current) > 0 {
					subpaths = append(subpaths, current)
					current = nil
				}
				cursor = start
			}
			continue
		}
		if command == "" {
			return nil, fmt.Errorf("path data starts with %q", token)
		}
		switch command {
		case "M", "m":
			x, y := parseFloat(token), parseFloat(nextToken(tokens, &i))
			if command == "m" {
				x, y = cursor.x+x, cursor.y+y
			}
			if len(current) > 0 {
				subpaths = append(subpaths, current)
			}
			current = []point{{x: x, y: y}}
			cursor = point{x: x, y: y}
			start = cursor
			// A moveto starts a subpath; the pairs after it are linetos.
			if command == "M" {
				command = "L"
			} else {
				command = "l"
			}
		case "L", "l":
			x, y := parseFloat(token), parseFloat(nextToken(tokens, &i))
			if command == "l" {
				x, y = cursor.x+x, cursor.y+y
			}
			current = append(current, point{x: x, y: y})
			cursor = point{x: x, y: y}
		case "H", "h":
			x := parseFloat(token)
			if command == "h" {
				x = cursor.x + x
			}
			current = append(current, point{x: x, y: cursor.y})
			cursor = point{x: x, y: cursor.y}
		case "V", "v":
			y := parseFloat(token)
			if command == "v" {
				y = cursor.y + y
			}
			current = append(current, point{x: cursor.x, y: y})
			cursor = point{x: cursor.x, y: y}
		case "C", "c":
			c1x, c1y := parseFloat(token), parseFloat(nextToken(tokens, &i))
			c2x, c2y := parseFloat(nextToken(tokens, &i)), parseFloat(nextToken(tokens, &i))
			x, y := parseFloat(nextToken(tokens, &i)), parseFloat(nextToken(tokens, &i))
			if command == "c" {
				c1x, c1y = cursor.x+c1x, cursor.y+c1y
				c2x, c2y = cursor.x+c2x, cursor.y+c2y
				x, y = cursor.x+x, cursor.y+y
			}
			current = append(current, cubicPoints(cursor,
				point{x: c1x, y: c1y}, point{x: c2x, y: c2y}, point{x: x, y: y})...)
			cursor = point{x: x, y: y}
		default:
			return nil, fmt.Errorf("path command %q is not supported", command)
		}
	}
	if len(current) > 0 {
		subpaths = append(subpaths, current)
	}
	return subpaths, nil
}

// pathTokens splits path data into commands and numbers.
func pathTokens(d string) []string {
	var out []string
	runes := []rune(d)
	for i := 0; i < len(runes); {
		c := runes[i]
		switch {
		case c == ' ' || c == ',' || c == '\t' || c == '\n' || c == '\r':
			i++
		case isCommandLetter(byte(c)):
			out = append(out, string(c))
			i++
		case c >= '0' && c <= '9' || c == '-' || c == '+' || c == '.':
			start := i
			i = scanNumber(runes, i)
			out = append(out, string(runes[start:i]))
		default:
			i++
		}
	}
	return out
}

// scanNumber returns the place the number at i ends. A number runs to the
// next separator, and a sign that follows it starts the next number.
func scanNumber(runes []rune, i int) int {
	i++
	for i < len(runes) {
		r := runes[i]
		switch {
		case r >= '0' && r <= '9' || r == '.':
			i++
		case r == 'e' || r == 'E':
			// The exponent runs with the number.
			i++
			if i < len(runes) && (runes[i] == '+' || runes[i] == '-') {
				i++
			}
		case r == '-' || r == '+':
			return i
		default:
			return i
		}
	}
	return i
}

// nextToken reads the next number of the path data.
func nextToken(tokens []string, i *int) string {
	if *i+1 >= len(tokens) {
		return "0"
	}
	*i++
	return tokens[*i]
}

// isCommandLetter tells a path command from a number.
func isCommandLetter(c byte) bool {
	switch c {
	case 'M', 'm', 'L', 'l', 'H', 'h', 'V', 'v', 'C', 'c', 'Z', 'z':
		return true
	}
	return false
}

// cubicPoints flattens a cubic curve into a polyline.
func cubicPoints(p0, p1, p2, p3 point) []point {
	const steps = 24
	pts := make([]point, 0, steps)
	for i := 1; i <= steps; i++ {
		t := float64(i) / steps
		mt := 1 - t
		a := mt * mt * mt
		b := 3 * mt * mt * t
		c := 3 * mt * t * t
		d := t * t * t
		pts = append(pts, point{
			x: a*p0.x + b*p1.x + c*p2.x + d*p3.x,
			y: a*p0.y + b*p1.y + c*p2.y + d*p3.y,
		})
	}
	return pts
}

// parseFloat reads a number of the master.
func parseFloat(value string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return 0
	}
	return v
}

// parseColor reads a color of the master.
func parseColor(value string) (color.NRGBA, error) {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "#") {
		hex := value[1:]
		switch len(hex) {
		case 3:
			hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		case 6:
		case 8:
			hex = hex[:6]
		default:
			return color.NRGBA{}, fmt.Errorf("color %q is not a hex color", value)
		}
		n, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			return color.NRGBA{}, fmt.Errorf("color %q is not a hex color", value)
		}
		return color.NRGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}, nil
	}
	if strings.EqualFold(value, "black") {
		return color.NRGBA{A: 255}, nil
	}
	if strings.EqualFold(value, "white") {
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}, nil
	}
	return color.NRGBA{}, fmt.Errorf("color %q is not supported", value)
}
