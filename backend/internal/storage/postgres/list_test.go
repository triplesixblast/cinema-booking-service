package postgres

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLikePattern(t *testing.T) {
	tests := []struct {
		search string
		want   string
	}{
		{"кот", "%кот%"},
		{"100%", `%100\%%`},
		{"a_b", `%a\_b%`},
		{`C:\path`, `%C:\\path%`},
	}
	for _, tt := range tests {
		t.Run(tt.search, func(t *testing.T) {
			got := likePattern(tt.search)
			if assert.NotNil(t, got) {
				assert.Equal(t, tt.want, *got)
			}
		})
	}

	assert.Nil(t, likePattern(""), "пустой поиск — без фильтра")
}
