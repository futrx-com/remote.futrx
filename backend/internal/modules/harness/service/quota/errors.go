package quota

import "errors"

// ErrInvalidHistoryQuery refuses an inverted window or an unknown cursor.
var ErrInvalidHistoryQuery = errors.New("invalid quota history query")
