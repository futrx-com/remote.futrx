package httptransport

import (
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
)

// SendJSON writes body as a JSON response. It is core/transport's SendJSON,
// kept here for handlers that have not moved to a feature yet.
func SendJSON(w http.ResponseWriter, status int, body any) {
	coretransport.SendJSON(w, status, body)
}

// SendErr writes {"error": msg}. It is core/transport's SendErr, kept here
// for handlers that have not moved to a feature yet.
func SendErr(w http.ResponseWriter, status int, msg string) {
	coretransport.SendErr(w, status, msg)
}
