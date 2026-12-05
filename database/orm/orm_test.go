package orm

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/goravel/framework/contracts/binding"
)

func TestOrm_Fresh(t *testing.T) {
	tests := []struct {
		name       string
		expectKeys []any
	}{
		{
			name:       "forgets the Orm and DB bindings",
			expectKeys: []any{binding.Orm, binding.DB},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var keys []any
			orm := &Orm{fresh: func(key ...any) { keys = key }}

			orm.Fresh()

			assert.Equal(t, tt.expectKeys, keys)
		})
	}
}
