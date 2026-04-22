package daemoninator_test

import (
	"fmt"

	daemon "github.com/deprecatedluar/luar-daemonator"
)

// Example of basic daemon lifecycle
func ExampleDaemon_basic() {
	d := daemon.New("myapp")

	// Check if already running
	if d.IsRunning() {
		fmt.Println("Already running")
		return
	}

	// Start daemon (forks current process)
	if err := d.Start(); err != nil {
		fmt.Printf("Failed to start: %v\n", err)
		return
	}

	fmt.Println("Daemon started")

	// Later, stop the daemon
	if err := d.Stop(); err != nil {
		fmt.Printf("Failed to stop: %v\n", err)
		return
	}

	fmt.Println("Daemon stopped")
}

// Example of restart
func ExampleDaemon_restart() {
	d := daemon.New("myapp")

	// Restart (stops if running, then starts fresh)
	if err := d.Restart(); err != nil {
		fmt.Printf("Failed to restart: %v\n", err)
		return
	}

	fmt.Println("Daemon restarted")
}

// Example of checking daemon status
func ExampleDaemon_status() {
	d := daemon.New("myapp")

	if d.IsRunning() {
		fmt.Println("Running")
	} else {
		fmt.Println("Not running")
	}
}
