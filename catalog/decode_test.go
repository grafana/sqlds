package catalog

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeSearchRequestKeepsTheDecodeErrorChain(t *testing.T) {
	_, err := decodeSearchRequest(httptest.NewRequest(http.MethodPost, Route, strings.NewReader(`{"query":`)))

	searchErr, ok := errors.AsType[*SearchError](err)
	require.True(t, ok)
	assert.Equal(t, ReasonInvalidRequest, searchErr.Reason)
	assert.ErrorIs(t, err, io.ErrUnexpectedEOF)
}
