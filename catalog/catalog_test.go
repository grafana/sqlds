package catalog_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/grafana/sqlds/v5/catalog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSearcher struct {
	response *catalog.SearchResponse
	err      error
	calls    []catalog.SearchRequest
	contexts []context.Context
}

func (f *fakeSearcher) SearchCatalog(ctx context.Context, req catalog.SearchRequest) (*catalog.SearchResponse, error) {
	f.calls = append(f.calls, req)
	f.contexts = append(f.contexts, ctx)
	return f.response, f.err
}

func serve(t *testing.T, searcher catalog.Searcher, req *http.Request) (*http.Response, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	catalog.Handler(searcher).ServeHTTP(rec, req)
	res := rec.Result()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	return res, string(body)
}

func search(t *testing.T, searcher catalog.Searcher, method, body string) (*http.Response, map[string]any) {
	t.Helper()
	res, raw := serve(t, searcher, httptest.NewRequest(method, catalog.Route, strings.NewReader(body)))
	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(raw), &decoded))
	return res, decoded
}

func TestHandlerPassesTheRequestToTheSearcher(t *testing.T) {
	type ctxKey struct{}
	searcher := &fakeSearcher{response: &catalog.SearchResponse{Source: "test-catalog", Ranking: catalog.RankingSemantic}}
	ctx := context.WithValue(t.Context(), ctxKey{}, "caller")
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, catalog.Route, strings.NewReader(
		`{"query":"orders by customer","kinds":["table","view"],"scope":{"catalog":"project","schema":"sales"},"limit":3}`))
	req.Header.Set("Authorization", "Bearer forwarded")

	res, _ := serve(t, searcher, req)

	assert.Equal(t, http.StatusOK, res.StatusCode)
	require.Len(t, searcher.calls, 1)
	got := searcher.calls[0]
	assert.Equal(t, "orders by customer", got.Query)
	assert.Equal(t, []catalog.EntryKind{catalog.KindTable, catalog.KindView}, got.Kinds)
	assert.Equal(t, &catalog.Scope{Catalog: "project", Schema: "sales"}, got.Scope)
	assert.Equal(t, 3, got.Limit)
	assert.Equal(t, "Bearer forwarded", got.Headers.Get("Authorization"))
	assert.Equal(t, "caller", searcher.contexts[0].Value(ctxKey{}), "the searcher gets the request's context")
}

// Pins every field name and wire value of the response, so a renamed tag or
// constant fails here before it reaches clients.
func TestHandlerWritesTheFullResponseShape(t *testing.T) {
	searcher := &fakeSearcher{response: &catalog.SearchResponse{
		Results: []catalog.Entry{
			{
				Kind:              catalog.KindTable,
				Name:              "project.sales.orders",
				Path:              []string{"project", "sales", "orders"},
				Description:       "One row per order",
				ParentDescription: "Sales data",
				Columns: []catalog.Column{{
					Name:        "customer",
					Type:        "STRUCT",
					Description: "The buyer",
					Fields:      []catalog.Column{{Name: "id", Type: "STRING"}},
				}},
				ColumnsStatus: catalog.ColumnsAvailable,
				Attributes:    map[string]string{"location": "EU"},
			},
			{Kind: catalog.KindView, Name: "project.sales.daily", Path: []string{"project", "sales", "daily"}, ColumnsStatus: catalog.ColumnsUnavailable},
			{Kind: catalog.KindSchema, Name: "project.sales", Path: []string{"project", "sales"}, ColumnsStatus: catalog.ColumnsNotFetched},
		},
		Source:     "test-catalog",
		Ranking:    catalog.RankingNone,
		Incomplete: true,
	}}

	res, body := serve(t, searcher, httptest.NewRequest(http.MethodPost, catalog.Route, strings.NewReader(`{"query":"orders"}`)))

	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Equal(t, "application/json", res.Header.Get("Content-Type"))
	assert.JSONEq(t, `{
		"results": [
			{
				"kind": "table",
				"name": "project.sales.orders",
				"path": ["project", "sales", "orders"],
				"description": "One row per order",
				"parentDescription": "Sales data",
				"columns": [{
					"name": "customer",
					"type": "STRUCT",
					"description": "The buyer",
					"fields": [{"name": "id", "type": "STRING"}]
				}],
				"columnsStatus": "available",
				"attributes": {"location": "EU"}
			},
			{"kind": "view", "name": "project.sales.daily", "path": ["project", "sales", "daily"], "columnsStatus": "unavailable"},
			{"kind": "schema", "name": "project.sales", "path": ["project", "sales"], "columnsStatus": "not_fetched"}
		],
		"source": "test-catalog",
		"ranking": "none",
		"incomplete": true
	}`, body)
}

