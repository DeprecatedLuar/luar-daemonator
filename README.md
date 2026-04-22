# luar-daemonator

Daemon lifecycle management. Forks current process, manages PID files, kills process trees.

## Installation

```bash
go get github.com/deprecatedluar/luar-daemonator
```


## API

```go
d := daemon.New("myapp")

d.Start()       // Fork current process as daemon
d.Stop()        // Kill daemon + children
d.Restart()     // Stop then start
d.IsRunning()   // Check if running
```

## Usage

```go
package main

import daemon "github.com/deprecatedluar/luar-daemonator"

func main() {
    d := daemon.New("myapp")

    if d.IsRunning() {
        return
    }

    d.Start()
}
```

Stop it:

```go
d := daemon.New("myapp")
d.Stop()
```

## How It Works

- `Start()` forks current executable, detaches, writes PID file
- `Stop()` kills process + all children via process group or /proc walk
- PID files auto-managed internally
- Linux only (macOS/Windows stubs return error)

