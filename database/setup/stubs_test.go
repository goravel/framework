package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStubs_Config(t *testing.T) {
	tests := []struct {
		name        string
		key         string
		expected    Config
		expectedPre string
	}{
		{
			name: "declares the prepared statement cache after the pool",
			key:  "prepare_stmt",
			expected: Config{
				Key: "prepare_stmt",
				Value: `map[string]any{
					// Caches prepared statements per connection. Disable it when the
					// driver or a proxy in front of the database does not support
					// prepared statements.
					"enabled": config.Env("DB_PREPARE_STMT", false),
					// Sets the maximum number of prepared statements each connection keeps.
					// The least recently used statement is closed past this count.
					// Applies only when enabled.
					"max_size": config.Env("DB_PREPARE_STMT_MAX_SIZE", 1000),
					// Closes a cached prepared statement after it has lived this long.
					// Applies only when enabled.
					// Unit: Second
					"ttl": config.Env("DB_PREPARE_STMT_TTL", 3600),
		 }`,
				Annotations: []string{
					"Prepared statement cache configuration",
				},
			},
			expectedPre: "pool",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configs := Stubs{}.Config()

			var got Config
			var gotPre string
			for i, config := range configs {
				if config.Key == tt.key {
					got = config
					if i > 0 {
						gotPre = configs[i-1].Key
					}
				}
			}

			assert.Equal(t, tt.expected, got)
			assert.Equal(t, tt.expectedPre, gotPre)
		})
	}
}

func TestStubs_Env(t *testing.T) {
	tests := []struct {
		name     string
		expected string
	}{
		{
			name: "declares the database settings and the prepared statement switch",
			expected: `
DB_CONNECTION=
DB_HOST=
DB_PORT=
DB_DATABASE=
DB_USERNAME=
DB_PASSWORD=
DB_PREPARE_STMT=false
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, Stubs{}.Env())
		})
	}
}
