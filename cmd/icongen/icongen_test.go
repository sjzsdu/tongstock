package main

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

// masterPath is the master the assets are rendered from.
func masterPath(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "assets", "icon-source", "icon-concept-a.svg"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Skipf("the master is missing: %v", err)
	}
	return path
}

// loadScene reads the master and builds the scene of the artwork.
func loadScene(t *testing.T) *scene {
	t.Helper()
	data, err := os.ReadFile(masterPath(t))
	if err != nil {
		t.Fatal(err)
	}
	root, err := parseSVG(data)
	if err != nil {
		t.Fatal(err)
	}
	sc, err := buildScene(root)
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

// TestMasterGeometry checks the geometry of the master: the artwork sits in
// a rounded rectangle of 824 pixels, centered in the canvas of 1024, with a
// hundred pixels of transparent border around it.
func TestMasterGeometry(t *testing.T) {
	sc := loadScene(t)
	container, ok := sc.containerBox()
	if !ok {
		t.Fatal("the master has no background shape")
	}
	if container.width() != 824 || container.height() != 824 {
		t.Errorf("the background is %v by %v, want 824 by 824", container.width(), container.height())
	}
	if container.minX != 100 || container.minY != 100 {
		t.Errorf("the background starts at %v, want 100", container)
	}
	if container.maxX != 924 || container.maxY != 924 {
		t.Errorf("the background ends at %v, want 924", container)
	}
}

// TestStrokeWidth checks that a stroke is as wide as the master draws it: the
// wick of the first candle is 30 pixels wide in the space of the master.
func TestStrokeWidth(t *testing.T) {
	sc := loadScene(t)
	wick := sc.shapes[1]
	b := boundsOf(wick.polys)
	// The wick is a vertical line at x=150 of the master, scaled by 824/512.
	width := b.width()
	want := 30 * 824.0 / 512.0
	if diff := width - want; diff > 0.5 || diff < -0.5 {
		t.Errorf("the wick is %v wide, want %v", width, want)
	}
}

// TestPaddedGeometry checks the geometry of macOS: the artwork keeps the
// transparent border of the master.
func TestPaddedGeometry(t *testing.T) {
	sc := loadScene(t)
	img := sc.draw(1024, scale(1, 1), false)
	if alpha := img.NRGBAAt(50, 512).A; alpha != 0 {
		t.Errorf("the border of the macOS icon is not transparent: alpha %v", alpha)
	}
	if alpha := img.NRGBAAt(512, 512).A; alpha != 255 {
		t.Errorf("the middle of the macOS icon is not opaque: alpha %v", alpha)
	}
}

// TestBleedGeometry checks the geometry of Windows and Linux: the rounded
// rectangle fills the canvas, without a transparent border.
func TestBleedGeometry(t *testing.T) {
	sc := loadScene(t)
	container, _ := sc.containerBox()
	size := 512
	sx := float64(size) / container.width()
	m := scale(sx, sx).mul(translate(-container.minX, -container.minY))
	img := sc.draw(size, m, false)
	if alpha := img.NRGBAAt(2, size/2).A; alpha != 255 {
		t.Errorf("the edge of the icon is not opaque: alpha %v", alpha)
	}
	if alpha := img.NRGBAAt(2, 2).A; alpha != 0 {
		t.Errorf("the rounded corner of the icon is not transparent: alpha %v", alpha)
	}
}

// TestTemplateIsBlack checks the menu bar template: it is black on a
// transparent ground, so that macOS can tint it.
func TestTemplateIsBlack(t *testing.T) {
	sc := loadScene(t)
	img := sc.draw(44, scale(0.05, 0.05), true)
	found := false
	for y := range 44 {
		for x := range 44 {
			c := img.NRGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			found = true
			if c.R != 0 || c.G != 0 || c.B != 0 {
				t.Fatalf("the template is not black at %v: %v", [2]int{x, y}, c)
			}
		}
	}
	if !found {
		t.Error("the template image is empty")
	}
}

// TestRasterizer checks that a shape is filled, not only its outline.
func TestRasterizer(t *testing.T) {
	r := newRaster(10, 10)
	poly := []point{{x: 2, y: 2}, {x: 8, y: 2}, {x: 8, y: 8}, {x: 2, y: 8}}
	r.fillPolys([][]point{poly}, func(float64, float64) color.NRGBA {
		return color.NRGBA{R: 255, A: 255}
	})
	for y := 3; y < 7; y++ {
		for x := 3; x < 7; x++ {
			if c := r.img.NRGBAAt(x, y); c.R != 255 || c.A != 255 {
				t.Errorf("the pixel %v,%v is not filled: %v", x, y, c)
			}
		}
	}
}

// TestPathTokens checks that path data is split into commands and numbers.
func TestPathTokens(t *testing.T) {
	cases := []struct {
		data string
		want []string
	}{
		{"M96 300 L 220 220", []string{"M", "96", "300", "L", "220", "220"}},
		{"M96,300L220,220", []string{"M", "96", "300", "L", "220", "220"}},
		{"M-96-300", []string{"M", "-96", "-300"}},
		{"M0 0 L1e2 3", []string{"M", "0", "0", "L", "1e2", "3"}},
	}
	for _, c := range cases {
		got := pathTokens(c.data)
		if len(got) != len(c.want) {
			t.Errorf("%q holds %v, want %v", c.data, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%q holds %v, want %v", c.data, got, c.want)
				break
			}
		}
	}
}

// TestParsePath checks the path data of the master.
func TestParsePath(t *testing.T) {
	subs, err := parsePath("M96 300 L 220 220 L 300 268 L 420 140")
	if err != nil {
		t.Fatal(err)
	}
	if len(subs) != 1 {
		t.Fatalf("the path holds %d subpaths, want 1", len(subs))
	}
	want := []point{{x: 96, y: 300}, {x: 220, y: 220}, {x: 300, y: 268}, {x: 420, y: 140}}
	if len(subs[0]) != len(want) {
		t.Fatalf("the path holds %d points, want %d", len(subs[0]), len(want))
	}
	for i, p := range subs[0] {
		if p != want[i] {
			t.Errorf("point %d is %v, want %v", i, p, want[i])
		}
	}
}
