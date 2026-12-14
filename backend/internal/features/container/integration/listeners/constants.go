package listeners

import "time"

// listenersTimeout bounds the `ss` run inside a container. An agent working
// hard in the container, or a host stalled on disk, can delay the exec for
// several seconds, and a slow answer beats a failed one.
const listenersTimeout = 15 * time.Second
