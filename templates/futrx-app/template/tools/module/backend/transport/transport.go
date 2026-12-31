// Package transport connects the zz items addresses to the service.
package transport

import (
	"net/http"

	"app/internal/core/httpapi"
	"app/internal/modules/zzitems/service"
	"app/internal/modules/zzitems/types"
)

// Connect adds the addresses.
func Connect(routes *httpapi.Routes, service *service.Service) {
	routes.Get("/api/zz-items", func(r *http.Request) (any, error) { return service.List(r.Context()) })
	routes.Get("/api/zz-items/{id}", func(r *http.Request) (any, error) { return service.Find(r.Context(), r.PathValue("id")) })
	routes.Post("/api/zz-items", func(r *http.Request) (any, error) {
		var added types.New
		if err := httpapi.Read(r, &added); err != nil {
			return nil, err
		}
		return service.Add(r.Context(), added)
	})
	routes.Put("/api/zz-items/{id}", func(r *http.Request) (any, error) {
		var draft types.Draft
		if err := httpapi.Read(r, &draft); err != nil {
			return nil, err
		}
		return service.Change(r.Context(), r.PathValue("id"), draft)
	})
	routes.Delete("/api/zz-items/{id}", func(r *http.Request) (any, error) {
		return nil, service.Delete(r.Context(), r.PathValue("id"))
	})
}
