package sqlds

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeCatalogSearcher struct {
	response *CatalogSearchResponse
	err      error
	calls    []CatalogSearchRequest
}

func (f *fakeCatalogSearcher) SearchCatalog(_ context.Context, req CatalogSearchRequest) (*CatalogSearchResponse, error) {
	f.calls = append(f.calls, req)
	return f.response, f.err
}

func serveCatalogSearch(t *testing.T, searcher CatalogSearcher, method, body string, header http.Header) (*http.Response, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, "/search_catalog", strings.NewReader(body))
	for key, values := range header {
		req.Header[key] = values
	}
	rec := httptest.NewRecorder()
	CatalogSearchHandler(searcher).ServeHTTP(rec, req)

	res := rec.Result()
	var decoded map[string]any
	require.NoError(t, json.NewDecoder(res.Body).Decode(&decoded))
	return res, decoded
}

func TestCatalogSearchHandlerPassesTheRequestToTheSearcher(t *testing.T) {
	searcher := &fakeCatalogSearcher{response: &CatalogSearchResponse{
		Results: []CatalogEntry{{
			Kind:          CatalogEntryKindTable,
			Name:          "project.sales.orders",
			Path:          []string{"project", "sales", "orders"},
			Columns:       []CatalogColumn{{Name: "customer_id", Type: "STRING"}},
			ColumnsStatus: CatalogColumnsAvailable,
		}},
		Source:  "test-catalog",
		Ranking: CatalogRankingSemantic,
	}}

	res, body := serveCatalogSearch(t, searcher, http.MethodPost,
		`{"query":"orders by customer","kinds":["table","view"],"scope":{"catalog":"project","schema":"sales"},"limit":3}`,
		http.Header{"Authorization": {"Bearer forwarded"}})

	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Equal(t, "application/json", res.Header.Get("Content-Type"))
	require.Len(t, searcher.calls, 1)
	got := searcher.calls[0]
	assert.Equal(t, "orders by customer", got.Query)
	assert.Equal(t, []CatalogEntryKind{"table", "view"}, got.Kinds)
	assert.Equal(t, &CatalogScope{Catalog: "project", Schema: "sales"}, got.Scope)
	assert.Equal(t, 3, got.Limit)
	assert.Equal(t, "Bearer forwarded", got.Headers.Get("Authorization"))
	assert.Equal(t, map[string]any{
		"results": []any{map[string]any{
			"kind":          "table",
			"name":          "project.sales.orders",
			"path":          []any{"project", "sales", "orders"},
			"columns":       []any{map[string]any{"name": "customer_id", "type": "STRING"}},
			"columnsStatus": "available",
		}},
		"source":  "test-catalog",
		"ranking": "semantic",
	}, body)
}

func TestCatalogSearchHandlerDefaultsTheLimit(t *testing.T) {
	searcher := &fakeCatalogSearcher{response: &CatalogSearchResponse{Source: "test-catalog", Ranking: CatalogRankingNone}}

	res, body := serveCatalogSearch(t, searcher, http.MethodPost, `{"query":"orders"}`, nil)

	assert.Equal(t, http.StatusOK, res.StatusCode)
	require.Len(t, searcher.calls, 1)
	assert.Equal(t, 5, searcher.calls[0].Limit)
	// A nil result list is sent as an empty array, so callers never see null.
	assert.Equal(t, []any{}, body["results"])
}

func TestCatalogSearchHandlerTrimsResultsToTheLimit(t *testing.T) {
	entries := make([]CatalogEntry, 4)
	for i := range entries {
		entries[i] = CatalogEntry{Kind: CatalogEntryKindTable, Name: string(rune('a' + i)), Path: []string{string(rune('a' + i))}}
	}
	searcher := &fakeCatalogSearcher{response: &CatalogSearchResponse{Results: entries, Source: "test-catalog", Ranking: CatalogRankingKeyword}}

	_, body := serveCatalogSearch(t, searcher, http.MethodPost, `{"query":"orders","limit":2}`, nil)

	results, ok := body["results"].([]any)
	require.True(t, ok)
	require.Len(t, results, 2)
	assert.Equal(t, "a", results[0].(map[string]any)["name"])
	assert.Equal(t, "b", results[1].(map[string]any)["name"])
}

func TestCatalogSearchHandlerRejectsInvalidRequests(t *testing.T) {
	for _, tc := range []struct {
		name   string
		method string
		body   string
		status int
	}{
		{name: "GET", method: http.MethodGet, body: `{"query":"orders"}`, status: http.StatusMethodNotAllowed},
		{name: "malformed JSON", method: http.MethodPost, body: `{"query":`, status: http.StatusBadRequest},
		{name: "missing query", method: http.MethodPost, body: `{}`, status: http.StatusBadRequest},
		{name: "blank query", method: http.MethodPost, body: `{"query":"  "}`, status: http.StatusBadRequest},
		{name: "negative limit", method: http.MethodPost, body: `{"query":"orders","limit":-1}`, status: http.StatusBadRequest},
		{name: "limit above 20", method: http.MethodPost, body: `{"query":"orders","limit":21}`, status: http.StatusBadRequest},
		{name: "unknown kind", method: http.MethodPost, body: `{"query":"orders","kinds":["column"]}`, status: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			searcher := &fakeCatalogSearcher{response: &CatalogSearchResponse{}}

			res, body := serveCatalogSearch(t, searcher, tc.method, tc.body, nil)

			assert.Equal(t, tc.status, res.StatusCode)
			assert.Equal(t, "invalid_request", body["reason"])
			assert.NotEmpty(t, body["error"])
			assert.Empty(t, searcher.calls)
		})
	}
}

