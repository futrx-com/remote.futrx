package minimax

import (
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
)

func (p *Provider) CompactionConfig() runservice.CompactionConfig {
	return runservice.CompactionConfig{
		IsContextLimit: runservice.NativeLimit,
		NewCompactor:   runservice.NativeSession(p.Run),
	}
}
