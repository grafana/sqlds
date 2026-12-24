package sqlds

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/grafana/grafana-plugin-sdk-go/data/sqlutil"

	"github.com/grafana/sqlds/v5/responseobs"
)

type DriverSettings struct {
	FillMode       *data.FillMissing
	RetryOn        []string
	Timeout        time.Duration
	Retries        int
	Pause          int
	ForwardHeaders bool
	Errors         bool
	RowLimit       int64
	// RowCapacityHint is an optional expected row count, used to presize
	// data.Frame fields before scanning rows. Set to 0 (the default) to
	// preserve the historical behavior of growing Fields as rows arrive.
	// Drivers that can estimate a floor (paginated queries, COUNT-first
	// patterns, statements with a hard LIMIT) should set this to avoid
	// per-column slice growth during FrameFromRows.
	RowCapacityHint int64
	// LongToWideCellLimit caps the wide frame the time-series format builds
	// from a long result, in cells (rows x fields). A query that pivots past
	// the limit fails with a downstream error. 0 or a negative value disables
	// the limit. GF_PLUGIN_LONG_TO_WIDE_CELL_LIMIT, when set, takes precedence.
	LongToWideCellLimit int64
	// ResponseThresholds configures when a query response is considered
	// "large" enough to emit a structured warn log. A zero value on
	// either field disables that dimension. At the sqlds layer bytes
	// cannot be measured cheaply, so only the Rows threshold takes
	// effect for sqlds-emitted observations.
	ResponseThresholds responseobs.Thresholds
	// MaxOpenConns bounds the pool of every *sql.DB the Connector caches for
	// this data source. Zero means "not set": sqlds then falls back to the
	// Grafana [sql_datasources] default that the SDK exposes through
	// GrafanaCfg.SQL(), and leaves the knob untouched when that is absent too.
	// A negative value reaches database/sql unchanged and means no limit.
	// A driver that bounds the pool itself inside Connect with
	// db.SetMaxOpenConns(n > 0) is left alone entirely. A driver that sets
	// only idle or lifetime there, or passes n <= 0, is treated as unbounded
	// and receives the resolved values for all three knobs.
	MaxOpenConns int
	// MaxIdleConns follows the same precedence as MaxOpenConns. A negative
	// value reaches database/sql unchanged and keeps no idle connections;
	// database/sql has no "unlimited idle" setting.
	MaxIdleConns int
	// ConnMaxLifetime follows the same precedence as MaxOpenConns. A negative
	// value reaches database/sql unchanged and never closes a connection for
	// its age.
	ConnMaxLifetime time.Duration
}

// Driver is a simple interface that defines how to connect to a backend SQL datasource
// Plugin creators will need to implement this in order to create a managed datasource
type Driver interface {
	// Connect connects to the database. It does not need to call `db.Ping()`
	Connect(context.Context, backend.DataSourceInstanceSettings, json.RawMessage) (*sql.DB, error)
	// Settings are read whenever the plugin is initialized, or after the data source settings are updated
	Settings(context.Context, backend.DataSourceInstanceSettings) DriverSettings
	Macros() Macros
	Converters() []sqlutil.Converter
}

// Connection represents a SQL connection and is satisfied by the *sql.DB type
// For now, we only add the functions that we need / actively use. Some other candidates for future use could include the ExecContext and BeginTxContext functions
type Connection interface {
	Close() error
	Ping() error
	PingContext(ctx context.Context) error
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
}

// QueryDataMutator  is an additional interface that could be implemented by driver.
// This adds ability to the driver to optionally mutate the query before it's run
// with the QueryDataRequest. Header changes made here shape the set sqlds
// forwards to Connect and keys pools on.
type QueryDataMutator interface {
	MutateQueryData(ctx context.Context, req *backend.QueryDataRequest) (context.Context, *backend.QueryDataRequest)
}

// CheckHealthMutator  is an additional interface that could be implemented by driver.
// This adds ability to the driver to optionally mutate the CheckHealth before it's run
type CheckHealthMutator interface {
	MutateCheckHealth(ctx context.Context, req *backend.CheckHealthRequest) (context.Context, *backend.CheckHealthRequest)
}

// QueryMutator is an additional interface that could be implemented by driver.
// This adds ability to the driver, so it can mutate a query before it's run.
type QueryMutator interface {
	MutateQuery(ctx context.Context, req backend.DataQuery) (context.Context, backend.DataQuery)
}

// QueryArgSetter is an additional interface that could be implemented by driver.
// This adds the ability to the driver to optionally set query args that are then sent down to the database.
type QueryArgSetter interface {
	SetQueryArgs(ctx context.Context, headers http.Header) []interface{}
}

// ResponseMutator is an additional interface that could be implemented by driver.
// This adds ability to the driver, so it can mutate a response from the driver before it's returned to the client.
type ResponseMutator interface {
	MutateResponse(ctx context.Context, res data.Frames) (data.Frames, error)
}

type QueryErrorMutator interface {
	MutateQueryError(err error) backend.ErrorWithSource
}
