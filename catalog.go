package sqlds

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

// CatalogSearchRoute is the resource path that serves catalog search. Clients
// call it with POST /api/datasources/uid/<uid>/resources/search_catalog.
const CatalogSearchRoute = "/search_catalog"

const (
	// CatalogSearchDefaultLimit is the result limit when a request sets none.
	CatalogSearchDefaultLimit = 5
	// CatalogSearchMaxLimit is the largest result limit a request can set.
	CatalogSearchMaxLimit = 20
)

// CatalogSearcher is an additional interface that could be implemented by driver.
// It searches the table metadata of the data source's vendor catalog, such as
// Google Knowledge Catalog for BigQuery. sqlds serves it on CatalogSearchRoute.
//
// Implementations search with the identity the data source queries with,
// which under OAuth forwarding is the caller's token in req.Headers, and apply
// the data source's own restrictions before returning a result. Return a
// *CatalogSearchError to report a classified failure.
type CatalogSearcher interface {
	SearchCatalog(ctx context.Context, req CatalogSearchRequest) (*CatalogSearchResponse, error)
}

// CatalogSearchRequest is the body of a catalog search.
type CatalogSearchRequest struct {
	// Query is the search text, passed to the vendor unchanged. Required.
	Query string `json:"query"`
	// Kinds narrows the results. Empty means every kind the driver supports.
	Kinds []CatalogEntryKind `json:"kinds,omitempty"`
	// Scope narrows the search to one catalog or schema.
	Scope *CatalogScope `json:"scope,omitempty"`
	// Limit is the maximum number of results, from 1 to CatalogSearchMaxLimit.
	// sqlds sets it to CatalogSearchDefaultLimit when a request sets none.
	Limit int `json:"limit,omitempty"`
	// Headers carries the caller's request headers, including any forwarded
	// identity. sqlds fills it.
	Headers http.Header `json:"-"`
}

// CatalogScope narrows a search. Each driver maps the levels to its own terms.
type CatalogScope struct {
	// Catalog is the outer level, such as a project, catalog or database.
	Catalog string `json:"catalog,omitempty"`
	// Schema is the inner level, such as a dataset or schema.
	Schema string `json:"schema,omitempty"`
}

// CatalogEntryKind is the kind of a catalog entry.
type CatalogEntryKind string

const (
	CatalogEntryKindSchema CatalogEntryKind = "schema"
	CatalogEntryKindTable  CatalogEntryKind = "table"
	CatalogEntryKindView   CatalogEntryKind = "view"
)

var catalogEntryKinds = []CatalogEntryKind{CatalogEntryKindSchema, CatalogEntryKindTable, CatalogEntryKindView}

// CatalogSearchResponse is the result of a catalog search.
type CatalogSearchResponse struct {
	// Results holds at most the request's limit of entries, best match first
	// unless Ranking is CatalogRankingNone.
	Results []CatalogEntry `json:"results"`
	// Source names the vendor API that answered, for example "google-knowledge-catalog".
	Source string `json:"source"`
	// Ranking says how Results are ordered.
	Ranking CatalogRanking `json:"ranking"`
	// Incomplete reports that a page limit, a timeout or a partial scope may
	// have dropped matches.
	Incomplete bool `json:"incomplete,omitempty"`
}

// CatalogRanking says how a driver ordered its results.
type CatalogRanking string

const (
	// CatalogRankingSemantic orders results by meaning.
	CatalogRankingSemantic CatalogRanking = "semantic"
	// CatalogRankingKeyword orders results by matching words.
	CatalogRankingKeyword CatalogRanking = "keyword"
	// CatalogRankingNone returns pattern matches in no particular order.
	CatalogRankingNone CatalogRanking = "none"
)

