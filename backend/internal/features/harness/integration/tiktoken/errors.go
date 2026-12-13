package tiktoken

import "errors"

// ErrUnknownTokenizer is returned for a tokenizer Remote does not ship.
var ErrUnknownTokenizer = errors.New("unknown tokenizer")
