package applications

// Scope selects where an application runs.
type Scope string

// Protocol is the transport a proxy device forwards.
type Protocol string

// Valid reports whether s is a known scope.
func (s Scope) Valid() bool { return s == ScopeGlobal || s == ScopeProject }
