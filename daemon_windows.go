//go:build windows

package daemoninator

import "errors"

// Stop is not implemented on Windows
func (d *Daemon) Stop() error {
	return errors.New("Stop() not implemented on Windows")
}
