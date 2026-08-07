package daemoninator

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	d := New("test")
	if d.AppName != "test" {
		t.Errorf("expected AppName=test, got %s", d.AppName)
	}
	if d.pidFile == "" {
		t.Error("pidFile not set")
	}
}

func TestPIDFilePath(t *testing.T) {
	// Test XDG_RUNTIME_DIR path
	os.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	d := New("test")
	expected := "/run/user/1000/test.pid"
	if d.pidFile != expected {
		t.Errorf("expected %s, got %s", expected, d.pidFile)
	}

	// Test fallback path
	os.Unsetenv("XDG_RUNTIME_DIR")
	d = New("test")
	// Just verify it contains /tmp and .pid
	if d.pidFile[:5] != "/tmp/" || d.pidFile[len(d.pidFile)-4:] != ".pid" {
		t.Errorf("unexpected fallback path: %s", d.pidFile)
	}
}

func TestRuntimePath(t *testing.T) {
	os.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	defer os.Unsetenv("XDG_RUNTIME_DIR")

	d := New("test")
	expected := "/run/user/1000/test.sock"
	if got := d.RuntimePath(".sock"); got != expected {
		t.Errorf("expected %s, got %s", expected, got)
	}
}

func TestIsRunningNotRunning(t *testing.T) {
	d := New("test-notrunning")
	defer d.removePID()

	if d.IsRunning() {
		t.Error("expected IsRunning()=false for non-existent daemon")
	}
}

func TestRunHoldsLockUntilReturn(t *testing.T) {
	d := New("test-run-lock")
	defer d.removePID()

	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)

	go func() {
		done <- d.Run(func(ctx context.Context) error {
			close(started)
			<-release
			return nil
		})
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Run never invoked fn")
	}

	if !d.IsRunning() {
		t.Error("expected IsRunning()=true while Run is active")
	}

	pid, ok := d.PID()
	if !ok || pid != os.Getpid() {
		t.Errorf("expected PID()=(%d,true), got (%d,%v)", os.Getpid(), pid, ok)
	}

	close(release)

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run never returned")
	}

	if d.IsRunning() {
		t.Error("expected IsRunning()=false after Run returns")
	}
}

func TestRunRejectsSecondInstance(t *testing.T) {
	d := New("test-run-second")
	defer d.removePID()

	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)

	go func() {
		done <- d.Run(func(ctx context.Context) error {
			close(started)
			<-release
			return nil
		})
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Run never invoked fn")
	}

	second := New("test-run-second")
	if err := second.Run(func(ctx context.Context) error { return nil }); err == nil {
		t.Error("expected second Run to fail while first holds the lock")
	}

	close(release)
	<-done
}
