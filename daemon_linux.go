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
		d.removePID()
		return nil
	}

	if err := signalGroup(pid, syscall.SIGKILL); err != nil {
		return errors.New("failed to kill daemon: " + err.Error())
	}

	if d.waitForRelease(killVerifyTimeout) {
		d.removePID()
		return nil
	}

	return errors.New("daemon did not stop: PID " + strconv.Itoa(pid) + " still alive")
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
// signaling pid directly if it is not a group leader.
func signalGroup(pid int, sig syscall.Signal) error {
	err := syscall.Kill(-pid, sig)
	if err == nil || err == syscall.ESRCH {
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
