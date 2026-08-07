# luar-daemonator

Foreground daemon lifecycle: single-instance enforcement, signal handling,
graceful shutdown, and knowing reliably whether the daemon is running.

Backgrounding is not this library's job. The daemon runs in the
foreground; the service manager (or the user, via `systemd-run`, a unit
file, or `&`) backgrounds it. This follows `daemon(7)` new-style daemon
guidance: don't fork, don't setsid, don't detach stdio.

## Installation

```bash
go get github.com/deprecatedluar/luar-daemonator
```

## API

```go
d := daemon.New("myapp")

d.Run(fn func(context.Context) error) error  // acquire lock, run fn, release on return
d.Stop() error                                // signal, wait, escalate, verify (Linux only)
d.IsRunning() bool                            // non-destructive lock probe
d.PID() (int, bool)                           // PID of the running daemon, if any
d.RuntimePath(ext string) string              // sibling runtime file, e.g. ".sock"

d.StopTimeout    // how long Stop waits for graceful exit before SIGKILL (default 5s)
d.RestartWatch   // how long Stop watches for a supervisor restart before
                 // declaring success (default 1s, zero disables)
```

## Usage

```go
package main

import (
    "context"
    daemon "github.com/deprecatedluar/luar-daemonator"
)

func main() {
    d := daemon.New("myapp")

    err := d.Run(func(ctx context.Context) error {
        // daemon body; ctx is cancelled on SIGTERM/SIGINT
        <-ctx.Done()
        return nil
    })
    if err != nil {
        // "daemon already running" if a second instance was started
    }
}
```

Stop it from another process:

```go
d := daemon.New("myapp")
d.Stop()
```

**Keep the `Daemon` value returned by `New` alive for the lifetime of the
call to `Run`.** Go's `os.File` finalizer closes the lock's file descriptor
(releasing the flock) once the value becomes unreachable; `Run` holds the
file on the `Daemon` struct itself, so as long as you don't discard `d`
before `Run` returns, this is automatic.

## How It Works

- A kernel-held `flock(LOCK_EX|LOCK_NB)` on the runtime file is the single
  source of truth for "is it running" - it cannot go stale, since the
  kernel releases it on any process death, including `kill -9`.
- `Run` acquires the lock, writes the PID (for `Stop`/`PID` to read, not
  for correctness), installs SIGTERM/SIGINT handling that cancels the
  passed context, runs your function, and releases the lock when it
  returns - by any path.
- `Stop` verifies `/proc/<pid>/comm` matches the app name before signaling
  anything, SIGTERMs the process group (falling back to the bare PID if
  the daemon isn't a group leader, which foreground daemons never are by
  default), polls the lock up to `StopTimeout`, and escalates to SIGKILL
  if the process ignores it. Once the lock is released, it watches for
  `RestartWatch` in case a supervisor relaunches the daemon, and reports
  that honestly instead of false success. It never returns nil while the
  daemon is alive, and never deletes state on a failed stop.
- Linux only for `Stop`; `IsRunning`/`Run`/`PID`/`RuntimePath` work
  wherever `flock` and signals are available. macOS/Windows `Stop` return
  an explicit "not implemented" error rather than silently no-op'ing.