// CatalogEntry is one schema, table or view.
type CatalogEntry struct {
	Kind CatalogEntryKind `json:"kind"`
	// Name is the qualified name, written the way a query in this dialect references it.
	Name string `json:"name"`
	// Path holds the identifier parts, outermost first.
	Path []string `json:"path"`
	// Description is the entry's own description.
	Description string `json:"description,omitempty"`
	// ParentDescription is the description of the schema that holds the entry.
	ParentDescription string `json:"parentDescription,omitempty"`
	// Columns lists a table's or view's columns when ColumnsStatus is CatalogColumnsAvailable.
	Columns       []CatalogColumn      `json:"columns,omitempty"`
	ColumnsStatus CatalogColumnsStatus `json:"columnsStatus,omitempty"`
	// Attributes holds vendor extras, such as location, owner or table type.
	Attributes map[string]string `json:"attributes,omitempty"`
}

// CatalogColumnsStatus says whether an entry's columns were fetched.
type CatalogColumnsStatus string

const (
	CatalogColumnsAvailable   CatalogColumnsStatus = "available"
	CatalogColumnsUnavailable CatalogColumnsStatus = "unavailable"
	CatalogColumnsNotFetched  CatalogColumnsStatus = "not_fetched"
)

// CatalogColumn is a column of a table or view.
type CatalogColumn struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	// Fields holds the fields of a nested record column.
	Fields []CatalogColumn `json:"fields,omitempty"`
}

// CatalogSearchErrorReason is the machine-readable reason a catalog search failed.
type CatalogSearchErrorReason string

const (
	// CatalogSearchInvalidRequest: the query is blank, or the limit or a kind is invalid.
	CatalogSearchInvalidRequest CatalogSearchErrorReason = "invalid_request"
	// CatalogSearchAuthenticationRequired: the vendor needs valid credentials, for example a signed-in user.
	CatalogSearchAuthenticationRequired CatalogSearchErrorReason = "authentication_required"
	// CatalogSearchInsufficientScope: the token lacks a scope the catalog API needs.
	CatalogSearchInsufficientScope CatalogSearchErrorReason = "insufficient_scope"
	// CatalogSearchServiceDisabled: the catalog API is not enabled for this account or project.
	CatalogSearchServiceDisabled CatalogSearchErrorReason = "service_disabled"
	// CatalogSearchPermissionDenied: the identity is not allowed to search.
	CatalogSearchPermissionDenied CatalogSearchErrorReason = "permission_denied"
	// CatalogSearchRateLimited: the vendor throttled the request.
	CatalogSearchRateLimited CatalogSearchErrorReason = "rate_limited"
	// CatalogSearchNotSupported: the data source has no catalog search.
	CatalogSearchNotSupported CatalogSearchErrorReason = "not_supported"
	// CatalogSearchCredentialAcquisitionFailed: the plugin could not obtain a vendor token.
	CatalogSearchCredentialAcquisitionFailed CatalogSearchErrorReason = "credential_acquisition_failed"
)

func (r CatalogSearchErrorReason) statusCode() int {
	switch r {
	case CatalogSearchInvalidRequest:
		return http.StatusBadRequest
	case CatalogSearchAuthenticationRequired:
		return http.StatusUnauthorized
	case CatalogSearchInsufficientScope, CatalogSearchServiceDisabled, CatalogSearchPermissionDenied:
		return http.StatusForbidden
	case CatalogSearchRateLimited:
		return http.StatusTooManyRequests
	case CatalogSearchNotSupported:
		return http.StatusNotImplemented
	default:
		return http.StatusInternalServerError
	}
}

// CatalogSearchError is a classified catalog search failure. sqlds answers it
// with StatusCode, or with the reason's status when StatusCode is 0.
type CatalogSearchError struct {
	StatusCode int
	Reason     CatalogSearchErrorReason
	// Service names the vendor service that failed, when known, for example "dataplex.googleapis.com".
	Service string
	Err     error
}

func (e *CatalogSearchError) Error() string {
	if e.Err == nil {
		return string(e.Reason)
	}
	return e.Err.Error()
}

func (e *CatalogSearchError) Unwrap() error { return e.Err }

type catalogSearchErrorBody struct {
	Error   string                   `json:"error"`
	Reason  CatalogSearchErrorReason `json:"reason,omitempty"`
	Service string                   `json:"service,omitempty"`
}

