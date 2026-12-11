package transport

// Resumable uploads through the tus protocol (https://tus.io):
//
//  1. The client POSTs to /api/uploads with Upload-Length and Upload-Metadata
//     (chatId and filename, base64 as tus specifies). The upload gate runs
//     here, and the server answers with the new upload's URL in Location.
//  2. The client PATCHes that URL with each chunk and its Upload-Offset until
//     the bytes reach Upload-Length.
//  3. tus reports the finished upload, and the service moves it from the
//     upload folder into the chat's uploads folder.

import (
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/service"
	"github.com/tus/tusd/v2/pkg/filestore"
	tusd "github.com/tus/tusd/v2/pkg/handler"
)

// uploads serves the tus protocol over the service's upload folder and hands
// every finished upload to the service.
type uploads struct {
	tus    *tusd.UnroutedHandler
	files  *service.Service
	config Config
}

// newUploads builds the tus handler over the service's upload folder and
// limit, and starts consuming its finished and terminated uploads.
func newUploads(files *service.Service, config Config) (*uploads, error) {
	composer := tusd.NewStoreComposer()
	filestore.New(files.UploadDir()).UseIn(composer)
	tus, err := tusd.NewUnroutedHandler(tusd.Config{
		BasePath:                workspacefiles.UploadsBasePath,
		StoreComposer:           composer,
		MaxSize:                 files.UploadMaxBytes(),
		NotifyCompleteUploads:   true,
		NotifyTerminatedUploads: true,
		RespectForwardedHeaders: true,
	})
	if err != nil {
		return nil, fmt.Errorf("tusd handler: %w", err)
	}
	u := &uploads{tus: tus, files: files, config: config}
	go u.drainCompletions(tus.CompleteUploads)
	go u.drainTerminations(tus.TerminatedUploads)
	return u, nil
}

// registerRoutes mounts the tus collection and every upload under it. tusd
// takes the upload ID from whatever path it sees, so the prefix is stripped
// first; without that every PATCH would miss.
func (u *uploads) registerRoutes(mux *http.ServeMux) {
	handler := http.StripPrefix(workspacefiles.UploadsRoute, u.tus.Middleware(http.HandlerFunc(u.dispatch)))
	mux.Handle(workspacefiles.UploadsRoute, handler)
	mux.Handle(workspacefiles.UploadsBasePath, handler)
}

// dispatch routes one tus request, after the tus middleware has answered
// OPTIONS and checked the protocol version, to its method.
//
// A POST, which creates an upload, names its chat in Upload-Metadata and must
// pass the upload gate, which is then audited. PATCH, HEAD, GET, and DELETE
// are not gated again: they need the random upload ID only the creator was
// given. A membership change does not stop an upload already in flight, which
// is acceptable for the minutes an upload takes.
func (u *uploads) dispatch(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		chatID := chatIDFromUploadMetadata(r.Header.Get("Upload-Metadata"))
		if chatID == "" {
			coretransport.SendErr(w, http.StatusBadRequest, "upload missing chatId in Upload-Metadata")
			return
		}
		if !u.config.AuthenticationDisabled {
			caller, _ := coretransport.CallerFrom(r.Context())
			ok, err := u.files.CanUpload(r.Context(), caller, chatID)
			if err != nil {
				coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			if !ok {
				coretransport.SendErr(w, http.StatusForbidden, "not a member of this chat's project")
				return
			}
		}
		u.files.RecordUpload(r.Context(), chatID, r.Header.Get("Upload-Length"))
	}

	switch r.Method {
	case http.MethodPost:
		u.tus.PostFile(w, r)
	case http.MethodHead:
		u.tus.HeadFile(w, r)
	case http.MethodPatch:
		u.tus.PatchFile(w, r)
	case http.MethodGet:
		u.tus.GetFile(w, r)
	case http.MethodDelete:
		u.tus.DelFile(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// drainCompletions hands every finished upload to the service. Uploads finish
// with no request behind them, so this runs on its own context.
func (u *uploads) drainCompletions(events <-chan tusd.HookEvent) {
	for event := range events {
		u.files.CompleteUpload(context.Background(), service.Upload{
			ID:       event.Upload.ID,
			Size:     event.Upload.Size,
			Metadata: event.Upload.MetaData,
		})
	}
}

// drainTerminations logs every upload the client terminated. tusd has
// already removed its chunks and sidecar.
func (u *uploads) drainTerminations(events <-chan tusd.HookEvent) {
	for event := range events {
		log.Printf("upload[%s] terminated", event.Upload.ID)
	}
}

// chatIDFromUploadMetadata returns the chatId in a tus Upload-Metadata
// header, comma-separated "key base64value" pairs, or "" when it is missing
// or malformed.
func chatIDFromUploadMetadata(header string) string {
	for _, pair := range strings.Split(header, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		var key, value string
		if i := strings.IndexByte(pair, ' '); i >= 0 {
			key = strings.TrimSpace(pair[:i])
			value = strings.TrimSpace(pair[i+1:])
		} else {
			key = pair
		}
		if key != workspacefiles.UploadMetadataChatID {
			continue
		}
		if value == "" {
			return ""
		}
		raw, err := base64.StdEncoding.DecodeString(value)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(raw))
	}
	return ""
}
