package tests

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
)

func TestApplicationWebPortsStayPrivateToShareLinks(t *testing.T) {
	protected := map[int]bool{8400: true}
	svc := service.New(nil, nil, service.WithProtectedPort(func(port int) bool { return protected[port] }))
	if err := svc.ShareablePort(8400); err != projectshare.ErrPortNotShareable {
		t.Fatalf("web port: %v", err)
	}
	if err := svc.ShareablePort(3000); err != nil {
		t.Fatalf("dev port: %v", err)
	}
	protected[3000] = true
	if err := svc.ShareablePort(3000); err != projectshare.ErrPortNotShareable {
		t.Fatalf("new web port: %v", err)
	}
}
