//go:build !windows

package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/sjzsdu/tongstock/pkg/config"
)

// DataLock is an advisory lock on a file beside the shared SQLite database.
// MyGo's single-instance lock keeps two desktop processes apart; this lock
// additionally marks the database as in use so a CLI writer can opt into the
// same protocol instead of racing on `database is locked`.
type DataLock struct {
	file *os.File
}

// AcquireDataLock takes an exclusive, non-blocking advisory lock. It fails
// fast instead of waiting: the caller shows a clear "already running" message.
func AcquireDataLock() (*DataLock, error) {
	dir := config.HomeDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(dir, "data.lock"), os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, fmt.Errorf("打开数据锁失败: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("另一个 TongStock 进程正在使用数据文件: %w", err)
	}
	return &DataLock{file: f}, nil
}

// Release drops the advisory lock. It is safe to call more than once.
func (l *DataLock) Release() {
	if l == nil || l.file == nil {
		return
	}
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	_ = l.file.Close()
	l.file = nil
}
