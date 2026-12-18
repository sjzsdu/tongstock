package assets

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// pngSize is the size of a PNG of the assets.
func pngSize(t *testing.T, name string) (int, int) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(".", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	b := img.Bounds()
	return b.Dx(), b.Dy()
}

// TestIconSizes checks that every icon the packaging reads has the size the
// platforms expect.
func TestIconSizes(t *testing.T) {
	cases := map[string][2]int{
		"icon.png":                   {1024, 1024},
		"icons/icon-16.png":          {16, 16},
		"icons/icon-32.png":          {32, 32},
		"icons/icon-48.png":          {48, 48},
		"icons/icon-64.png":          {64, 64},
		"icons/icon-128.png":         {128, 128},
		"icons/icon-256.png":         {256, 256},
		"icons/icon-256-macos.png":   {256, 256},
		"icons/icon-1024-macos.png":  {1024, 1024},
		"icons/tray-22-template.png": {22, 22},
		"icons/tray-32.png":          {32, 32},
		"icons/tray-44-template.png": {44, 44},
	}
	for name, want := range cases {
		w, h := pngSize(t, name)
		if w != want[0] || h != want[1] {
			t.Errorf("%s is %dx%d, want %dx%d", name, w, h, want[0], want[1])
		}
	}
}

// TestEmbedded checks that the images the app shows at runtime are embedded
// and that they are the icons they should be.
func TestEmbedded(t *testing.T) {
	cases := map[string][]byte{
		"app icon":       appIcon,
		"app icon macos": appIconMacOS,
		"tray icon":      trayIcon,
		"tray template":  trayIconTemplate,
	}
	for name, data := range cases {
		if len(data) == 0 {
			t.Errorf("the %s is not embedded", name)
			continue
		}
		if _, err := png.Decode(bytes.NewReader(data)); err != nil {
			t.Errorf("the %s is not a PNG: %v", name, err)
		}
	}
}

// TestICNS checks the macOS icon file.
func TestICNS(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("icons", "tongstock.icns"))
	if err != nil {
		t.Fatalf("read the icns: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("icns")) {
		t.Fatal("the icns does not start with its magic")
	}
	// The file holds the sizes macOS shows the icon at: 16 to 1024 pixels,
	// with the Retina ones beside them.
	kinds := icnsKinds(t, data)
	for _, kind := range []string{"ic04", "ic05", "ic07", "ic08", "ic09", "ic10", "ic11", "ic12", "ic13", "ic14"} {
		if !kinds[kind] {
			t.Errorf("the icns holds no %s entry", kind)
		}
	}
}

// icnsKinds are the entries an icns file holds.
func icnsKinds(t *testing.T, data []byte) map[string]bool {
	t.Helper()
	kinds := map[string]bool{}
	for off := 8; off+8 <= len(data); {
		length := int(binary.BigEndian.Uint32(data[off+4 : off+8]))
		if length < 8 || off+length > len(data) {
			break
		}
		kinds[string(data[off:off+4])] = true
		off += length
	}
	return kinds
}

// TestICO checks the Windows icon file: it holds the sizes Windows shows the
// icon at.
func TestICO(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("icons", "tongstock.ico"))
	if err != nil {
		t.Fatalf("read the ico: %v", err)
	}
	if len(data) < 6 {
		t.Fatal("the ico is too short to hold a header")
	}
	if binary.LittleEndian.Uint16(data[0:2]) != 0 || binary.LittleEndian.Uint16(data[2:4]) != 1 {
		t.Error("the ico does not hold a header of an icon")
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count != 7 {
		t.Errorf("the ico holds %d sizes, want 7", count)
	}
	sizes := map[int]bool{}
	for i := 0; i < count; i++ {
		entry := data[6+16*i:]
		width := int(entry[0])
		if width == 0 {
			width = 256
		}
		sizes[width] = true
	}
	for _, want := range []int{16, 24, 32, 48, 64, 128, 256} {
		if !sizes[want] {
			t.Errorf("the ico holds no size of %d pixels", want)
		}
	}
}

// TestTemplateIsBlackOnTransparent checks the menu bar template images: they
// are black on a transparent ground, so that macOS can tint them.
func TestTemplateIsBlackOnTransparent(t *testing.T) {
	for _, name := range []string{"icons/tray-22-template.png", "icons/tray-44-template.png"} {
		data, err := os.ReadFile(filepath.Join(".", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
		opaque := 0
		bounds := img.Bounds()
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				r, g, b, a := img.At(x, y).RGBA()
				if a == 0 {
					continue
				}
				opaque++
				if r != 0 || g != 0 || b != 0 {
					t.Fatalf("%s is not black at %d,%d", name, x, y)
				}
			}
		}
		if opaque == 0 {
			t.Errorf("%s is empty", name)
		}
	}
}
