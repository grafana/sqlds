package sqlds

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
)

type failingConnection struct{ err error }

func (c failingConnection) Close() error                      { return nil }
func (c failingConnection) Ping() error                       { return nil }
func (c failingConnection) PingContext(context.Context) error { return nil }
func (c failingConnection) QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error) {
	return nil, c.err
}

func TestRunKeepsTheErrorSourceOfTheDriver(t *testing.T) {
	cause := errors.New("query failed")
	tests := []struct {
		name string
		err  error
		want backend.ErrorSource
	}{
		{"downstream source from the driver", backend.DownstreamError(cause), backend.ErrorSourceDownstream},
		{"plugin source from the driver", backend.PluginError(cause), backend.ErrorSourcePlugin},
		{"timeout", context.DeadlineExceeded, backend.ErrorSourceDownstream},
		{"no source", cause, backend.ErrorSourcePlugin},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := backend.DataSourceInstanceSettings{Name: "test", Type: t.Name()}
			q := NewQuery(failingConnection{tt.err}, settings, nil, nil, defaultRowLimit)
			_, err := q.Run(context.Background(), &Query{RefID: "A"}, nil)

			if got := backend.ErrorSourceFromError(err); got != tt.want {
				t.Errorf("source of the returned error = %q, want %q", got, tt.want)
			}
			if got := ErrorSource(err); got != tt.want {
				t.Errorf("source of the response = %q, want %q", got, tt.want)
			}
			if got := errorDurationSamples(t, settings, tt.want); got != 1 {
				t.Errorf("duration samples with source %q = %d, want 1", tt.want, got)
			}
		})
	}
}

func errorDurationSamples(t *testing.T, settings backend.DataSourceInstanceSettings, source backend.ErrorSource) uint64 {
	t.Helper()
	obs, err := durationMetric.GetMetricWithLabelValues(settings.Name, settings.Type, string(source), string(EndpointQuery), string(StatusError))
	if err != nil {
		t.Fatal(err)
	}
	out := &dto.Metric{}
	if err := obs.(prometheus.Histogram).Write(out); err != nil {
		t.Fatal(err)
	}
	return out.GetHistogram().GetSampleCount()
}
