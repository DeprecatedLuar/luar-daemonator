package daemoninator_test

import (
	"context"
	"fmt"

	daemon "github.com/deprecatedluar/luar-daemonator"
)

// Example of running the daemon body in the foreground.
// The service manager (or the user) is responsible for backgrounding this
// process; Run only owns the lock, PID, and signal handling.
func ExampleDaemon_basic() {
	d := daemon.New("myapp")

	err := d.Run(func(ctx context.Context) error {
		fmt.Println("Daemon running")
		<-ctx.Done() // returns on SIGTERM/SIGINT
		return nil
	})
	if err != nil {
		fmt.Printf("Failed to run: %v\n", err)
	}
}

// Example of stopping a daemon from another process.
func ExampleDaemon_stop() {
	d := daemon.New("myapp")

	if err := d.Stop(); err != nil {
		fmt.Printf("Failed to stop: %v\n", err)
		return
	}

	fmt.Println("Daemon stopped")
}

// Example of checking daemon status.
func ExampleDaemon_status() {
	d := daemon.New("myapp")

	if d.IsRunning() {
		fmt.Println("Running")
	} else {
		fmt.Println("Not running")
	}
}
