// Package daemoninator provides foreground daemon lifecycle management.
// A kernel-held flock is the single source of truth for "is it running" -
// it cannot go stale, so there is no PID file to reconcile by hand.
package daemoninator

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	pidFilePerm         = 0644
	defaultStopTimeout  = 5 * time.Second
	defaultRestartWatch = 1 * time.Second
)

// Daemon manages daemon lifecycle: run, stop, query.
// All lock/PID file handling is internal.
type Daemon struct {
	AppName string // Used for runtime file names

	// StopTimeout bounds how long Stop waits for a graceful SIGTERM exit
	// before escalating to SIGKILL. Defaults to 5s.
	StopTimeout time.Duration

	// RestartWatch bounds how long Stop watches, after the lock is
	// confirmed released, for a supervisor re-acquiring it (i.e.
	// restarting the daemon). If it does, Stop reports an honest error
	// instead of false success. Zero disables the watch. Defaults to 1s.
	// This is a heuristic, not a proof: a supervisor slower than the
	// window is missed.
	RestartWatch time.Duration

	pidFile string
	// lockFile holds the fd for the flock acquired by Run, for the life of
	// the process. os.File has a GC finalizer that closes the fd (which
	// releases the flock) once the value becomes unreachable, so this must
	// stay referenced on the Daemon for as long as the lock should be held.
	lockFile *os.File
}

// New creates a new Daemon manager.
// Runtime files live at $XDG_RUNTIME_DIR/{appName}.* or /tmp/{appName}-{uid}.*
func New(appName string) *Daemon {
	d := &Daemon{AppName: appName, StopTimeout: defaultStopTimeout, RestartWatch: defaultRestartWatch}
	d.pidFile = d.computePIDFile()
	return d
}

// Run acquires the exclusive lock, records the PID, and runs fn with a
// context that is cancelled on SIGTERM/SIGINT. Acquiring the lock and
// running the daemon body are one operation, so there is no separate step
// to forget. The lock releases when Run returns, by any path.
func (d *Daemon) Run(fn func(context.Context) error) error {
	file, err := os.OpenFile(d.pidFile, os.O_CREATE|os.O_RDWR, pidFilePerm)
	if err != nil {
		return errors.New("failed to open runtime file: " + err.Error())
	}
	defer file.Close()

	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("daemon already running")
	}
	defer syscall.Flock(int(file.Fd()), syscall.LOCK_UN)

	if err := file.Truncate(0); err != nil {
		return errors.New("failed to truncate runtime file: " + err.Error())
	}
	if _, err := file.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0); err != nil {
		return errors.New("failed to write PID: " + err.Error())
	}

	d.lockFile = file
	defer func() { d.lockFile = nil }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(sigCh)

	go func() {
		select {
		case <-sigCh:
			cancel()
		case <-ctx.Done():
		}
	}()

	return fn(ctx)
}

// IsRunning reports whether the daemon currently holds the lock.
// Non-destructive: never truncates or writes the runtime file.
func (d *Daemon) IsRunning() bool {
	file, err := os.OpenFile(d.pidFile, os.O_RDWR, pidFilePerm)
	if err != nil {
		return false
	}
	defer file.Close()

	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return true // lock held by someone else
	}
	syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	return false
}

// PID returns the daemon's PID if it is currently running.
func (d *Daemon) PID() (int, bool) {
	if !d.IsRunning() {
		return 0, false
	}
	pid, err := d.readPID()
	if err != nil || pid == 0 {
		return 0, false
	}
	return pid, true
}

// RuntimePath returns a sibling runtime file path next to the PID file,
// e.g. RuntimePath(".sock") -> $XDG_RUNTIME_DIR/{appname}.sock
func (d *Daemon) RuntimePath(ext string) string {
	return strings.TrimSuffix(d.pidFile, ".pid") + ext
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
