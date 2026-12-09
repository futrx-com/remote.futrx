// The Browser application's host backend. It relays the drawer's calls to the
// browser service running in the project container; it holds no state of its
// own. The composition root only constructs the API.
package main

import (
	appAPI "futrx.local/catalog/applications/browser/backend/api"
	"github.com/futrx-com/remote.futrx.com/pkg/applications/rpc"
)

func main() {
	rpc.Serve(appAPI.New())
}
