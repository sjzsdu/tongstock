// Package dblock coordinates access to the shared TongStock SQLite file
// across processes. Both the CLI and the MyGo desktop app use the same lock
// protocol so a writer in one process never races a writer in the other.
//
// Concurrency contract:
//   - reads are lock-free and rely on SQLite's own reader locking plus the
//     5s busy_timeout already configured in pkg/storage;
//   - writes take the exclusive lock before opening a transaction and hold it
//     until the write finishes, so two writers serialize instead of raising
//     `database is locked`;
//   - the OS releases the lock automatically when the process dies, so a
//     crash or power loss can never leave a stale lock that blocks startup.
package dblock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sjzsdu/tongstock/pkg/config"
)

// Mode selects the kind of advisory lock.
type Mode int

const (
	// Exclusive serializes writers.
	Exclusive Mode = iota
	// Shared allows concurrent readers (kept for callers that batch reads).
	Shared
)

// Lock is a held OS lock. Release is safe to call more than once.
type Lock struct {
	file *os.File
	// handle is used on Windows; unix leaves it zero.
	handle uintptr
}

// DefaultPath is the lock file beside the shared SQLite database.
func DefaultPath() string {
	return filepath.Join(config.HomeDir(), "data.lock")
}

// Acquire waits for the lock at path until ctx is done. A non-nil error means
// the caller must not touch the database.
func Acquire(ctx context.Context, path string, mode Mode) (*Lock, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if path == "" {
		return nil, errors.New("dblock: empty path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, fmt.Errorf("创建数据锁目录失败: %w", err)
	}
	return acquire(ctx, path, mode)
}

// retryWait is the poll interval for a contended lock.
const retryWait = 20 * time.Millisecond

// waitForLock applies the same bounded retry loop on both platforms.
func waitForLock(ctx context.Context, try func() (bool, error)) error {
	for {
		ok, err := try()
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(retryWait):
		}
	}
}
