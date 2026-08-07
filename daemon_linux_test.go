//go:build linux

package daemoninator

import "testing"

// Stop's signal-delivery and RestartWatch behavior are exercised with real
// external binaries (see manual verification in implementation-history.md)
// rather than in-process here: Stop's commMatches safety check compares
// /proc/<pid>/comm against AppName, and inside a `go test` binary that
// comm is always the test binary's own name (e.g. "daemoninator.test"),
// never the AppName under test - so a self-signaled in-process Stop would
// only be testing that the safety check correctly refuses to signal an
// unrelated process, not the signal-delivery path itself.

func TestStopOnAlreadyDeadDaemon(t *testing.T) {
	d := New("test-stop-dead")
	defer d.removePID()

	if err := d.Stop(); err != nil {
		t.Errorf("expected Stop() on non-running daemon to be nil, got %v", err)
	}
}
