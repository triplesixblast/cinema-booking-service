package seed

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestSQLPasswordHashes(t *testing.T) {
	hashes := regexp.MustCompile(`\$2[aby]\$\d{2}\$[./A-Za-z0-9]{53}`).FindAllString(SQL(), -1)
	require.NotEmpty(t, hashes, "в сиде нет bcrypt-хешей")

	for _, hash := range hashes {
		require.NoError(t, bcrypt.CompareHashAndPassword([]byte(hash), []byte("password")),
			"хеш в сиде не подходит к паролю password")
	}
}

func TestSQLHasAdmin(t *testing.T) {
	assert.Contains(t, SQL(), "admin@cinema.local")
}
