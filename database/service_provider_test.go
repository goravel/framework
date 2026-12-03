package database

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/goravel/framework/contracts/binding"
	contractsconfig "github.com/goravel/framework/contracts/config"
	contractsconsole "github.com/goravel/framework/contracts/console"
	contractsdatabase "github.com/goravel/framework/contracts/database"
	contractsdriver "github.com/goravel/framework/contracts/database/driver"
	contractsschema "github.com/goravel/framework/contracts/database/schema"
	contractsseeder "github.com/goravel/framework/contracts/database/seeder"
	"github.com/goravel/framework/contracts/foundation"
	contractslog "github.com/goravel/framework/contracts/log"
	databaseorm "github.com/goravel/framework/database/orm"
	mocksconfig "github.com/goravel/framework/mocks/config"
	mocksconsole "github.com/goravel/framework/mocks/console"
	mocksdriver "github.com/goravel/framework/mocks/database/driver"
	mocksorm "github.com/goravel/framework/mocks/database/orm"
	mocksschema "github.com/goravel/framework/mocks/database/schema"
	mocksseeder "github.com/goravel/framework/mocks/database/seeder"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	mockslog "github.com/goravel/framework/mocks/log"
)

func TestServiceProviderBoot(t *testing.T) {
	t.Run("registers commands through app.Commands", func(t *testing.T) {
		provider := &ServiceProvider{}
		app := mocksfoundation.NewApplication(t)
		config := mocksconfig.NewConfig(t)

		app.EXPECT().MakeArtisan().Return(mocksconsole.NewArtisan(t)).Once()
		app.EXPECT().MakeConfig().Return(config).Once()
		app.EXPECT().MakeLog().Return(mockslog.NewLog(t)).Once()
		app.EXPECT().MakeSchema().Return(mocksschema.NewSchema(t)).Once()
		app.EXPECT().MakeSeeder().Return(mocksseeder.NewFacade(t)).Once()
		config.EXPECT().GetString("database.migrations.table").Return("migrations").Once()

		expectedSignatures := []string{
			"make:migration",
			"migrate",
			"migrate:rollback",
			"migrate:reset",
			"migrate:refresh",
			"migrate:fresh",
			"migrate:status",
			"make:model",
			"make:observer",
			"db:seed",
			"make:seeder",
			"make:factory",
			"db:table",
			"db:show",
			"db:wipe",
		}
		app.EXPECT().Commands(mock.MatchedBy(func(commands []contractsconsole.Command) bool {
			signatures := make([]string, len(commands))
			for i, command := range commands {
				signatures[i] = command.Signature()
			}

			return assert.ObjectsAreEqual(expectedSignatures, signatures)
		})).Once()

		provider.Boot(app)
	})

	tests := []struct {
		name    string
		artisan func(t *testing.T) contractsconsole.Artisan
		config  func(t *testing.T) contractsconfig.Config
		log     func(t *testing.T) contractslog.Log
		schema  func(t *testing.T) contractsschema.Schema
		seeder  func(t *testing.T) contractsseeder.Facade
	}{
		{name: "artisan is nil", artisan: nilFactory[contractsconsole.Artisan]},
		{name: "config is nil", config: nilFactory[contractsconfig.Config]},
		{name: "log is nil", log: nilFactory[contractslog.Log]},
		{name: "schema is nil", schema: nilFactory[contractsschema.Schema]},
		{name: "seeder is nil", seeder: nilFactory[contractsseeder.Facade]},
	}

	for _, tt := range tests {
		t.Run("skips registration when "+tt.name, func(t *testing.T) {
			provider := &ServiceProvider{}
			app := mocksfoundation.NewApplication(t)

			app.EXPECT().MakeArtisan().Return(orDefault(t, tt.artisan, func(t *testing.T) contractsconsole.Artisan { return mocksconsole.NewArtisan(t) })).Once()
			app.EXPECT().MakeConfig().Return(orDefault(t, tt.config, func(t *testing.T) contractsconfig.Config { return mocksconfig.NewConfig(t) })).Once()
			app.EXPECT().MakeLog().Return(orDefault(t, tt.log, func(t *testing.T) contractslog.Log { return mockslog.NewLog(t) })).Once()
			app.EXPECT().MakeSchema().Return(orDefault(t, tt.schema, func(t *testing.T) contractsschema.Schema { return mocksschema.NewSchema(t) })).Once()
			app.EXPECT().MakeSeeder().Return(orDefault(t, tt.seeder, func(t *testing.T) contractsseeder.Facade { return mocksseeder.NewFacade(t) })).Once()

			// app.Commands is not expected; the mock fails the test if it is called.
			provider.Boot(app)
		})
	}
}

