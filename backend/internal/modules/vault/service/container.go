package service

import (
	"context"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// containers tells which project's container a request comes from. Asking the
// container runtime is slow, so the answer is kept for a moment.
type containers struct {
	lookup func(ctx context.Context, id vault.ProjectID) ([]string, error)
	now    func() time.Time

	mu    sync.Mutex
	known map[vault.ProjectID]*containerAddresses
	// reached holds the projects whose container's request has arrived here.
	reached map[vault.ProjectID]bool
}

// containerAddresses are one container's network addresses. Its lock is held
// during a lookup, so that many requests at once cause only one.
type containerAddresses struct {
	mu        sync.Mutex
	addresses []netip.Addr
	at        time.Time
}

// owns reports whether clientIP is an address of the project's container.
func (c *containers) owns(ctx context.Context, id vault.ProjectID, clientIP string) (bool, error) {
	client, err := netip.ParseAddr(clientIP)
	if err != nil {
		return false, nil
	}
	client = client.Unmap()
	c.mu.Lock()
	container := c.known[id]
	if container == nil {
		container = &containerAddresses{}
		c.known[id] = container
	}
	c.mu.Unlock()

	container.mu.Lock()
	defer container.mu.Unlock()
	age := c.now().Sub(container.at)
	known := slices.Contains(container.addresses, client)
	if !container.at.IsZero() && (known && age < vault.ContainerAddressTTL || !known && age < vault.ContainerAddressRetry) {
		return known, nil
	}
	found, err := c.lookup(ctx, id)
	if err != nil {
		return false, err
	}
	container.addresses, container.at = nil, c.now()
	for _, text := range found {
		if address, err := netip.ParseAddr(text); err == nil {
			container.addresses = append(container.addresses, address.Unmap())
		}
	}
	return slices.Contains(container.addresses, client), nil
}

// arrived records that a request came from the project's own container.
func (c *containers) arrived(id vault.ProjectID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reached[id] = true
}

// hasArrived reports whether one ever did since the server started.
func (c *containers) hasArrived(id vault.ProjectID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reached[id]
}

// forget drops what is known about a deleted project's container.
func (c *containers) forget(id vault.ProjectID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.known, id)
	delete(c.reached, id)
}
