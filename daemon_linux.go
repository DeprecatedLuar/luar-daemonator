//go:build linux

package daemoninator

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// procCommMaxLen is the kernel's truncation length for /proc/<pid>/comm.
	procCommMaxLen = 15
	// stopPollInterval is how often Stop polls for the lock to release.
	stopPollInterval = 50 * time.Millisecond
	// killVerifyTimeout bounds how long Stop waits after escalating to
	// SIGKILL before giving up.
	killVerifyTimeout = 2 * time.Second
)

// Stop signals the running daemon to exit and waits for it to release its
// lock, escalating to SIGKILL if it ignores SIGTERM. Never returns nil
// while the process is still alive, and never removes the PID file on a
// failed stop.
func (d *Daemon) Stop() error {
	pid, err := d.readPID()
	if err != nil {
		return err
	}
	if pid == 0 {
		return nil // nothing to stop
	}

	if !commMatches(pid, d.AppName) {
		// PID file is stale (process died or PID was reused by something
		// else); nothing of ours is running.
		d.removePID()
		return nil
	}

	if err := signalGroup(pid, syscall.SIGTERM); err != nil {
		return errors.New("failed to signal daemon: " + err.Error())
	}

	if d.waitForRelease(d.StopTimeout) {
		return d.confirmStopped(pid)
	}

	if err := signalGroup(pid, syscall.SIGKILL); err != nil {
		return errors.New("failed to kill daemon: " + err.Error())
	}

	if d.waitForRelease(killVerifyTimeout) {
		return d.confirmStopped(pid)
	}

	// The lock was never observed released, even after SIGKILL - either
	// PID is genuinely unkillable (rare), or something is respawning it
	// faster than we can poll (a supervisor with ~zero restart delay).
	// Either way the lock is currently held, possibly by a different PID
	// than the one we signaled, so don't assert liveness of a specific
	// PID that may already be dead.
	return errors.New("daemon did not stop: lock still held after signaling PID " + strconv.Itoa(pid))
}

// confirmStopped is called once the lock has been observed released. It
// watches for RestartWatch to see whether a supervisor re-acquires it
// (i.e. restarts the daemon) before declaring success - manager-agnostic,
// since re-acquisition of the flock is ground truth regardless of what
// relaunched the process.
func (d *Daemon) confirmStopped(pid int) error {
	if d.RestartWatch > 0 && d.waitForReacquire(d.RestartWatch) {
		return errors.New("daemon was restarted by a supervisor: PID " +
			strconv.Itoa(pid) + " was stopped, but something relaunched it - stop it there")
	}
	d.removePID()
	return nil
}

// waitForReacquire polls IsRunning for window, returning whether the lock
// was re-acquired by another process.
func (d *Daemon) waitForReacquire(window time.Duration) bool {
	deadline := time.Now().Add(window)
	for time.Now().Before(deadline) {
		if d.IsRunning() {
			return true
		}
		time.Sleep(stopPollInterval)
	}
	return d.IsRunning()
}

// waitForRelease polls IsRunning until the lock is released or timeout
// elapses, returning whether it was released.
func (d *Daemon) waitForRelease(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if !d.IsRunning() {
			return true
		}
		if time.Now().After(deadline) {
			return !d.IsRunning()
		}
		time.Sleep(stopPollInterval)
	}
}

// signalGroup sends sig to the process group led by pid, falling back to
// signaling pid directly if it is not a group leader. A foreground daemon
// (no Setsid) is a group leader only by accident of how it was launched
// (e.g. a shell background job), so the fallback is the common path, not
// an edge case - any error from the group kill, including ESRCH, must
// fall through to it rather than being read as "already delivered".
func signalGroup(pid int, sig syscall.Signal) error {
	if err := syscall.Kill(-pid, sig); err == nil {
		return nil
	}
	if err := syscall.Kill(pid, sig); err != nil && err != syscall.ESRCH {
		return err
	}
	return nil
}

// commMatches reports whether /proc/<pid>/comm matches appName, guarding
// against signaling an unrelated process that reused a stale PID.
func commMatches(pid int, appName string) bool {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm")
	if err != nil {
		return false
	}

	comm := strings.TrimSpace(string(data))
	expected := appName
	if len(expected) > procCommMaxLen {
		expected = expected[:procCommMaxLen]
	}
	return comm == expected
}
