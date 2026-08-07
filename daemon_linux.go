//go:build linux

package daemoninator

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// pgrepNoMatchExitCode is the exit code pgrep returns when no process matches.
const pgrepNoMatchExitCode = 1

// Stop stops the daemon and all its children, then cleans up PID file.
// Sends SIGTERM to process tree.
// Falls back to pgrep if no PID file exists (handles manual starts).
func (d *Daemon) Stop() error {
	pid, err := d.getPID()
	if err != nil {
		return err
	}

	if pid == 0 {
		// No PID file - try finding by process name
		return d.stopByName()
	}

	// Kill process tree with SIGTERM
	if err := d.killTree(pid, syscall.SIGTERM); err != nil {
		return errors.New("failed to stop daemon: " + err.Error())
	}

	// Clean up PID file
	d.removePID()
	return nil
}

// stopByName finds and stops all processes matching AppName.
// Used when no PID file exists (manual/debug starts).
func (d *Daemon) stopByName() error {
	// Use pgrep -x for exact process name match
	cmd := exec.Command("pgrep", "-x", d.AppName)
	output, err := cmd.Output()
	if err != nil {
		// pgrep returns exit code 1 if no processes found
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == pgrepNoMatchExitCode {
			return errors.New("daemon not running")
		}
		return errors.New("failed to search for process: " + err.Error())
	}

	// Parse PIDs from output (one per line)
	pidStrs := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(pidStrs) == 0 || pidStrs[0] == "" {
		return errors.New("daemon not running")
	}

	// Kill all found processes
	var errs []error
	for _, pidStr := range pidStrs {
		pid, err := strconv.Atoi(pidStr)
		if err != nil {
			continue
		}

		if err := d.killTree(pid, syscall.SIGTERM); err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		var msg strings.Builder
		msg.WriteString("errors stopping processes")
		for _, e := range errs {
			msg.WriteString("; ")
			msg.WriteString(e.Error())
		}
		return errors.New(msg.String())
	}

	return nil
}

// killTree kills a process and all its descendants.
// Strategy:
// 1. Try process group kill (works if process used Setsid)
// 2. Fallback to recursive /proc walk to kill children
func (d *Daemon) killTree(pid int, sig syscall.Signal) error {
	// Try killing entire process group first (negative PID)
	// This works if the daemon set Setsid=true and is a session leader
	if err := syscall.Kill(-pid, sig); err == nil {
		return nil
	}

	// Fallback: recursively kill via /proc tree
	return d.killRecursive(pid, sig)
}

// killRecursive kills a process and all descendants by walking /proc.
// Kills children first (depth-first), then parent.
// Continues on individual errors, returns combined error if any failed.
func (d *Daemon) killRecursive(pid int, sig syscall.Signal) error {
	children, _ := getChildPIDs(pid)

	var errs []error

	// Kill children first (depth-first)
	for _, child := range children {
		if err := d.killRecursive(child, sig); err != nil {
			errs = append(errs, err)
		}
	}

	// Kill parent
	if err := syscall.Kill(pid, sig); err != nil && err != syscall.ESRCH {
		errs = append(errs, errors.New("failed to kill PID "+strconv.Itoa(pid)+": "+err.Error()))
	}

	if len(errs) > 0 {
		var msg strings.Builder
		msg.WriteString("errors killing process tree")
		for _, e := range errs {
			msg.WriteString("; ")
			msg.WriteString(e.Error())
		}
		return errors.New(msg.String())
	}

	return nil
}

// getChildPIDs returns all direct child PIDs of a process by reading /proc.
func getChildPIDs(ppid int) ([]int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}

	var children []int

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		// Parse PID from directory name
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}

		// Read /proc/<pid>/stat to get parent PID
		statPath := "/proc/" + strconv.Itoa(pid) + "/stat"
		data, err := os.ReadFile(statPath)
		if err != nil {
			continue
		}

		// Parse stat format: "pid (comm) state ppid ..."
		// Handle process names with spaces/parens by finding last ')'
		statStr := string(data)
		lastParen := strings.LastIndex(statStr, ")")
		if lastParen == -1 {
			continue
		}

		fields := strings.Fields(statStr[lastParen+1:])
		if len(fields) < 2 {
			continue
		}

		parentPID, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}

		if parentPID == ppid {
			children = append(children, pid)
		}
	}

	return children, nil
}
