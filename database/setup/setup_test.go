package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/goravel/framework/packages"
	"github.com/goravel/framework/packages/options"
	"github.com/goravel/framework/support"
)

const appStub = `package bootstrap

import "github.com/goravel/framework/foundation"

func Boot() {
	foundation.Setup().Create()
}
`

var facadeNames = []string{"DB", "Orm", "Schema", "Seeder"}

const (
	configFile       = "config/database.go"
	dbFacadeFile     = "app/facades/db.go"
	ormFacadeFile    = "app/facades/orm.go"
	schemaFacadeFile = "app/facades/schema.go"
	seederFacadeFile = "app/facades/seeder.go"
)

// setupProject points the project root at a temporary application skeleton.
func setupProject(t *testing.T) string {
	t.Helper()

	relativePath := support.RelativePath
	t.Cleanup(func() { support.RelativePath = relativePath })
	support.RelativePath = t.TempDir()

	writeFile(t, filepath.Join(support.RelativePath, "bootstrap", "app.go"), appStub)

	return support.RelativePath
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(content)
}

// readOptionalFile returns the content of the file and whether it exists.
func readOptionalFile(t *testing.T, path string) (string, bool) {
	t.Helper()

	content, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", false
	}
	require.NoError(t, err)

	return string(content), true
}

// existingFiles returns the generated project files that exist under root.
func existingFiles(root string) []string {
	files := []string{}
	for _, file := range []string{configFile, dbFacadeFile, ormFacadeFile, schemaFacadeFile, seederFacadeFile} {
		if _, err := os.Stat(filepath.Join(root, file)); err == nil {
			files = append(files, file)
		}
	}

	return files
}

func install(t *testing.T, facade string) error {
	t.Helper()

	setup := packages.Setup([]string{"install", "--main-path=goravel", "--facade=" + facade})
	for _, action := range installActions(setup) {
		if err := action.Apply(options.Facade(facade)); err != nil {
			return err
		}
	}

	return nil
}

func uninstall(t *testing.T, facade string) error {
	t.Helper()

	setup := packages.Setup([]string{"uninstall", "--main-path=goravel", "--facade=" + facade})
	for _, action := range uninstallActions(setup) {
		if err := action.Apply(options.Facade(facade)); err != nil {
			return err
		}
	}

	return nil
}

const configAllKeys = `package config

import (
	"github.com/goravel/framework/facades"
)

func init() {
	config := facades.Config()
	config.Add("database", map[string]any{
		"default":        nil,
		"connections":    nil,
		"pool":           nil,
		"prepare_stmt":   nil,
		"slow_threshold": nil,
		"migrations":     nil,
	})
}
`

const configWithoutPrepareStmt = `package config

import (
	"github.com/goravel/framework/facades"
)

func init() {
	config := facades.Config()
	config.Add("database", map[string]any{
		"default":        nil,
		"connections":    nil,
		"pool":           nil,
		"slow_threshold": nil,
		"migrations":     nil,
	})
}
`

const configWithPrepareStmt = `package config

import (
	"github.com/goravel/framework/facades"
)

func init() {
	config := facades.Config()
	config.Add("database", map[string]any{
		"default":        nil,
		"connections":    nil,
		"pool":           nil,
		"slow_threshold": nil,
		"migrations":     nil,
		// Prepared statement cache configuration
		"prepare_stmt": map[string]any{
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
		},
	})
}
`

