package minimax

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
)

func (p *Provider) CompactionConfig() compaction.Config {
	return compaction.Config{
		IsContextLimit: compaction.NativeLimit,
		NewCompactor:   compaction.NativeSession(p.Run),
	}
}
