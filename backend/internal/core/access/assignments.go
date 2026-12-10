package access

// AssignmentInput describes one direct grant or deny.
type AssignmentInput struct {
	UserEmail  string
	Permission Key
	Effect     Effect
	Scope      Scope
}

// AssignmentTarget identifies a direct assignment to remove.
type AssignmentTarget struct {
	UserEmail  string
	Permission Key
	Scope      Scope
}

// BindingInput describes a role binding.
type BindingInput struct {
	RoleID    string
	UserEmail string
	Scope     Scope
}
