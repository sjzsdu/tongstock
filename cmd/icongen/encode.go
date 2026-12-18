package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
)

// writePNG writes an image as a PNG file.
func writePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// icoImage is one size of a Windows icon.
type icoImage struct {
	size int
	png  []byte
}

// writeICO writes a Windows icon that holds PNG images of every size.
func writeICO(path string, images []icoImage) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var out bytes.Buffer
	header := make([]byte, 6)
	binary.LittleEndian.PutUint16(header[0:], 0)
	binary.LittleEndian.PutUint16(header[2:], 1)
	binary.LittleEndian.PutUint16(header[4:], uint16(len(images)))
	out.Write(header)
	offset := 6 + 16*len(images)
	for _, img := range images {
		var entry [16]byte
		dim := byte(img.size)
		if img.size >= 256 {
			dim = 0
		}
		entry[0] = dim
		entry[1] = dim
		binary.LittleEndian.PutUint16(entry[4:], 1)
		binary.LittleEndian.PutUint16(entry[6:], 32)
		binary.LittleEndian.PutUint32(entry[8:], uint32(len(img.png)))
		binary.LittleEndian.PutUint32(entry[12:], uint32(offset))
		out.Write(entry[:])
		offset += len(img.png)
	}
	for _, img := range images {
		out.Write(img.png)
	}
	return os.WriteFile(path, out.Bytes(), 0o644)
}

// writeIconSet writes the images of an Apple icon set, the directory the
// iconutil command turns into an icns file.
func writeIconSet(dir string, images map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, data := range images {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// pngBytes encodes an image as PNG bytes.
func pngBytes(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return buf.Bytes(), nil
}
