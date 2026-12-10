package transport

import (
	"encoding/json"
	"io"
	"net/http"
)

// DecodeJSON reads the request body into value, reading at most limit bytes
// so a client cannot make the server buffer an unbounded body.
func DecodeJSON(r *http.Request, limit int64, value any) error {
	return json.NewDecoder(io.LimitReader(r.Body, limit)).Decode(value)
}
