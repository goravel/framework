package testing

import (
	"testing"

	"github.com/stretchr/testify/assert"

	contractsdriver "github.com/goravel/framework/contracts/database/driver"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/errors"
	mocksconfig "github.com/goravel/framework/mocks/config"
	mocksconsole "github.com/goravel/framework/mocks/console"
	mocksdriver "github.com/goravel/framework/mocks/database/driver"
	mocksorm "github.com/goravel/framework/mocks/database/orm"
	mocksdocker "github.com/goravel/framework/mocks/testing/docker"
)

func TestApplication_Docker(t *testing.T) {
	tests := []struct {
		name           string
		resolveOrm     func(t *testing.T) contractsorm.Orm
		config         func(t *testing.T) *mocksconfig.Config
		expectDatabase bool
		expectError    error
	}{
		{
			name:       "resolver supplies the Orm",
			resolveOrm: func(t *testing.T) contractsorm.Orm { return mocksorm.NewOrm(t) },
			config: func(t *testing.T) *mocksconfig.Config {
				driver := mocksdriver.NewDriver(t)
				driver.EXPECT().Docker().Return(mocksdocker.NewDatabaseDriver(t), nil).Once()

				config := mocksconfig.NewConfig(t)
				config.EXPECT().GetString("database.default").Return("primary").Once()
				config.EXPECT().Get("database.connections.primary.via").Return(func() (contractsdriver.Driver, error) {
					return driver, nil
				}).Once()

				return config
			},
			expectDatabase: true,
		},
		{
			name:        "resolver returns nil",
			resolveOrm:  func(*testing.T) contractsorm.Orm { return nil },
			config:      func(t *testing.T) *mocksconfig.Config { return mocksconfig.NewConfig(t) },
			expectError: errors.OrmFacadeNotSet.SetModule(errors.ModuleTesting),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			application := NewApplication(mocksconsole.NewArtisan(t), nil, tt.config(t), nil, nil, WithOrmResolver(func() contractsorm.Orm { return tt.resolveOrm(t) }))

			database, err := application.Docker().Database()

			assert.Equal(t, tt.expectError, err)
			assert.Equal(t, tt.expectDatabase, database != nil)
		})
	}
}