func TestHandlerRankingValues(t *testing.T) {
	for ranking, want := range map[catalog.Ranking]string{
		catalog.RankingSemantic: "semantic",
		catalog.RankingKeyword:  "keyword",
		catalog.RankingNone:     "none",
	} {
		_, body := search(t, &fakeSearcher{response: &catalog.SearchResponse{Ranking: ranking}}, http.MethodPost, `{"query":"orders"}`)
		assert.Equal(t, want, body["ranking"])
	}
}

func TestHandlerDefaultsTheLimit(t *testing.T) {
	searcher := &fakeSearcher{response: &catalog.SearchResponse{Source: "test-catalog", Ranking: catalog.RankingNone}}

	res, body := search(t, searcher, http.MethodPost, `{"query":"orders"}`)

	assert.Equal(t, http.StatusOK, res.StatusCode)
	require.Len(t, searcher.calls, 1)
	assert.Equal(t, catalog.DefaultLimit, searcher.calls[0].Limit)
	// A nil result list is sent as an empty array, so callers never see null.
	assert.Equal(t, []any{}, body["results"])
	assert.NotContains(t, body, "incomplete")
}

func TestHandlerAcceptsTheMaximumLimit(t *testing.T) {
	searcher := &fakeSearcher{response: &catalog.SearchResponse{Source: "test-catalog", Ranking: catalog.RankingNone}}

	res, _ := search(t, searcher, http.MethodPost, `{"query":"orders","limit":20}`)

	assert.Equal(t, http.StatusOK, res.StatusCode)
	require.Len(t, searcher.calls, 1)
	assert.Equal(t, catalog.MaxLimit, searcher.calls[0].Limit)
}

func TestHandlerTrimsResultsToTheLimitAndMarksThemIncomplete(t *testing.T) {
	entries := make([]catalog.Entry, 4)
	for i := range entries {
		entries[i] = catalog.Entry{Kind: catalog.KindTable, Name: string(rune('a' + i)), Path: []string{string(rune('a' + i))}}
	}
	searcher := &fakeSearcher{response: &catalog.SearchResponse{Results: entries, Source: "test-catalog", Ranking: catalog.RankingNone}}

	_, body := search(t, searcher, http.MethodPost, `{"query":"orders","limit":2}`)

	results, ok := body["results"].([]any)
	require.True(t, ok)
	require.Len(t, results, 2)
	assert.Equal(t, "a", results[0].(map[string]any)["name"])
	assert.Equal(t, "b", results[1].(map[string]any)["name"])
	assert.Equal(t, true, body["incomplete"], "dropped matches make the response incomplete")
}

func TestHandlerRejectsInvalidRequests(t *testing.T) {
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
			searcher := &fakeSearcher{response: &catalog.SearchResponse{}}

			res, body := search(t, searcher, tc.method, tc.body)

			assert.Equal(t, tc.status, res.StatusCode)
			assert.Equal(t, "invalid_request", body["reason"])
			assert.NotEmpty(t, body["error"])
			assert.Empty(t, searcher.calls)
		})
	}
}

func TestHandlerRejectsARequestWithoutABody(t *testing.T) {
	searcher := &fakeSearcher{}
	req := httptest.NewRequest(http.MethodPost, catalog.Route, nil)
	req.Body = nil

	res, body := serve(t, searcher, req)

	assert.Equal(t, http.StatusBadRequest, res.StatusCode)
	assert.JSONEq(t, `{"error":"the request has no body","reason":"invalid_request"}`, body)
	assert.Empty(t, searcher.calls)
}

func TestHandlerReportsSearcherErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		want   map[string]any
	}{
		{
			name:   "classified error uses the reason's status",
			err:    &catalog.SearchError{Reason: catalog.ReasonServiceDisabled, Service: "dataplex.googleapis.com", Err: errors.New("enable the Dataplex API")},
			status: http.StatusForbidden,
			want:   map[string]any{"error": "enable the Dataplex API", "reason": "service_disabled", "service": "dataplex.googleapis.com"},
		},
		{
			name:   "wrapped classified error",
			err:    errors.Join(errors.New("search failed"), &catalog.SearchError{Reason: catalog.ReasonRateLimited, Err: errors.New("quota exceeded")}),
			status: http.StatusTooManyRequests,
			want:   map[string]any{"error": "quota exceeded", "reason": "rate_limited"},
		},
		{
			name:   "reason without an underlying error",
			err:    &catalog.SearchError{Reason: catalog.ReasonPermissionDenied},
			status: http.StatusForbidden,
			want:   map[string]any{"error": "permission_denied", "reason": "permission_denied"},
		},
		{
			name:   "explicit error status overrides the reason's status",
			err:    &catalog.SearchError{StatusCode: http.StatusBadGateway, Reason: catalog.ReasonCredentialAcquisitionFailed, Err: errors.New("token endpoint unavailable")},
			status: http.StatusBadGateway,
			want:   map[string]any{"error": "token endpoint unavailable", "reason": "credential_acquisition_failed"},
		},
		{
			name:   "success status falls back to the reason's status",
			err:    &catalog.SearchError{StatusCode: http.StatusOK, Reason: catalog.ReasonRateLimited, Err: errors.New("quota exceeded")},
			status: http.StatusTooManyRequests,
			want:   map[string]any{"error": "quota exceeded", "reason": "rate_limited"},
		},
		{
			name:   "out-of-range status falls back to the reason's status",
			err:    &catalog.SearchError{StatusCode: 600, Reason: catalog.ReasonInvalidRequest, Err: errors.New("bad scope")},
			status: http.StatusBadRequest,
			want:   map[string]any{"error": "bad scope", "reason": "invalid_request"},
		},
		{
			name:   "unclassified error",
			err:    errors.New("connection reset"),
			status: http.StatusInternalServerError,
			want:   map[string]any{"error": "connection reset"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, body := search(t, &fakeSearcher{err: tc.err}, http.MethodPost, `{"query":"orders"}`)

			assert.Equal(t, tc.status, res.StatusCode)
			assert.Equal(t, tc.want, body)
		})
	}
}

func TestHandlerRejectsAMissingResponse(t *testing.T) {
	res, body := search(t, &fakeSearcher{}, http.MethodPost, `{"query":"orders"}`)

	assert.Equal(t, http.StatusInternalServerError, res.StatusCode)
	assert.NotEmpty(t, body["error"])
}

func TestHandlerStatusPerReason(t *testing.T) {
	for reason, status := range map[catalog.ErrorReason]int{
		catalog.ReasonInvalidRequest:              http.StatusBadRequest,
		catalog.ReasonAuthenticationRequired:      http.StatusUnauthorized,
		catalog.ReasonInsufficientScope:           http.StatusForbidden,
		catalog.ReasonServiceDisabled:             http.StatusForbidden,
		catalog.ReasonPermissionDenied:            http.StatusForbidden,
		catalog.ReasonRateLimited:                 http.StatusTooManyRequests,
		catalog.ReasonCredentialAcquisitionFailed: http.StatusInternalServerError,
	} {
		t.Run(string(reason), func(t *testing.T) {
			res, body := search(t, &fakeSearcher{err: &catalog.SearchError{Reason: reason, Err: errors.New("failed")}}, http.MethodPost, `{"query":"orders"}`)

			assert.Equal(t, status, res.StatusCode)
			assert.Equal(t, string(reason), body["reason"])
		})
	}
}
