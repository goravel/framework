package ai

import (
	"context"

	"github.com/goravel/framework/ai/console"
	contractsai "github.com/goravel/framework/contracts/ai"
	"github.com/goravel/framework/contracts/binding"
	contractsconsole "github.com/goravel/framework/contracts/console"
	contractsfilesystem "github.com/goravel/framework/contracts/filesystem"
	"github.com/goravel/framework/contracts/foundation"
	contractshttpclient "github.com/goravel/framework/contracts/http/client"
)

var registeredApp foundation.Application

// makeAI resolves the AI facade from the application, and returns nil when the
// provider never registered.
func makeAI() contractsai.AI {
	if registeredApp == nil {
		return nil
	}

	return registeredApp.MakeAI()
}

// makeStorage resolves the storage facade from the application, and returns nil
// when the provider never registered.
func makeStorage() contractsfilesystem.Storage {
	if registeredApp == nil {
		return nil
	}

	return registeredApp.MakeStorage()
}

// makeHttp resolves the HTTP client factory from the application, and returns
// nil when the provider never registered.
func makeHttp() contractshttpclient.Factory {
	if registeredApp == nil {
		return nil
	}

	return registeredApp.MakeHttp()
}

type ServiceProvider struct{}

func (r *ServiceProvider) Relationship() binding.Relationship {
	return binding.Relationship{
		Bindings: []string{
			binding.AI,
		},
		Dependencies: binding.Bindings[binding.AI].Dependencies,
	}
}

func (r *ServiceProvider) Register(app foundation.Application) {
	registeredApp = app

	app.Singleton(binding.AI, func(app foundation.Application) (any, error) {
		config := app.MakeConfig()
		var aiConfig contractsai.Config
		if err := config.UnmarshalKey("ai", &aiConfig); err != nil {
			return nil, err
		}

		return NewApplication(context.Background(), aiConfig), nil
	})
}

func (r *ServiceProvider) Boot(app foundation.Application) {
	app.Commands([]contractsconsole.Command{
		&console.AgentMakeCommand{},
		&console.ToolMakeCommand{},
	})
}