// CatalogSearchHandler serves catalog search for searcher. sqlds registers it
// on CatalogSearchRoute for drivers that implement CatalogSearcher. Plugins
// that route resource calls themselves can mount it directly.
func CatalogSearchHandler(searcher CatalogSearcher) http.HandlerFunc {
	return func(rw http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost {
			rw.Header().Set("Allow", http.MethodPost)
			writeCatalogSearchError(rw, &CatalogSearchError{
				StatusCode: http.StatusMethodNotAllowed,
				Reason:     CatalogSearchInvalidRequest,
				Err:        fmt.Errorf("use POST, not %s", req.Method),
			})
			return
		}

		var request CatalogSearchRequest
		if req.Body == nil {
			writeCatalogSearchError(rw, invalidCatalogSearch("the request has no body"))
			return
		}
		if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
			writeCatalogSearchError(rw, invalidCatalogSearch("read the request body: %v", err))
			return
		}
		if err := validateCatalogSearchRequest(&request); err != nil {
			writeCatalogSearchError(rw, err)
			return
		}
		request.Headers = req.Header.Clone()

		response, err := searcher.SearchCatalog(req.Context(), request)
		if err != nil {
			writeCatalogSearchError(rw, err)
			return
		}
		if response == nil {
			writeCatalogSearchError(rw, errors.New("catalog search returned no response"))
			return
		}

		result := *response
		if result.Results == nil {
			result.Results = []CatalogEntry{}
		}
		if len(result.Results) > request.Limit {
			result.Results = result.Results[:request.Limit]
		}
		writeCatalogSearchJSON(rw, http.StatusOK, result)
	}
}

func validateCatalogSearchRequest(req *CatalogSearchRequest) error {
	if strings.TrimSpace(req.Query) == "" {
		return invalidCatalogSearch("query is required")
	}
	if req.Limit == 0 {
		req.Limit = CatalogSearchDefaultLimit
	}
	if req.Limit < 1 || req.Limit > CatalogSearchMaxLimit {
		return invalidCatalogSearch("limit must be between 1 and %d", CatalogSearchMaxLimit)
	}
	for _, kind := range req.Kinds {
		if !slices.Contains(catalogEntryKinds, kind) {
			return invalidCatalogSearch("kind %q is not one of schema, table or view", kind)
		}
	}
	return nil
}

func invalidCatalogSearch(format string, args ...any) *CatalogSearchError {
	return &CatalogSearchError{Reason: CatalogSearchInvalidRequest, Err: fmt.Errorf(format, args...)}
}

func writeCatalogSearchError(rw http.ResponseWriter, err error) {
	searchErr, ok := errors.AsType[*CatalogSearchError](err)
	if !ok {
		writeCatalogSearchJSON(rw, http.StatusInternalServerError, catalogSearchErrorBody{Error: err.Error()})
		return
	}
	status := searchErr.StatusCode
	if status == 0 {
		status = searchErr.Reason.statusCode()
	}
	writeCatalogSearchJSON(rw, status, catalogSearchErrorBody{
		Error:   searchErr.Error(),
		Reason:  searchErr.Reason,
		Service: searchErr.Service,
	})
}

func writeCatalogSearchJSON(rw http.ResponseWriter, status int, body any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	if err := json.NewEncoder(rw).Encode(body); err != nil {
		backend.Logger.Error("failed to write catalog search response", "error", err)
	}
}

// catalogSearchUnsupported answers catalog search for drivers that do not
// implement CatalogSearcher, so clients get a classified answer, not a 404.
func catalogSearchUnsupported(rw http.ResponseWriter, _ *http.Request) {
	writeCatalogSearchError(rw, &CatalogSearchError{
		Reason: CatalogSearchNotSupported,
		Err:    errors.New("this data source does not support catalog search"),
	})
}

// definesRoute reports whether routes has a pattern for path, with or without
// a method, such as "/search_catalog" or "POST /search_catalog".
func definesRoute(routes map[string]func(http.ResponseWriter, *http.Request), path string) bool {
	for pattern := range routes {
		_, patternPath, hasMethod := strings.Cut(pattern, " ")
		if !hasMethod {
			patternPath = pattern
		}
		if strings.TrimSpace(patternPath) == path {
			return true
		}
	}
	return false
}
