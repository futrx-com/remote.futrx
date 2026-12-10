package constants

import "time"

const (
	// PlanUsageAccountReadTimeout bounds one provider account's network and CLI
	// exchange within the aggregate read.
	PlanUsageAccountReadTimeout = 15 * time.Second
	// ClaudePlanUsageExitGrace and CodexPlanUsageExitGrace let each CLI exit
	// after answering before its process group is stopped.
	ClaudePlanUsageExitGrace = 2 * time.Second
	CodexPlanUsageExitGrace  = time.Second
)
