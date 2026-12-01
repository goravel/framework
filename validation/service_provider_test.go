package validation

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/goravel/framework/contracts/binding"
	contractsconsole "github.com/goravel/framework/contracts/console"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	mocksorm "github.com/goravel/framework/mocks/database/orm"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	"github.com/goravel/framework/validation/console"
)

func TestServiceProvider_Register(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "remembers the application and binds the facade"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			previous := registeredApp
			t.Cleanup(func() {
				registeredApp = previous
			})

			mockApp := mocksfoundation.NewApplication(t)
			mockApp.EXPECT().Singleton(binding.Validation, mock.MatchedBy(func(callback func(contractsfoundation.Application) (any, error)) bool { return callback != nil })).Once()

			(&ServiceProvider{}).Register(mockApp)

			assert.Same(t, mockApp, registeredApp)
		})
	}
}

func TestServiceProvider_Boot(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "builds the ORM and registers the commands"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			previousLangFacade := langFacade
			t.Cleanup(func() {
				langFacade = previousLangFacade
			})

			mockApp := mocksfoundation.NewApplication(t)
			mockApp.EXPECT().MakeOrm().Return(mocksorm.NewOrm(t)).Once()
			mockApp.EXPECT().LangPath().Return("lang").Once()
			mockApp.EXPECT().Commands([]contractsconsole.Command{
				console.NewLangPublishCommand("lang", LangFS),
				&console.RuleMakeCommand{},
				&console.FilterMakeCommand{},
			}).Once()

			(&ServiceProvider{}).Boot(mockApp)
		})
	}
}

func TestMakeOrm(t *testing.T) {
	first := mocksorm.NewOrm(t)
	second := mocksorm.NewOrm(t)
	mockApp := mocksfoundation.NewApplication(t)
	mockApp.EXPECT().MakeOrm().Return(first).Once()
	mockApp.EXPECT().MakeOrm().Return(second).Once()

	tests := []struct {
		name string
		app  contractsfoundation.Application
		want []contractsorm.Orm
	}{
		{name: "returns nil when the provider never registered", want: []contractsorm.Orm{nil, nil}},
		{name: "resolves the new instance after the binding is dropped", app: mockApp, want: []contractsorm.Orm{first, second}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			previous := registeredApp
			t.Cleanup(func() {
				registeredApp = previous
			})
			registeredApp = tt.app

			got := []contractsorm.Orm{makeOrm(), makeOrm()}

			for i := range tt.want {
				assert.True(t, tt.want[i] == got[i], "call %d returned the wrong instance", i+1)
			}
		})
	}
}
