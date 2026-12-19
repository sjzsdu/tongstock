package desktop

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/dblock"
)

// TestTheWriteGivesUpWhenTheDataLockIsHeld checks the lock the CLI
// writers take: a write that cannot take it says that it waited for the
// lock, instead of writing beside the other writer.
func TestTheWriteGivesUpWhenTheDataLockIsHeld(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)

	// The CLI holds this lock in another process; here the same lock
	// file stands for it.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	held, err := dblock.Acquire(ctx, dblock.DefaultPath(), dblock.Exclusive)
	if err != nil {
		t.Skipf("the data lock is held by another process: %v", err)
	}
	defer held.Release()

	// The wait is over before the write starts, as it is when the lock
	// does not come free in time.
	waited, stop := context.WithCancel(context.Background())
	stop()

	err = facade.withWriteLock(waited, func() error { return nil })
	if err == nil {
		t.Fatal("the write went through without the data lock")
	}
	if !strings.Contains(err.Error(), "等待数据文件锁超时") {
		t.Fatalf("the write does not say that it waited for the data lock: %v", err)
	}
}
