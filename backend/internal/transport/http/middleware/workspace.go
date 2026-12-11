package httpmiddleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

type WorkspaceChatGetter interface {
	Get(context.Context, chat.ID) (chat.Meta, error)
}

// Workspace guards transport-owned filesystem and PTY entry points after the
// authenticated middleware has attached the actor, before any I/O or upgrade.
type Workspace struct {
	Access *workspaceaccessservice.Service
	Chats  WorkspaceChatGetter
}

func (m Workspace) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capability, id := workspaceTarget(r)
		if capability == "" {
			next.ServeHTTP(w, r)
			return
		}
		projectID := ""
		if id != "" {
			if m.Chats == nil {
				http.Error(w, "workspace unavailable", http.StatusServiceUnavailable)
				return
			}
			meta, err := m.Chats.Get(r.Context(), chat.ID(id))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			projectID = string(meta.ProjectID)
		}
		if err := m.Access.RequireTool(r.Context(), capability, projectID); err != nil {
			http.Error(w, "workspace access denied", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func workspaceTarget(r *http.Request) (string, string) {
	p := r.URL.Path
	if strings.HasPrefix(p, "/api/chats/") {
		parts := strings.SplitN(strings.TrimPrefix(p, "/api/chats/"), "/", 2)
		if len(parts) == 2 {
			if parts[1] == "media-open" || parts[1] == "files" || strings.HasPrefix(parts[1], "files/") {
				return workspaceaccess.Files, parts[0]
			}
		}
	}
	return "", ""
}
