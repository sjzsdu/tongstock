package dblock

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestMain lets the same test binary act as a lock-holding helper process.
func TestMain(m *testing.M) {
	if os.Getenv("DBLOCK_HELPER") == "1" {
		path := os.Getenv("DBLOCK_HELPER_PATH")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		lock, err := Acquire(ctx, path, Exclusive)
		if err != nil {
			fmt.Fprintln(os.Stderr, "helper acquire:", err)
			os.Exit(2)
		}
		fmt.Println("LOCKED")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		lock.Release()
		return
	}
	os.Exit(m.Run())
}

// startHelper launches a second process that holds the exclusive lock until
// the returned stdin is closed or the process is killed.
func startHelper(t *testing.T, path string) (*exec.Cmd, io.WriteCloser) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "DBLOCK_HELPER=1", "DBLOCK_HELPER_PATH="+path)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	lineCh := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(stdout).ReadString('\n')
		lineCh <- line
	}()
	select {
	case line := <-lineCh:
		if line != "LOCKED\n" {
			t.Fatalf("helper said %q, want LOCKED", line)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("helper never acquired the lock")
	}
	return cmd, stdin
}

func waitHelper(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("helper exited with %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("helper did not exit")
	}
}

func TestTwoProcessesDoNotDeadlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.lock")
	cmd, stdin := startHelper(t, path)

	// A second writer must wait rather than fail or deadlock forever.
	short, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if lock, err := Acquire(short, path, Exclusive); err == nil {
		lock.Release()
		t.Fatal("second writer acquired the lock while the first held it")
	}

	_, _ = io.WriteString(stdin, "release\n")
	_ = stdin.Close()
	waitHelper(t, cmd)

	ctx, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel2()
	lock, err := Acquire(ctx, path, Exclusive)
	if err != nil {
		t.Fatalf("after helper released: %v", err)
	}
	lock.Release()
}

func TestLockReleasedWhenProcessDies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.lock")
	cmd, _ := startHelper(t, path)
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	// A crash must not leave a stale lock that blocks the next start.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	lock, err := Acquire(ctx, path, Exclusive)
	if err != nil {
		t.Fatalf("stale lock after process death: %v", err)
	}
	lock.Release()
	_, _ = cmd.Process.Wait()
}

func TestSharedLockAllowsConcurrentReaders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.lock")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	a, err := Acquire(ctx, path, Shared)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Acquire(ctx, path, Shared)
	if err != nil {
		t.Fatalf("second shared lock: %v", err)
	}
	a.Release()
	b.Release()
}
