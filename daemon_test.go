package daemoninator

import (
	"os"
	"syscall"
	"testing"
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

func TestIsRunningNotRunning(t *testing.T) {
	d := New("test-notrunning")
	defer d.removePID()

	if d.IsRunning() {
		t.Error("expected IsRunning()=false for non-existent daemon")
	}
}

func TestIsRunningWithStalePID(t *testing.T) {
	d := New("test-stale")
	defer d.removePID()

	// Write a stale PID (unlikely to exist)
	d.writePID(999999)

	if d.IsRunning() {
		t.Error("expected IsRunning()=false for stale PID")
	}

	// Verify PID file was auto-cleaned
	if _, err := os.Stat(d.pidFile); !os.IsNotExist(err) {
		t.Error("stale PID file should be removed")
	}
}

func TestIsRunningWithValidPID(t *testing.T) {
	d := New("test-valid")
	defer d.removePID()

	// Write our own PID (this process is running)
	d.writePID(syscall.Getpid())

	if !d.IsRunning() {
		t.Error("expected IsRunning()=true for valid PID")
	}
}
