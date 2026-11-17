package postgres

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSplitQueries(t *testing.T) {
	src := `-- общий комментарий файла
-- name: First :many
SELECT 1
  FROM a;

-- name: Second :one
SELECT 2;
`
	assert.Equal(t, map[string]string{
		"First":  "SELECT 1\n  FROM a;",
		"Second": "SELECT 2;",
	}, splitQueries(src))
}

func TestReportQueries(t *testing.T) {
	assert.Len(t, reportSQL, 8, "в reports.sql запрос без отчёта или отчёт без запроса")
	for name, sql := range reportSQL {
		assert.True(t, strings.HasPrefix(sql, "SELECT "), name)
		assert.True(t, strings.HasSuffix(sql, ";"), name)
		assert.Equal(t, 1, strings.Count(sql, ";"), "%s: захвачен соседний запрос", name)
	}
	assert.Contains(t, customerTicketsReport.sql, "c.email       = $1")
}
