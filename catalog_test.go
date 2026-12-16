package sqlds

import (
	"context"
	"net/http"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/sqlds/v5/catalog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingCatalogSearcher struct {
	calls    []catalog.SearchRequest
	contexts []context.Context
}

func (s *recordingCatalogSearcher) SearchCatalog(ctx context.Context, req catalog.SearchRequest) (*catalog.SearchResponse, error) {
	s.calls = append(s.calls, req)
	s.contexts = append(s.contexts, ctx)
	return &catalog.SearchResponse{Source: "test-catalog", Ranking: catalog.RankingNone}, nil
}

type capturingResourceSender struct {
	response *backend.CallResourceResponse
}

func (s *capturingResourceSender) Send(res *backend.CallResourceResponse) error {
	s.response = res
	return nil
}

// newCatalogSearchDatasource mounts catalog search the way a plugin does, in
// its own CustomRoutes.
func newCatalogSearchDatasource(t *testing.T, searcher catalog.Searcher) *SQLDatasource {
	t.Helper()
	ds := NewDatasource(&noopDriver{})
	ds.CustomRoutes = map[string]func(http.ResponseWriter, *http.Request){
		catalog.Route: catalog.Handler(searcher),
	}
	_, err := ds.NewDatasource(t.Context(), backend.DataSourceInstanceSettings{UID: "catalog-search", JSONData: []byte("{}")})
	require.NoError(t, err)
	t.Cleanup(ds.Dispose)
	return ds
}

// Grafana delivers resource calls through CallResource. The caller's
// forwarded identity and the plugin context must reach the searcher from there.
func TestCallResourceServesAMountedCatalogSearch(t *testing.T) {
	searcher := &recordingCatalogSearcher{}
	ds := newCatalogSearchDatasource(t, searcher)

	sender := &capturingResourceSender{}
	err := ds.CallResource(t.Context(), &backend.CallResourceRequest{
		PluginContext: backend.PluginContext{
			DataSourceInstanceSettings: &backend.DataSourceInstanceSettings{UID: "catalog-search"},
		},
		Path:    "search_catalog",
		Method:  http.MethodPost,
		Body:    []byte(`{"query":"orders"}`),
		Headers: map[string][]string{"Authorization": {"Bearer forwarded"}},
	}, sender)

	require.NoError(t, err)
	require.NotNil(t, sender.response)
	assert.Equal(t, http.StatusOK, sender.response.Status)
	require.Len(t, searcher.calls, 1)
	assert.Equal(t, "Bearer forwarded", searcher.calls[0].Headers.Get("Authorization"))
	pluginContext := backend.PluginConfigFromContext(searcher.contexts[0])
	require.NotNil(t, pluginContext.DataSourceInstanceSettings, "the searcher gets the plugin context")
	assert.Equal(t, "catalog-search", pluginContext.DataSourceInstanceSettings.UID)
}

// Grafana sends no body when the caller sends none, and the SDK then hands
// the handler a request without one.
func TestCallResourceRejectsACatalogSearchWithoutABody(t *testing.T) {
	searcher := &recordingCatalogSearcher{}
	ds := newCatalogSearchDatasource(t, searcher)

	sender := &capturingResourceSender{}
	err := ds.CallResource(t.Context(), &backend.CallResourceRequest{Path: "search_catalog", Method: http.MethodPost}, sender)

	require.NoError(t, err)
	require.NotNil(t, sender.response)
	assert.Equal(t, http.StatusBadRequest, sender.response.Status)
	assert.Contains(t, string(sender.response.Body), `"reason":"invalid_request"`)
	assert.Empty(t, searcher.calls)
}
