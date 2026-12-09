package applications

import "context"

// SocketTarget is the routing identity of a running project application whose
// service accepts relayed browser WebSockets.
type SocketTarget struct {
	InstanceID string
	ProjectID  string
	Port       int
}

// ProjectSocketTarget resolves a project installation that declares a socket
// and is running. Authorization belongs to the transport.
func (s *Service) ProjectSocketTarget(ctx context.Context, instanceID string) (SocketTarget, bool, error) {
	instance, ok, err := s.store.Get(ctx, instanceID)
	if err != nil || !ok {
		return SocketTarget{}, false, err
	}
	application, ok := s.registry.Get(instance.ApplicationID)
	if !ok || application.Socket == nil || instance.Scope != ScopeProject ||
		instance.ProjectID == "" || instance.Status != StatusRunning {
		return SocketTarget{}, false, nil
	}
	return SocketTarget{InstanceID: instance.ID, ProjectID: instance.ProjectID, Port: application.Socket.Port}, true, nil
}
