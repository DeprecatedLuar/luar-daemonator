//go:build darwin

package daemoninator

import "errors"

// Stop is not implemented on macOS
func (d *Daemon) Stop() error {
	return errors.New("Stop() not implemented on macOS")
}
