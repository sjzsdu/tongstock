//go:build windows

package desktop

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/sjzsdu/tongstock/pkg/config"
)

// DataLock on Windows uses an exclusive-create sentinel file. Windows lacks a
// portable flock in the standard library; the sentinel is sufficient for the
// MyGo single-instance desktop case and is released on clean exit.
type DataLock struct {
	path string
}

// AcquireDataLock takes the desktop data lock.
func AcquireDataLock() (*DataLock, error) {
	dir := config.HomeDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	path := filepath.Join(dir, "data.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("另一个 TongStock 进程正在使用数据文件: %w", err)
	}
	_ = f.Close()
	return &DataLock{path: path}, nil
}

// Release drops the sentinel.
func (l *DataLock) Release() {
	if l == nil || l.path == "" {
		return
	}
	_ = os.Remove(l.path)
	l.path = ""
}
