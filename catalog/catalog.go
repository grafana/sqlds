// Package catalog defines a shared catalog search contract for SQL data
// sources. A plugin implements Searcher and mounts Handler on Route in its own
// resource routes, such as sqlds.SQLDatasource.CustomRoutes. Clients then get
// the same request and response shape from every data source that searches.
package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// Route is the resource path that serves catalog search. Clients call it with
// POST /api/datasources/uid/<uid>/resources/search_catalog.
const Route = "/search_catalog"

const (
	// DefaultLimit is the result limit when a request sets none.
	DefaultLimit = 5
	// MaxLimit is the largest result limit a request can set.
	MaxLimit = 20
)

// Searcher searches the table metadata of the data source's vendor catalog,
// such as Google Knowledge Catalog for BigQuery.
//
// Implementations search with the identity the data source queries with,
// which under OAuth forwarding is the caller's token in req.Headers, and apply
// the data source's own restrictions before returning a result. Return a
// *SearchError to report a classified failure.
type Searcher interface {
	SearchCatalog(ctx context.Context, req SearchRequest) (*SearchResponse, error)
}

// SearchRequest is the body of a catalog search.
type SearchRequest struct {
	// Query is the search text, passed to the vendor unchanged. Required.
	Query string `json:"query"`
	// Kinds narrows the results. Empty means every kind the searcher supports.
	Kinds []EntryKind `json:"kinds,omitempty"`
	// Scope narrows the search to one catalog or schema.
	Scope *Scope `json:"scope,omitempty"`
	// Limit is the maximum number of results, from 1 to MaxLimit. Handler
	// sets it to DefaultLimit when a request sets none.
	Limit int `json:"limit,omitempty"`
	// Headers carries the caller's request headers, including any forwarded
	// identity. Handler fills it.
	Headers http.Header `json:"-"`
}

// Scope narrows a search. Each searcher maps the levels to its own terms.
type Scope struct {
	// Catalog is the outer level, such as a project, catalog or database.
	Catalog string `json:"catalog,omitempty"`
	// Schema is the inner level, such as a dataset or schema.
	Schema string `json:"schema,omitempty"`
}

// EntryKind is the kind of a catalog entry.
type EntryKind string

const (
	// KindSchema is a schema, dataset or database that holds tables.
	KindSchema EntryKind = "schema"
	// KindTable is a table.
	KindTable EntryKind = "table"
	// KindView is a view or materialized view.
	KindView EntryKind = "view"
)

var entryKinds = []EntryKind{KindSchema, KindTable, KindView}

// SearchResponse is the result of a catalog search.
type SearchResponse struct {
	// Results holds at most the request's limit of entries, best match first
	// unless Ranking is RankingNone.
	Results []Entry `json:"results"`
	// Source names the vendor API that answered, for example "google-knowledge-catalog".
	Source string `json:"source"`
	// Ranking says how Results are ordered.
	Ranking Ranking `json:"ranking"`
	// Incomplete reports that a page limit, a timeout or a partial scope may
	// have dropped matches. Handler sets it when it trims Results to the limit.
	Incomplete bool `json:"incomplete,omitempty"`
}

// Ranking says how a searcher ordered its results.
type Ranking string

const (
	// RankingSemantic orders results by meaning.
	RankingSemantic Ranking = "semantic"
	// RankingKeyword orders results by matching words.
	RankingKeyword Ranking = "keyword"
	// RankingNone returns pattern matches in no particular order.
	RankingNone Ranking = "none"
)

// Entry is one schema, table or view.
type Entry struct {
	Kind EntryKind `json:"kind"`
	// Name is the qualified name, written the way a query in this dialect references it.
	Name string `json:"name"`
	// Path holds the identifier parts, outermost first.
	Path []string `json:"path"`
	// Description is the entry's own description.
	Description string `json:"description,omitempty"`
	// ParentDescription is the description of the schema that holds the entry.
	ParentDescription string `json:"parentDescription,omitempty"`
	// Columns lists a table's or view's columns when ColumnsStatus is ColumnsAvailable.
	Columns       []Column      `json:"columns,omitempty"`
	ColumnsStatus ColumnsStatus `json:"columnsStatus,omitempty"`
	// Attributes holds vendor extras, such as location, owner or table type.
	Attributes map[string]string `json:"attributes,omitempty"`
}

// ColumnsStatus says whether an entry's columns were fetched.
type ColumnsStatus string

const (
	// ColumnsAvailable means Columns holds the entry's columns.
	ColumnsAvailable ColumnsStatus = "available"
	// ColumnsUnavailable means the searcher tried to fetch the columns and could not.
	ColumnsUnavailable ColumnsStatus = "unavailable"
	// ColumnsNotFetched means the searcher did not try, for example beyond the first few results.
	ColumnsNotFetched ColumnsStatus = "not_fetched"
)

// Column is a column of a table or view.
type Column struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	// Fields holds the fields of a nested record column.
	Fields []Column `json:"fields,omitempty"`
}

// ErrorReason is the machine-readable reason a catalog search failed.
type ErrorReason string

