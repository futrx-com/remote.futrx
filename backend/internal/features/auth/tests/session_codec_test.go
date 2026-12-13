package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"testing"
)

func TestSessionCodecRoundTripsWithAndWithoutSID(t *testing.T) {
	codec := service.NewSessionCodec([]byte("test-key"))

	withoutSID := codec.Sign(service.User{Email: "user@example.com", Sub: "sub-1"}, "")
	session, err := codec.Verify(withoutSID)
	if err != nil {
		t.Fatalf("verify without SID: %v", err)
	}
	if session.SID != "" {
		t.Fatalf("SID = %q, want empty", session.SID)
	}

	withSID := codec.Sign(service.User{Email: "user@example.com", Sub: "sub-1"}, "session-123")
	session, err = codec.Verify(withSID)
	if err != nil {
		t.Fatalf("verify with SID: %v", err)
	}
	if session.SID != "session-123" {
		t.Fatalf("SID = %q, want %q", session.SID, "session-123")
	}
}