func TestInstallActions_Env(t *testing.T) {
	tests := []struct {
		name           string
		env            string
		hasEnvFiles    bool
		expected       string
		expectedExists bool
	}{
		{
			name:           "appends the database settings",
			env:            "APP_ENV=local",
			hasEnvFiles:    true,
			expected:       "APP_ENV=local\nDB_CONNECTION=\nDB_HOST=\nDB_PORT=\nDB_DATABASE=\nDB_USERNAME=\nDB_PASSWORD=\nDB_PREPARE_STMT=false\n",
			expectedExists: true,
		},
		{
			name:           "keeps the settings already there",
			env:            "DB_HOST=db",
			hasEnvFiles:    true,
			expected:       "DB_HOST=db",
			expectedExists: true,
		},
		{
			name: "does not create the files that are missing",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupProject(t)
			envPath := filepath.Join(root, ".env")
			envExamplePath := filepath.Join(root, ".env.example")
			if tt.hasEnvFiles {
				writeFile(t, envPath, tt.env)
				writeFile(t, envExamplePath, tt.env)
			}

			require.NoError(t, install(t, "DB"))

			content, exists := readOptionalFile(t, envPath)
			assert.Equal(t, tt.expected, content)
			assert.Equal(t, tt.expectedExists, exists)

			content, exists = readOptionalFile(t, envExamplePath)
			assert.Equal(t, tt.expected, content)
			assert.Equal(t, tt.expectedExists, exists)
		})
	}
}

func TestInstallActions_Config(t *testing.T) {
	tests := []struct {
		name     string
		existing string
		expected string
	}{
		{
			name:     "keeps the keys already there",
			existing: configAllKeys,
			expected: configAllKeys,
		},
		{
			name:     "adds the missing prepared statement key",
			existing: configWithoutPrepareStmt,
			expected: configWithPrepareStmt,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupProject(t)
			configPath := filepath.Join(root, "config", "database.go")
			writeFile(t, configPath, tt.existing)

			require.NoError(t, install(t, "DB"))

			assert.Equal(t, tt.expected, readFile(t, configPath))
		})
	}
}

func TestInstallActions_ProjectFiles(t *testing.T) {
	tests := []struct {
		name     string
		facades  []string
		expected []string
	}{
		{
			name:     "the DB facade",
			facades:  []string{"DB"},
			expected: []string{configFile, dbFacadeFile},
		},
		{
			name:     "every facade",
			facades:  facadeNames,
			expected: []string{configFile, dbFacadeFile, ormFacadeFile, schemaFacadeFile, seederFacadeFile},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupProject(t)

			for _, facade := range tt.facades {
				require.NoError(t, install(t, facade))
			}

			assert.Equal(t, tt.expected, existingFiles(root))
			assert.Contains(t, readFile(t, filepath.Join(root, configFile)), `"enabled": config.Env("DB_PREPARE_STMT", false),`)

			// Every generated file stays in the temporary project, never in the package directory.
			assert.NoDirExists(t, "config")
			assert.NoDirExists(t, "bootstrap")
			assert.NoDirExists(t, "app")
		})
	}
}

func TestUninstallActions_ProjectFiles(t *testing.T) {
	tests := []struct {
		name      string
		uninstall []string
		expected  []string
	}{
		{
			name:      "the DB facade",
			uninstall: []string{"DB"},
			expected:  []string{configFile, ormFacadeFile, schemaFacadeFile, seederFacadeFile},
		},
		{
			name:      "every facade",
			uninstall: facadeNames,
			expected:  []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupProject(t)

			for _, facade := range facadeNames {
				require.NoError(t, install(t, facade))
			}
			for _, facade := range tt.uninstall {
				require.NoError(t, uninstall(t, facade))
			}

			assert.Equal(t, tt.expected, existingFiles(root))
		})
	}
}

// A failing install calls osExit(1), which ends the test binary instead of failing the test.
func TestMain_Install(t *testing.T) {
	tests := []struct {
		name     string
		facade   string
		expected []string
	}{
		{
			name:     "installs the DB facade",
			facade:   "DB",
			expected: []string{configFile, dbFacadeFile},
		},
		{
			name:     "installs the Orm facade",
			facade:   "Orm",
			expected: []string{configFile, ormFacadeFile},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := setupProject(t)

			oldArgs := os.Args
			t.Cleanup(func() { os.Args = oldArgs })
			os.Args = []string{"setup", "install", "--facade=" + tt.facade, "--main-path=goravel"}

			main()

			assert.Equal(t, tt.expected, existingFiles(root))
		})
	}
}
