package minimax

import (
	"github.com/futrx-com/remote.futrx.com/internal/service/compaction"
)

func (p *Provider) CompactionConfig() compaction.Config {
	return compaction.Config{NewCompactor: compaction.NativeSession(p.Run)}
}
