package migrations

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFSContainsMigrations(t *testing.T) {
	files, err := fs.Glob(FS(), "*.sql")
	require.NoError(t, err)

	assert.Contains(t, files, "00001_schema.sql", "без директивы //go:embed файлы не попадут в бинарник")
	assert.Contains(t, files, "00002_triggers_procedures.sql")
}
