// Package usage holds the constants and sentinel errors of the usage module.
// Every layer of the module imports it.
package usage

// Routes of the module's HTTP API. The per-project summary is served under
// the project routes at /api/projects/{id}/usage.
const (
	SummaryRoute = "/api/usage/summary"
	RecordsRoute = "/api/usage/records"
	PricesRoute  = "/api/admin/usage/prices"
	RebuildRoute = "/api/admin/usage/rebuild"
)

// MaxRequestBytes is the largest request body the API reads.
const MaxRequestBytes = 256 << 10

// StorageDir is the folder in DATA_DIR that holds the ledger and price table.
const StorageDir = "usage"

// PricesFile is the editable price table inside StorageDir.
const PricesFile = "prices.json"

// The ledger keeps one file per UTC month, named MonthFilePrefix + YYYY-MM +
// MonthFileSuffix.
const (
	MonthFilePrefix = "usage-"
	MonthFileSuffix = ".jsonl"
)

// ScanBufferMax bounds one JSONL line; records are small, but a corrupt file
// must not be able to exhaust memory.
const ScanBufferMax = 1 << 20

// Records pages hold DefaultRecordLimit records unless the caller asks for
// another size, and never more than MaxRecordLimit.
const (
	DefaultRecordLimit = 100
	MaxRecordLimit     = 500
)

// How a recorded run ended. A run recorded before runs had a status has none.
const (
	StatusSucceeded   = "succeeded"
	StatusFailed      = "failed"
	StatusInterrupted = "interrupted"
)

// PriceTableVersion is the schema version written to prices.json.
const PriceTableVersion = 1

// The dimensions a summary can be bucketed by.
const (
	GroupByProject  = "project"
	GroupByUser     = "user"
	GroupByProvider = "provider"
	GroupByModel    = "model"
	GroupByDay      = "day"
	GroupByChat     = "chat"
)
