package tests

import (
	"context"
	"net"
	"os/exec"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/hostports"
)

// The allocator hands out the first port that is neither reserved by another
// instance nor already listening on the host.
func TestAllocatorSkipsReservedAndListeningPorts(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	bound := listener.Addr().(*net.TCPAddr).Port
	if bound < 1024 || bound > 65535-600 {
		t.Skipf("listening port %d leaves no room to probe", bound)
	}

	allocator := hostports.New()
	got, err := allocator.Allocate(context.Background(), "127.0.0.1", bound, map[int]bool{bound + 1: true})
	if err != nil {
		t.Fatal(err)
	}
	if got == bound+1 || got < bound {
		t.Fatalf("allocated %d from %d with %d reserved", got, bound, bound+1)
	}
	if _, err := exec.LookPath("ss"); err == nil && got == bound {
		t.Fatalf("allocated %d, which is listening on the host", got)
	}
}

// A privileged or impossible preferred port starts the search at 1024, and a
// search that finds nothing says where it looked.
func TestAllocatorClampsThePreferredPortAndReportsExhaustion(t *testing.T) {
	allocator := hostports.New()
	got, err := allocator.Allocate(context.Background(), "", 80, nil)
	if err != nil || got < 1024 {
		t.Fatalf("allocate(80) = %d, %v; want a port from 1024 up", got, err)
	}
	if _, err := allocator.Allocate(context.Background(), "", 65535, map[int]bool{65535: true}); err == nil ||
		!strings.Contains(err.Error(), "no free host port near 65535") {
		t.Fatalf("allocate with every candidate reserved = %v", err)
	}
}
