package tests

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/push/integration/webpush"
)

// The VAPID subject identifies whoever runs this server to the push service.
// It is normalized when the client is built and signed into every request.
func TestNormalizeSubscriber(t *testing.T) {
	for _, test := range []struct {
		input   string
		want    string
		wantErr bool
	}{
		{input: "https://remote.example.com/", want: "https://remote.example.com"},
		{input: "mailto:ops@example.com", want: "mailto:ops@example.com"},
		{input: "ops@example.com", want: "mailto:ops@example.com"},
		{input: "", wantErr: true},
		{input: "http://remote.example.com", wantErr: true},
		{input: "https://user@remote.example.com", wantErr: true},
	} {
		t.Run(test.input, func(t *testing.T) {
			var delivered *http.Request
			client, err := webpush.NewClient(testVAPIDKey(t), test.input, doerFunc(func(request *http.Request) (*http.Response, error) {
				delivered = request
				_, _ = io.Copy(io.Discard, request.Body)
				return response(http.StatusCreated, ""), nil
			}))
			if test.wantErr {
				if err == nil {
					t.Fatalf("NewClient(%q) accepted the subject, want an error", test.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewClient(%q) error = %v", test.input, err)
			}
			if err := client.Send(context.Background(), testSubscription(t, "https://push.example.com/device"), []byte("{}"), false); err != nil {
				t.Fatalf("Send() error = %v", err)
			}
			assertVAPIDSubject(t, delivered.Header.Get("Authorization"), test.want)
		})
	}
}