func TestCatalogSearchHandlerAcceptsTheMaximumLimit(t *testing.T) {
	searcher := &fakeCatalogSearcher{response: &CatalogSearchResponse{Source: "test-catalog", Ranking: CatalogRankingNone}}

	res, _ := serveCatalogSearch(t, searcher, http.MethodPost, `{"query":"orders","limit":20}`, nil)

	assert.Equal(t, http.StatusOK, res.StatusCode)
	require.Len(t, searcher.calls, 1)
	assert.Equal(t, 20, searcher.calls[0].Limit)
}

func TestCatalogSearchHandlerReportsSearcherErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		want   map[string]any
	}{
		{
			name:   "classified error uses the reason's status",
			err:    &CatalogSearchError{Reason: CatalogSearchServiceDisabled, Service: "dataplex.googleapis.com", Err: errors.New("enable the Dataplex API")},
			status: http.StatusForbidden,
			want:   map[string]any{"error": "enable the Dataplex API", "reason": "service_disabled", "service": "dataplex.googleapis.com"},
		},
		{
			name:   "wrapped classified error",
			err:    errors.Join(errors.New("search failed"), &CatalogSearchError{Reason: CatalogSearchRateLimited, Err: errors.New("quota exceeded")}),
			status: http.StatusTooManyRequests,
			want:   map[string]any{"error": "quota exceeded", "reason": "rate_limited"},
		},
		{
			name:   "explicit status overrides the reason's status",
			err:    &CatalogSearchError{StatusCode: http.StatusBadGateway, Reason: CatalogSearchCredentialAcquisitionFailed, Err: errors.New("token endpoint unavailable")},
			status: http.StatusBadGateway,
			want:   map[string]any{"error": "token endpoint unavailable", "reason": "credential_acquisition_failed"},
		},
		{
			name:   "unclassified error",
			err:    errors.New("connection reset"),
			status: http.StatusInternalServerError,
			want:   map[string]any{"error": "connection reset"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, body := serveCatalogSearch(t, &fakeCatalogSearcher{err: tc.err}, http.MethodPost, `{"query":"orders"}`, nil)

			assert.Equal(t, tc.status, res.StatusCode)
			assert.Equal(t, tc.want, body)
		})
	}
}

func TestCatalogSearchHandlerRejectsAMissingResponse(t *testing.T) {
	res, body := serveCatalogSearch(t, &fakeCatalogSearcher{}, http.MethodPost, `{"query":"orders"}`, nil)

	assert.Equal(t, http.StatusInternalServerError, res.StatusCode)
	assert.NotEmpty(t, body["error"])
}

func TestCatalogSearchErrorStatusPerReason(t *testing.T) {
	for reason, status := range map[CatalogSearchErrorReason]int{
		CatalogSearchInvalidRequest:              http.StatusBadRequest,
		CatalogSearchAuthenticationRequired:      http.StatusUnauthorized,
		CatalogSearchInsufficientScope:           http.StatusForbidden,
		CatalogSearchServiceDisabled:             http.StatusForbidden,
		CatalogSearchPermissionDenied:            http.StatusForbidden,
		CatalogSearchRateLimited:                 http.StatusTooManyRequests,
		CatalogSearchNotSupported:                http.StatusNotImplemented,
		CatalogSearchCredentialAcquisitionFailed: http.StatusInternalServerError,
	} {
		t.Run(string(reason), func(t *testing.T) {
			res, body := serveCatalogSearch(t, &fakeCatalogSearcher{err: &CatalogSearchError{Reason: reason, Err: errors.New("failed")}}, http.MethodPost, `{"query":"orders"}`, nil)

			assert.Equal(t, status, res.StatusCode)
			assert.Equal(t, string(reason), body["reason"])
		})
	}
}

func serveRoute(t *testing.T, ds *SQLDatasource, method, path, body string) (*http.Response, string) {
	t.Helper()
	mux := http.NewServeMux()
	require.NoError(t, ds.registerRoutes(mux))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	res := rec.Result()
	return res, rec.Body.String()
}

func TestRegisterRoutesServesCatalogSearch(t *testing.T) {
	searcher := &fakeCatalogSearcher{response: &CatalogSearchResponse{Source: "test-catalog", Ranking: CatalogRankingNone}}

	res, _ := serveRoute(t, &SQLDatasource{catalogSearcher: searcher}, http.MethodPost, "/search_catalog", `{"query":"orders"}`)

	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Len(t, searcher.calls, 1)
}

