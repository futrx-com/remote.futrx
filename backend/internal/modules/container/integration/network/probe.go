package network

import (
	"context"
	"encoding/json"
	"fmt"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
)

// Probe tells where a container is on the network and what it reaches.
type Probe struct {
	runner corelxd.Runner
}

// containerState is the part of /1.0/instances/<n>/state with the addresses.
type containerState struct {
	Network map[string]struct {
		Addresses []struct {
			Address string `json:"address"`
		} `json:"addresses"`
	} `json:"network"`
}

// NewProbe returns a network probe backed by runner.
func NewProbe(runner corelxd.Runner) *Probe {
	return &Probe{runner: runner}
}

// Addresses returns the container's addresses on every network but loopback.
func (p *Probe) Addresses(ctx context.Context, containerName string) ([]string, error) {
	if !p.runner.Available() {
		return nil, corelxd.ErrUnavailable
	}
	raw, err := corelxd.RunWithTimeout(ctx, p.runner, queryTimeout, "query", "/1.0/instances/"+containerName+"/state")
	if err != nil {
		return nil, fmt.Errorf("read the addresses of %s: %w", containerName, err)
	}
	var state containerState
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return nil, fmt.Errorf("read the addresses of %s: %w", containerName, err)
	}
	var addresses []string
	for name, network := range state.Network {
		if name == "lo" {
			continue
		}
		for _, address := range network.Addresses {
			addresses = append(addresses, address.Address)
		}
	}
	return addresses, nil
}

// Request has the running container send a GET to url. The container's own
// curl does it, so its output is ignored and never kept whole. An error does
// not repeat url, which may be private.
func (p *Probe) Request(ctx context.Context, containerName, url string) error {
	if !p.runner.Available() {
		return corelxd.ErrUnavailable
	}
	_, err := corelxd.RunWithTimeout(corelxd.WithCaptureLimit(ctx, requestOutputLimit), p.runner, requestTimeout,
		"exec", containerName, "--", "curl", "--silent", "--output", "/dev/null", "--max-time", "10", url)
	if err != nil {
		return fmt.Errorf("send a request from %s: %w", containerName, err)
	}
	return nil
}