const (
	// ReasonInvalidRequest: the query is blank, or the limit or a kind is invalid.
	ReasonInvalidRequest ErrorReason = "invalid_request"
	// ReasonAuthenticationRequired: the vendor needs valid credentials, for example a signed-in user.
	ReasonAuthenticationRequired ErrorReason = "authentication_required"
	// ReasonInsufficientScope: the token lacks a scope the catalog API needs.
	ReasonInsufficientScope ErrorReason = "insufficient_scope"
	// ReasonServiceDisabled: the catalog API is not enabled for this account or project.
	ReasonServiceDisabled ErrorReason = "service_disabled"
	// ReasonPermissionDenied: the identity is not allowed to search.
	ReasonPermissionDenied ErrorReason = "permission_denied"
	// ReasonRateLimited: the vendor throttled the request.
	ReasonRateLimited ErrorReason = "rate_limited"
	// ReasonCredentialAcquisitionFailed: the plugin could not obtain a vendor token.
	ReasonCredentialAcquisitionFailed ErrorReason = "credential_acquisition_failed"
)

func (r ErrorReason) statusCode() int {
	switch r {
	case ReasonInvalidRequest:
		return http.StatusBadRequest
	case ReasonAuthenticationRequired:
		return http.StatusUnauthorized
	case ReasonInsufficientScope, ReasonServiceDisabled, ReasonPermissionDenied:
		return http.StatusForbidden
	case ReasonRateLimited:
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

// SearchError is a classified catalog search failure. Handler answers it with
// StatusCode when that is an error status from 400 to 599, and otherwise with
// the reason's status.
type SearchError struct {
	StatusCode int
	Reason     ErrorReason
	// Service names the vendor service that failed, when known, for example "dataplex.googleapis.com".
	Service string
	Err     error
}

// Error returns the underlying error's message, or the reason when there is
// no underlying error.
func (e *SearchError) Error() string {
	if e.Err == nil {
		return string(e.Reason)
	}
	return e.Err.Error()
}

// Unwrap returns the underlying error, so errors.Is and errors.As reach it.
func (e *SearchError) Unwrap() error { return e.Err }

func (e *SearchError) status() int {
	if e.StatusCode >= http.StatusBadRequest && e.StatusCode <= 599 {
		return e.StatusCode
	}
	return e.Reason.statusCode()
}

type errorBody struct {
	Error   string      `json:"error"`
	Reason  ErrorReason `json:"reason,omitempty"`
	Service string      `json:"service,omitempty"`
}

// Handler serves catalog search for searcher. Mount it on Route. It validates
// the request, passes the caller's headers and the request's context to
// searcher, and trims the results to the request's limit.
func Handler(searcher Searcher) http.HandlerFunc {
	return func(rw http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			rw.Header().Set("Allow", http.MethodPost)
			writeError(rw, &SearchError{
				StatusCode: http.StatusMethodNotAllowed,
				Reason:     ReasonInvalidRequest,
				Err:        fmt.Errorf("use POST, not %s", req.Method),
			})
			return
		}

		request, err := decodeSearchRequest(req)
		if err != nil {
			writeError(rw, err)
			return
		}

		response, err := searcher.SearchCatalog(req.Context(), request)
		if err != nil {
			writeError(rw, err)
			return
		}
		if response == nil {
			writeError(rw, errors.New("catalog search returned no response"))
			return
		}

		result := *response
		if result.Results == nil {
			result.Results = []Entry{}
		}
		if len(result.Results) > request.Limit {
			result.Results = result.Results[:request.Limit]
			result.Incomplete = true
		}
		writeJSON(rw, http.StatusOK, result)
	}
}

func decodeSearchRequest(req *http.Request) (SearchRequest, error) {
	var request SearchRequest
	if req.Body == nil {
		return request, invalidRequest("the request has no body")
	}
	if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
		return request, invalidRequest("read the request body: %w", err)
	}
	if err := validateSearchRequest(&request); err != nil {
		return request, err
	}
	request.Headers = req.Header.Clone()
	return request, nil
}

func validateSearchRequest(req *SearchRequest) error {
	if strings.TrimSpace(req.Query) == "" {
		return invalidRequest("query is required")
	}
	if req.Limit == 0 {
		req.Limit = DefaultLimit
	}
	if req.Limit < 1 || req.Limit > MaxLimit {
		return invalidRequest("limit must be between 1 and %d", MaxLimit)
	}
	for _, kind := range req.Kinds {
		if !slices.Contains(entryKinds, kind) {
			return invalidRequest("kind %q is not one of schema, table or view", kind)
		}
	}
	return nil
}

func invalidRequest(format string, args ...any) *SearchError {
	return &SearchError{Reason: ReasonInvalidRequest, Err: fmt.Errorf(format, args...)}
}

func writeError(rw http.ResponseWriter, err error) {
	searchErr, ok := errors.AsType[*SearchError](err)
	if !ok {
		writeJSON(rw, http.StatusInternalServerError, errorBody{Error: err.Error()})
		return
	}
	writeJSON(rw, searchErr.status(), errorBody{
		Error:   searchErr.Error(),
		Reason:  searchErr.Reason,
		Service: searchErr.Service,
	})
}

func writeJSON(rw http.ResponseWriter, status int, body any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	if err := json.NewEncoder(rw).Encode(body); err != nil {
		backend.Logger.Error("failed to write catalog search response", "error", err)
	}
}