func TestRegisterRoutesReportsCatalogSearchAsNotSupported(t *testing.T) {
	res, body := serveRoute(t, &SQLDatasource{}, http.MethodPost, "/search_catalog", `{"query":"orders"}`)

	assert.Equal(t, http.StatusNotImplemented, res.StatusCode)
	assert.JSONEq(t, `{"error":"this data source does not support catalog search","reason":"not_supported"}`, body)
}

// Plugins that served search_catalog themselves before sqlds did keep their
// own handler, with or without a method in the pattern.
func TestRegisterRoutesKeepsACustomCatalogSearchRoute(t *testing.T) {
	for _, pattern := range []string{"/search_catalog", "POST /search_catalog"} {
		t.Run(pattern, func(t *testing.T) {
			ds := &SQLDatasource{CustomRoutes: map[string]func(http.ResponseWriter, *http.Request){
				pattern: func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("custom")) },
			}}

			res, body := serveRoute(t, ds, http.MethodPost, "/search_catalog", `{"query":"orders"}`)

			assert.Equal(t, http.StatusOK, res.StatusCode)
			assert.Equal(t, "custom", body)
		})
	}
}

func TestRegisterRoutesRejectsACustomCatalogSearchRouteWhenTheDriverSearches(t *testing.T) {
	ds := &SQLDatasource{
		catalogSearcher: &fakeCatalogSearcher{},
		CustomRoutes: map[string]func(http.ResponseWriter, *http.Request){
			"POST /search_catalog": func(http.ResponseWriter, *http.Request) {},
		},
	}

	err := ds.registerRoutes(http.NewServeMux())

	assert.EqualError(t, err, "unable to redefine /search_catalog, use the CatalogSearcher interface instead")
}

type catalogSearchingDriver struct {
	noopDriver
	fakeCatalogSearcher
}

func TestNewDatasourceDetectsACatalogSearchingDriver(t *testing.T) {
	driver := &catalogSearchingDriver{fakeCatalogSearcher: fakeCatalogSearcher{
		response: &CatalogSearchResponse{Source: "test-catalog", Ranking: CatalogRankingNone},
	}}

	ds := NewDatasource(driver)
	res, _ := serveRoute(t, ds, http.MethodPost, "/search_catalog", `{"query":"orders"}`)

	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Len(t, driver.calls, 1)
}

type capturingResourceSender struct {
	response *backend.CallResourceResponse
}

func (s *capturingResourceSender) Send(res *backend.CallResourceResponse) error {
	s.response = res
	return nil
}

// Grafana delivers resource calls through CallResource. The caller's
// forwarded identity must reach the driver from there.
func TestCallResourceForwardsTheCallerIdentityToTheCatalogSearcher(t *testing.T) {
	driver := &catalogSearchingDriver{fakeCatalogSearcher: fakeCatalogSearcher{
		response: &CatalogSearchResponse{Source: "test-catalog", Ranking: CatalogRankingNone},
	}}
	ds := NewDatasource(driver)
	_, err := ds.NewDatasource(t.Context(), backend.DataSourceInstanceSettings{UID: "catalog-search", JSONData: []byte("{}")})
	require.NoError(t, err)
	t.Cleanup(ds.Dispose)

	sender := &capturingResourceSender{}
	err = ds.CallResource(t.Context(), &backend.CallResourceRequest{
		Path:    "search_catalog",
		Method:  http.MethodPost,
		Body:    []byte(`{"query":"orders"}`),
		Headers: map[string][]string{"Authorization": {"Bearer forwarded"}},
	}, sender)

	require.NoError(t, err)
	require.NotNil(t, sender.response)
	assert.Equal(t, http.StatusOK, sender.response.Status)
	require.Len(t, driver.calls, 1)
	assert.Equal(t, "Bearer forwarded", driver.calls[0].Headers.Get("Authorization"))
}

// Grafana sends no body when the caller sends none, and the SDK then hands
// the handler a request without one.
func TestCallResourceRejectsACatalogSearchWithoutABody(t *testing.T) {
	driver := &catalogSearchingDriver{}
	ds := NewDatasource(driver)
	_, err := ds.NewDatasource(t.Context(), backend.DataSourceInstanceSettings{UID: "catalog-search", JSONData: []byte("{}")})
	require.NoError(t, err)
	t.Cleanup(ds.Dispose)

	sender := &capturingResourceSender{}
	err = ds.CallResource(t.Context(), &backend.CallResourceRequest{Path: "search_catalog", Method: http.MethodPost}, sender)

	require.NoError(t, err)
	require.NotNil(t, sender.response)
	assert.Equal(t, http.StatusBadRequest, sender.response.Status)
	assert.Contains(t, string(sender.response.Body), `"reason":"invalid_request"`)
	assert.Empty(t, driver.calls)
}
