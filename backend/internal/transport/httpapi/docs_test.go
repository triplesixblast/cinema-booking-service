package httpapi

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/openapi"
)

func TestDocs(t *testing.T) {
	s, _ := newTestServer(t, testConfig(), nil)

	rec := do(t, s, http.MethodGet, "/docs", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "text/html; charset=UTF-8", rec.Header().Get("Content-Type"))
	assert.Contains(t, rec.Body.String(), `url: "/docs/openapi.yaml"`)
	assert.Contains(t, rec.Body.String(), `integrity="sha384-`)

	rec = do(t, s, http.MethodGet, "/docs/openapi.yaml", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/yaml", rec.Header().Get("Content-Type"))
	assert.Equal(t, openapi.Spec, rec.Body.Bytes())
}
