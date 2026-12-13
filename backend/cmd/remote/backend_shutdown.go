package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// backendStopper is what stopping on a signal needs from the backend host.
type backendStopper interface {
	Shutdown()
}

// stopBackendsOnSignal stops the application backends when the server is told
// to stop (SIGTERM from systemd, SIGINT from a terminal), then lets the signal
// end the process exactly as it did before.
//
// The unit runs with KillMode=process so agent runs survive a restart, which
// means systemd stops only this process. Application backends are this
// process's children too, and nothing else stops them: without this, every
// restart left the previous set running, unreachable, next to the new one.
func stopBackendsOnSignal(backends backendStopper, timeout time.Duration) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, os.Interrupt)
	go func() {
		received := <-signals
		log.Printf("applications: %s received; stopping application backends", received)
		stopBackends(backends, timeout)
		signal.Reset(received)
		if sig, ok := received.(syscall.Signal); ok {
			_ = syscall.Kill(os.Getpid(), sig)
		}
	}()
}

// stopBackends runs backends.Shutdown and waits at most timeout for it, so a
// stuck backend cannot hold the server past its service manager's stop
// timeout. Whatever is still running then is stopped by the next startup. It
// reports whether every backend stopped in time.
func stopBackends(backends backendStopper, timeout time.Duration) bool {
	done := make(chan struct{})
	go func() {
		backends.Shutdown()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		log.Printf("applications: backends did not stop within %s; the next start stops them", timeout)
		return false
	}
}
