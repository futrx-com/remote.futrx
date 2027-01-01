package tests

import (
	"context"
	"errors"
	"slices"
	"testing"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/network"
)

func TestNetworkProbeReturnsEveryAddressButLoopback(t *testing.T) {
	runner := &listenersRunner{out: `{"network":{
		"lo":{"addresses":[{"family":"inet","address":"127.0.0.1"}]},
		"eth0":{"addresses":[{"family":"inet","address":"10.10.0.7"},{"family":"inet6","address":"fd42::7"}]},
		"docker0":{"addresses":[{"family":"inet","address":"172.17.0.1"}]}}}`}
	got, err := network.NewProbe(runner).Addresses(context.Background(), "project-1")
	slices.Sort(got)
	if err != nil || !slices.Equal(got, []string{"10.10.0.7", "172.17.0.1", "fd42::7"}) {
		t.Fatalf("addresses = %v, %v", got, err)
	}
	if want := []string{"query", "/1.0/instances/project-1/state"}; !slices.Equal(runner.calls[0], want) {
		t.Fatalf("command = %q", runner.calls[0])
	}
}

func TestNetworkProbeAddressFailures(t *testing.T) {
	ctx := context.Background()
	broken := network.NewProbe(&listenersRunner{err: errors.New("exit status 7"), out: "https://remote.test/private"})
	if _, err := broken.Addresses(ctx, "project-1"); err == nil {
		t.Error("addresses of a broken container")
	}
	garbled := network.NewProbe(&listenersRunner{out: "garbage"})
	if _, err := garbled.Addresses(ctx, "project-1"); err == nil {
		t.Error("addresses from garbage")
	}
	unavailable := network.NewProbe(&listenersRunner{unavailable: true})
	if _, err := unavailable.Addresses(ctx, "project-1"); !errors.Is(err, corelxd.ErrUnavailable) {
		t.Errorf("addresses without LXD = %v", err)
	}
}