func TestServiceProviderRegister(t *testing.T) {
	tests := []struct {
		name    string
		binding string
		expect  func(t *testing.T, app *mocksfoundation.Application)
		assert  func(t *testing.T, app *mocksfoundation.Application, instance any)
	}{
		{
			name:    "Orm",
			binding: binding.Orm,
			expect: func(t *testing.T, app *mocksfoundation.Application) {
				config := mocksconfig.NewConfig(t)
				config.EXPECT().GetString("database.default").Return("primary").Once()
				config.EXPECT().Get("database.connections.primary.via").Return(nil).Once()
				app.EXPECT().MakeConfig().Return(config).Once()
				app.EXPECT().MakeLog().Return(mockslog.NewLog(t)).Once()
			},
			assert: func(t *testing.T, app *mocksfoundation.Application, instance any) {
				assert.IsType(t, &databaseorm.Orm{}, instance)

				// Fresh runs the rebuild callback wired by Register.
				app.EXPECT().Fresh(binding.Orm, binding.DB).Once()
				app.EXPECT().MakeOrm().Return(nil).Once()
				app.EXPECT().MakeDB().Return(nil).Once()

				instance.(*databaseorm.Orm).Fresh()
			},
		},
		{
			name:    "Schema",
			binding: binding.Schema,
			expect: func(t *testing.T, app *mocksfoundation.Application) {
				builtOrm := mocksorm.NewOrm(t)
				builtOrm.EXPECT().Name().Return("primary").Once()
				mockDriver := mocksdriver.NewDriver(t)
				mockDriver.EXPECT().Pool().Return(contractsdatabase.Pool{Writers: []contractsdatabase.Config{{}}}).Once()
				mockDriver.EXPECT().Grammar().Return(nil).Once()
				mockDriver.EXPECT().Processor().Return(nil).Once()
				config := mocksconfig.NewConfig(t)
				config.EXPECT().Get("database.connections.primary.via").Return(func() (contractsdriver.Driver, error) {
					return mockDriver, nil
				}).Once()
				app.EXPECT().MakeConfig().Return(config).Once()
				app.EXPECT().MakeLog().Return(mockslog.NewLog(t)).Once()
				app.EXPECT().MakeOrm().Return(builtOrm).Once()
			},
			assert: func(t *testing.T, app *mocksfoundation.Application, instance any) {
				resolvedOrm := mocksorm.NewOrm(t)
				app.EXPECT().MakeOrm().Return(resolvedOrm).Once()

				assert.Same(t, resolvedOrm, instance.(contractsschema.Schema).Orm())
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			factories := map[any]func(foundation.Application) (any, error){}
			app := mocksfoundation.NewApplication(t)
			for _, key := range []any{binding.Orm, binding.DB, binding.Schema, binding.Seeder} {
				app.EXPECT().Singleton(key, mock.MatchedBy(func(callback func(foundation.Application) (any, error)) bool { return callback != nil })).
					Run(func(abstract any, callback func(foundation.Application) (any, error)) { factories[abstract] = callback }).Once()
			}

			(&ServiceProvider{}).Register(app)
			tt.expect(t, app)

			instance, err := factories[tt.binding](app)

			require.NoError(t, err)
			tt.assert(t, app, instance)
		})
	}
}

func TestRebuildFrom(t *testing.T) {
	tests := []struct {
		name string
		keys []any
	}{
		{
			name: "forgets the keys then resolves the Orm and DB again",
			keys: []any{binding.Orm, binding.DB},
		},
		{
			name: "forgets a single key then resolves the Orm and DB again",
			keys: []any{binding.Orm},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := mocksfoundation.NewApplication(t)
			app.EXPECT().Fresh(tt.keys...).Once()
			app.EXPECT().MakeOrm().Return(nil).Once()
			app.EXPECT().MakeDB().Return(nil).Once()

			rebuildFrom(app)(tt.keys...)
		})
	}
}

func nilFactory[T any](*testing.T) T {
	var zero T
	return zero
}

func orDefault[T any](t *testing.T, override, fallback func(*testing.T) T) T {
	if override != nil {
		return override(t)
	}

	return fallback(t)
}
