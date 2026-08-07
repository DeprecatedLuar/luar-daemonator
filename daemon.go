// Package daemoninator provides automatic daemon lifecycle management.
// Simple API: Start(), Stop(), Restart(), IsRunning()
// Handles forking, PID files, and process tree termination internally.
package daemoninator

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
)

const (
	pidFilePerm    = 0644
	devNullPath    = "/dev/null"
	signalExists   = syscall.Signal(0) // probe signal: no-op, just checks process existence
	maxSymlinkHops = 255               // prevent infinite loops on circular symlinks
)

// Daemon manages daemon lifecycle: start, stop, restart.
// All PID file handling is internal.
type Daemon struct {
	AppName string // Used for PID file name
	pidFile string // Computed PID file path (internal)
}

// New creates a new Daemon manager.
// PID file: $XDG_RUNTIME_DIR/{appName}.pid or /tmp/{appName}-{uid}.pid
func New(appName string) *Daemon {
	d := &Daemon{AppName: appName}
	d.pidFile = d.computePIDFile()
	return d
}

// IsRunning checks if the daemon is currently running.
func (d *Daemon) IsRunning() bool {
	pid, _ := d.getPID()
	return pid > 0
}

// computePIDFile returns the PID file path.
// Uses XDG_RUNTIME_DIR (/run/user/<uid>), falls back to /tmp.
func (d *Daemon) computePIDFile() string {
	pidFileName := d.AppName + ".pid"

	if xdgRuntime := os.Getenv("XDG_RUNTIME_DIR"); xdgRuntime != "" {
		return xdgRuntime + "/" + pidFileName
	}

	return "/tmp/" + d.AppName + "-" + strconv.Itoa(os.Getuid()) + ".pid"
}

// writePID writes PID to file
func (d *Daemon) writePID(pid int) error {
	pidStr := strconv.Itoa(pid)
	if err := os.WriteFile(d.pidFile, []byte(pidStr), pidFilePerm); err != nil {
		return errors.New("failed to write PID file: " + err.Error())
	}
	return nil
}

// readPID reads PID from file without validation
func (d *Daemon) readPID() (int, error) {
	data, err := os.ReadFile(d.pidFile)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, errors.New("failed to read PID file: " + err.Error())
	}

	pidStr := strings.TrimSpace(string(data))
	pid, err := strconv.Atoi(pidStr)
	if err != nil {
		return 0, errors.New("invalid PID in file: " + err.Error())
	}

	return pid, nil
}

// removePID deletes PID file
func (d *Daemon) removePID() error {
	if err := os.Remove(d.pidFile); err != nil && !os.IsNotExist(err) {
		return errors.New("failed to remove PID file: " + err.Error())
	}
	return nil
}

// getPID reads and validates PID, auto-cleans stale files
func (d *Daemon) getPID() (int, error) {
	pid, err := d.readPID()
	if err != nil {
		return 0, err
	}

	if pid == 0 {
		return 0, nil
	}

	// Validate process is alive
	if err := syscall.Kill(pid, signalExists); err != nil {
		// Process dead, clean up stale PID
		d.removePID()
		return 0, nil
	}

	return pid, nil
}

// Start forks the current process as a daemon.
// Returns error if already running or fork fails.
func (d *Daemon) Start() error {
	// Check if already running
	if d.IsRunning() {
		return errors.New("daemon already running")
	}

	// Clean up any stale PID file
	d.removePID()

	// Get current executable path and resolve symlinks
	executable, err := os.Executable()
	if err != nil {
		return errors.New("failed to get executable path: " + err.Error())
	}

	executable, err = evalSymlinks(executable)
	if err != nil {
		return errors.New("failed to resolve executable path: " + err.Error())
	}

	// Open /dev/null for stdin/stdout/stderr redirection
	devNull, err := os.OpenFile(devNullPath, os.O_RDWR, 0)
	if err != nil {
		return errors.New("failed to open /dev/null: " + err.Error())
	}
	defer devNull.Close()

	// Set up process attributes for daemonization
	attr := &syscall.ProcAttr{
		Dir:   "/",
		Env:   os.Environ(),
		Files: []uintptr{devNull.Fd(), devNull.Fd(), devNull.Fd()},
		Sys:   &syscall.SysProcAttr{Setsid: true}, // Detach from terminal
	}

	// Fork and exec in background
	pid, err := syscall.ForkExec(executable, []string{executable}, attr)
	if err != nil {
		return errors.New("failed to fork daemon: " + err.Error())
	}

	// Write PID file
	if err := d.writePID(pid); err != nil {
		return errors.New("failed to write PID file: " + err.Error())
	}

	return nil
}

// Restart stops the daemon if running, then starts it again.
func (d *Daemon) Restart() error {
	// Stop if running (ignore error if not running)
	if d.IsRunning() {
		if err := d.Stop(); err != nil {
			return errors.New("failed to stop during restart: " + err.Error())
		}
	}

	// Start fresh
	return d.Start()
}

// evalSymlinks resolves symlinks in a path (replaces filepath.EvalSymlinks)
func evalSymlinks(path string) (string, error) {
	for i := 0; i < maxSymlinkHops; i++ {
		info, err := os.Lstat(path)
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return path, nil
		}
		path, err = os.Readlink(path)
		if err != nil {
			return "", err
		}
	}
	return "", errors.New("too many symlinks")
}
