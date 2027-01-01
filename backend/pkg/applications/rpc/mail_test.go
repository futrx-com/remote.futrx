package rpc

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
)

func TestMailCallbackRoundTrip(t *testing.T) {
	input := applications.MailRequest{
		Action: "send", Account: "office", Revision: "r1",
		Recipients: []string{"reader@example.test"}, Raw: []byte("body"),
	}
	output := applications.MailResult{Saved: true}
	deadline := time.Now().Add(time.Minute)
	host := &mailServer{ctx: context.Background(), mail: applications.MailFunc(
		func(ctx context.Context, in applications.MailRequest) (applications.MailResult, error) {
			got, ok := ctx.Deadline()
			if !ok || !got.Equal(deadline) || !reflect.DeepEqual(in, input) {
				t.Errorf("callback received deadline %s, input %#v", got, in)
			}
			return output, nil
		},
	)}
	client, closeClient := rpcClientFor(t, host)
	defer closeClient()
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	got, err := (&mailClient{client: client}).Do(ctx, input)
	if err != nil || !reflect.DeepEqual(got, output) {
		t.Fatalf("mail response = %#v, %v", got, err)
	}
	cancel()
	if _, err := (&mailClient{client: client}).Do(ctx, input); !errors.Is(err, context.Canceled) {
		t.Fatalf("already cancelled = %v", err)
	}
}

func TestMailCallbackNeverForwardsFailedResults(t *testing.T) {
	for _, action := range []string{"panic", "error", "expired"} {
		t.Run(action, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if action == "expired" {
				cancel()
			}
			server := &mailServer{ctx: ctx, mail: applications.MailFunc(
				func(context.Context, applications.MailRequest) (applications.MailResult, error) {
					switch action {
					case "expired":
						t.Error("expired callback reached provider")
					case "panic":
						panic("sensitive provider details")
					}
					return applications.MailResult{Saved: true}, errors.New("sensitive provider details")
				},
			)}
			var reply applications.MailResult
			if err := server.Do(MailArgs{}, &reply); err != applications.ErrMailUnavailable || reply.Saved {
				t.Fatalf("returned private result %#v, %v", reply, err)
			}
		})
	}
}
