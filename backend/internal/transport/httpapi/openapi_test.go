package httpapi

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/triplesixblast/cinema-booking-service/backend/openapi"
)

var (
	routeParam  = regexp.MustCompile(`:(\w+)`)
	specMethods = []string{"get", "put", "post", "delete", "patch", "head", "options", "trace"}
)

// спека пишется вручную, поэтому сверяем её с роутером: описан каждый маршрут API и нет лишних
func TestSpecMatchesRoutes(t *testing.T) {
	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	require.NoError(t, yaml.Unmarshal(openapi.Spec, &spec))
	var documented []string
	for path, item := range spec.Paths {
		for method := range item {
			if slices.Contains(specMethods, method) {
				documented = append(documented, strings.ToUpper(method)+" "+path)
			}
		}
	}

	s, _ := newTestServer(t, testConfig(), nil)
	var routed []string
	for _, r := range s.echo.Router().Routes() {
		path, ok := strings.CutPrefix(r.Path, apiPrefix)
		if !ok || r.Method == echo.RouteNotFound {
			continue
		}
		routed = append(routed, r.Method+" "+routeParam.ReplaceAllString(path, "{$1}"))
	}

	require.NotEmpty(t, routed)
	assert.ElementsMatch(t, routed, documented)
}
