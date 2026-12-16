//go:build !windows

package dblock

import (
	"context"
	"fmt"
	"os"
	"syscall"
)

func acquire(ctx context.Context, path string, mode Mode) (*Lock, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return nil, fmt.Errorf("打开数据锁失败: %w", err)
	}
	flag := syscall.LOCK_EX
	if mode == Shared {
		flag = syscall.LOCK_SH
	}
	err = waitForLock(ctx, func() (bool, error) {
		err := syscall.Flock(int(f.Fd()), flag|syscall.LOCK_NB)
		if err == nil {
			return true, nil
		}
		if err == syscall.EWOULDBLOCK || err == syscall.EAGAIN {
			return false, nil
		}
		return false, err
	})
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &Lock{file: f}, nil
}

func (l *Lock) Release() {
	if l == nil || l.file == nil {
		return
	}
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	_ = l.file.Close()
	l.file = nil
}
