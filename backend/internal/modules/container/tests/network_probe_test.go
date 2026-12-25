package tests

import (
	"context"
	"errors"
	"slices"
	"strings"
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

func TestNetworkProbeSendsARequestFromTheContainer(t *testing.T) {
	const url = "https://remote.test/vault-gateway/private/"
	runner := &listenersRunner{out: "404\n"}
	got, err := network.NewProbe(runner).RequestStatus(context.Background(), "project-1", url)
	if err != nil || got != 404 {
		t.Fatalf("status = %d, %v", got, err)
	}
	call := runner.calls[0]
	if !slices.Equal(call[:4], []string{"exec", "project-1", "--", "curl"}) || call[len(call)-1] != url {
		t.Fatalf("command = %q", call)
	}
}

func TestNetworkProbeFailuresKeepTheAddressPrivate(t *testing.T) {
	ctx := context.Background()
	broken := network.NewProbe(&listenersRunner{err: errors.New("exit status 7"), out: "https://remote.test/private"})
	if _, err := broken.RequestStatus(ctx, "project-1", "https://remote.test/private"); err == nil || strings.Contains(err.Error(), "private") {
		t.Errorf("failed request = %v", err)
	}
	if _, err := broken.Addresses(ctx, "project-1"); err == nil {
		t.Error("addresses of a broken container")
	}
	garbled := network.NewProbe(&listenersRunner{out: "garbage"})
	if _, err := garbled.Addresses(ctx, "project-1"); err == nil {
		t.Error("addresses from garbage")
	}
	if _, err := garbled.RequestStatus(ctx, "project-1", "https://remote.test"); err == nil {
		t.Error("a status from garbage")
	}
	unavailable := network.NewProbe(&listenersRunner{unavailable: true})
	if _, err := unavailable.Addresses(ctx, "project-1"); !errors.Is(err, corelxd.ErrUnavailable) {
		t.Errorf("addresses without LXD = %v", err)
	}
	if _, err := unavailable.RequestStatus(ctx, "project-1", "https://remote.test"); !errors.Is(err, corelxd.ErrUnavailable) {
		t.Errorf("a request without LXD = %v", err)
	}
}
