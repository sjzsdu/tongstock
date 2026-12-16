//go:build windows

package dblock

import (
	"context"
	"fmt"

	"golang.org/x/sys/windows"
)

func acquire(ctx context.Context, path string, mode Mode) (*Lock, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, fmt.Errorf("打开数据锁失败: %w", err)
	}
	flags := uint32(windows.LOCKFILE_FAIL_IMMEDIATELY)
	if mode == Exclusive {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	var overlapped windows.Overlapped
	err = waitForLock(ctx, func() (bool, error) {
		err := windows.LockFileEx(handle, flags, 0, 1, 0, &overlapped)
		if err == nil {
			return true, nil
		}
		if err == windows.ERROR_LOCK_VIOLATION {
			return false, nil
		}
		return false, err
	})
	if err != nil {
		_ = windows.CloseHandle(handle)
		return nil, err
	}
	return &Lock{handle: uintptr(handle)}, nil
}

func (l *Lock) Release() {
	if l == nil || l.handle == 0 {
		return
	}
	var overlapped windows.Overlapped
	_ = windows.UnlockFileEx(windows.Handle(l.handle), 0, 1, 0, &overlapped)
	_ = windows.CloseHandle(windows.Handle(l.handle))
	l.handle = 0
}
