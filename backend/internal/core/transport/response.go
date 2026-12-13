package transport

import (
	"encoding/json"
	"net/http"
)

// SendJSON writes body as a JSON response with status.
func SendJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// SendErr writes {"error": msg} with status.
func SendErr(w http.ResponseWriter, status int, msg string) {
	SendJSON(w, status, map[string]string{"error": msg})
}
