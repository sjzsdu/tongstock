package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

// masterSize is the size of the master the artwork is designed in.
const masterSize = 1024

// linuxSizes are the PNG sizes of the hicolor theme.
var linuxSizes = []int{16, 32, 48, 64, 128, 256}

// windowsSizes are the sizes of the Windows icon.
var windowsSizes = []int{16, 24, 32, 48, 64, 128, 256}

// iconSetSizes are the images of the Apple icon set, named the way iconutil
// expects them. The name says the size in points, the suffix the pixels of a
// Retina display.
var iconSetSizes = map[string]int{
	"icon_16x16.png":      16,
	"icon_16x16@2x.png":   32,
	"icon_32x32.png":      32,
	"icon_32x32@2x.png":   64,
	"icon_128x128.png":    128,
	"icon_128x128@2x.png": 256,
	"icon_256x256.png":    256,
	"icon_256x256@2x.png": 512,
	"icon_512x512.png":    512,
	"icon_512x512@2x.png": 1024,
}

// trayTemplateSizes are the sizes of the menu bar template image, in points.
var trayTemplateSizes = []int{22, 44}

func main() {
	svgPath := flag.String("svg", filepath.Join("assets", "icon-source", "icon-concept-a.svg"),
		"the master SVG to render")
	outDir := flag.String("out", "assets", "the directory the assets are written to")
	flag.Parse()
	if err := generate(*svgPath, *outDir); err != nil {
		fmt.Fprintln(os.Stderr, "icongen:", err)
		os.Exit(1)
	}
}

// generate renders every icon asset of the app from the master.
func generate(svgPath, outDir string) error {
	data, err := os.ReadFile(svgPath)
	if err != nil {
		return err
	}
	root, err := parseSVG(data)
	if err != nil {
		return err
	}
	sc, err := buildScene(root)
	if err != nil {
		return err
	}
	container, ok := sc.containerBox()
	if !ok {
		return fmt.Errorf("the master has no background shape to fill the canvas with")
	}
	art := sc.artworkBox()

	// bleed is the geometry of Windows and Linux: the background shape fills
	// the canvas, without the transparent border macOS keeps.
	bleed := func(size int) matrix {
		sx := float64(size) / container.width()
		sy := float64(size) / container.height()
		return scale(sx, sy).mul(translate(-container.minX, -container.minY))
	}
	// padded is the geometry of macOS: the master as it is, with the
	// transparent border around the artwork.
	padded := func(size int) matrix {
		k := float64(size) / masterSize
		return scale(k, k)
	}
	// template is the geometry of a menu bar template image: the artwork
	// alone, in black on a transparent ground.
	template := func(size int) matrix {
		const margin = 0.06
		inner := float64(size) * (1 - margin)
		sx := inner / art.width()
		sy := inner / art.height()
		offsetX := (float64(size) - art.width()*sx) / 2
		offsetY := (float64(size) - art.height()*sy) / 2
		return translate(offsetX, offsetY).mul(scale(sx, sy)).mul(translate(-art.minX, -art.minY))
	}

	iconsDir := filepath.Join(outDir, "icons")

	// The master the packaging reads, in the geometry of Windows and Linux.
	if err := writePNG(filepath.Join(outDir, "icon.png"), sc.draw(masterSize, bleed(masterSize), false)); err != nil {
		return err
	}
	// The size ladder of the hicolor theme.
	for _, size := range linuxSizes {
		path := filepath.Join(iconsDir, fmt.Sprintf("icon-%d.png", size))
		if err := writePNG(path, sc.draw(size, bleed(size), false)); err != nil {
			return err
		}
	}
	// The macOS geometry, with the transparent border of the master.
	for _, size := range []int{256, masterSize} {
		path := filepath.Join(iconsDir, fmt.Sprintf("icon-%d-macos.png", size))
		if err := writePNG(path, sc.draw(size, padded(size), false)); err != nil {
			return err
		}
	}
	// The Windows icon, with every size it shows at.
	var ico []icoImage
	for _, size := range windowsSizes {
		png, err := pngBytes(sc.draw(size, bleed(size), false))
		if err != nil {
			return err
		}
		ico = append(ico, icoImage{size: size, png: png})
	}
	if err := writeICO(filepath.Join(iconsDir, "tongstock.ico"), ico); err != nil {
		return err
	}
	// The Apple icon set, the images iconutil turns into an icns file.
	set := map[string][]byte{}
	for name, size := range iconSetSizes {
		png, err := pngBytes(sc.draw(size, padded(size), false))
		if err != nil {
			return err
		}
		set[name] = png
	}
	if err := writeIconSet(filepath.Join(iconsDir, "tongstock.iconset"), set); err != nil {
		return err
	}
	// The tray images: a colored one for Windows and Linux, and the template
	// images macOS tints for its menu bar.
	if err := writePNG(filepath.Join(iconsDir, "tray-32.png"), sc.draw(32, bleed(32), false)); err != nil {
		return err
	}
	for _, size := range trayTemplateSizes {
		path := filepath.Join(iconsDir, fmt.Sprintf("tray-%d-template.png", size))
		if err := writePNG(path, sc.draw(size, template(size), true)); err != nil {
			return err
		}
	}
	return nil
}
