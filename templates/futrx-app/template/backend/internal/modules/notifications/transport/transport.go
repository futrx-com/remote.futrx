// Package transport connects the notification addresses to the service.
package transport

import (
	"net/http"

	"app/internal/core/httpapi"
	"app/internal/modules/notifications/service"
	"app/internal/modules/notifications/types"
)

type endpointBody struct {
	Endpoint string `json:"endpoint"`
}

// Connect adds the addresses.
func Connect(routes *httpapi.Routes, service *service.Service, appName string) {
	routes.Private("/api/notifications", func(*http.Request) (any, error) {
		return map[string]string{"publicKey": service.PublicKey()}, nil
	})
	routes.Post("/api/notifications/subscribe", func(r *http.Request) (any, error) {
		var body struct {
			Endpoint       string     `json:"endpoint"`
			ExpirationTime *float64   `json:"expirationTime"` // Browsers send it along. It is not used.
			Keys           types.Keys `json:"keys"`
		}
		if err := httpapi.Read(r, &body); err != nil {
			return nil, err
		}
		return nil, service.Subscribe(types.Device{Endpoint: body.Endpoint, Keys: body.Keys})
	})
	onEndpoint := func(path string, act func(r *http.Request, endpoint string) (any, error)) {
		routes.Post(path, func(r *http.Request) (any, error) {
			var body endpointBody
			if err := httpapi.Read(r, &body); err != nil {
				return nil, err
			}
			return act(r, body.Endpoint)
		})
	}
	onEndpoint("/api/notifications/unsubscribe", func(_ *http.Request, endpoint string) (any, error) {
		return nil, service.Unsubscribe(endpoint)
	})
	onEndpoint("/api/notifications/known", func(_ *http.Request, endpoint string) (any, error) {
		return map[string]bool{"known": service.Knows(endpoint)}, nil
	})
	onEndpoint("/api/notifications/test", func(r *http.Request, endpoint string) (any, error) {
		return nil, service.Test(r.Context(), endpoint, appName)
	})
}
