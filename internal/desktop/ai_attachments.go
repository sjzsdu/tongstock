package desktop

// The pictures the user gives the assistant.
//
// A picture is saved under the app's own folder and the conversation
// keeps the path of it: a conversation opened again still shows the
// picture, and the model still sees it. The bytes themselves never go
// into the conversation store — only where they are.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/llm"
	"github.com/sjzsdu/tongstock/pkg/config"
)

// maxAttachmentBytes is how big a picture may be: the model takes it as
// a data URL inside the request, and a huge one makes the request heavy.
const maxAttachmentBytes = 8 << 20

// attachmentDir is where the pictures are kept.
func attachmentDir() string {
	return filepath.Join(config.HomeDir(), "attachments")
}

// saveAttachment writes a picture under the app's folder and returns the
// path it was saved in.
func saveAttachment(data []byte, name string) (string, error) {
	if len(data) == 0 {
		return "", errors.New("图片是空的")
	}
	if len(data) > maxAttachmentBytes {
		return "", fmt.Errorf("图片太大（%.1f MB）", float64(len(data))/(1<<20))
	}
	dir := attachmentDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("%d%s", time.Now().UnixNano(), attachmentExt(name)))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// readAttachment reads a picture back, as the model reads it.
func readAttachment(path string) (llm.Image, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return llm.Image{}, err
	}
	if len(data) == 0 {
		return llm.Image{}, errors.New("图片是空的")
	}
	return llm.Image{Mime: attachmentMime(path), Data: data}, nil
}

// isImageFile says whether a file the user dropped is a picture the
// model could read.
func isImageFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return true
	default:
		return false
	}
}

// attachmentExt is the extension a picture is kept with: the one it
// came with, and png when it came without one.
func attachmentExt(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return ext
	default:
		return ".png"
	}
}

// attachmentMime is the type of a picture, as the model is told.
func attachmentMime(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	default:
		return "image/png"
	}
}
