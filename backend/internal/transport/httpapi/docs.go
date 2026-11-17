package httpapi

import (
	_ "embed"
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/triplesixblast/cinema-booking-service/backend/openapi"
)

const docsPath = "/docs"

// Swagger UI грузится с CDN, integrity не даст подменить файлы
//
//go:embed docs.html
var docsPage []byte

func docs(c *echo.Context) error {
	return c.HTMLBlob(http.StatusOK, docsPage)
}

func spec(c *echo.Context) error {
	return c.Blob(http.StatusOK, "application/yaml", openapi.Spec)
}
