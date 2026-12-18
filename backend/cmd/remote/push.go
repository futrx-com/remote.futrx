package main

import (
	pushexpo "github.com/futrx-com/remote.futrx.com/internal/modules/push/integration/expo"
	pushwebpush "github.com/futrx-com/remote.futrx.com/internal/modules/push/integration/webpush"
	pushservice "github.com/futrx-com/remote.futrx.com/internal/modules/push/service"
	pushtransport "github.com/futrx-com/remote.futrx.com/internal/modules/push/transport"
)

// newPushRoutes returns the push notification routes.
func newPushRoutes(deps httpDependencies) *pushtransport.Handler {
	return pushtransport.New(deps.Services.Push, deps.Services.Presence)
}

// newPush builds the Web Push service over its store in dataDir. A deployment
// without a usable VAPID key simply has notifications switched off; it is not
// a reason to refuse to boot.
func newPush(dataDir, baseURL string) (*pushservice.Service, error) {
	return pushservice.Open(
		dataDir,
		func() (string, string, error) {
			key, err := pushwebpush.GenerateVAPIDKey()
			if err != nil {
				return "", "", err
			}
			return key.PrivateKeyBase64(), key.PublicKeyBase64(), nil
		},
		func(private, public string) (pushservice.Sender, error) {
			key, err := pushwebpush.ParseVAPIDKey(private, public)
			if err != nil {
				return nil, err
			}
			web, err := pushwebpush.NewClient(key, baseURL, pushwebpush.NewSafeHTTPClient())
			if err != nil {
				return nil, err
			}
			return pushexpo.NewClient(web, baseURL), nil
		},
	)
}
