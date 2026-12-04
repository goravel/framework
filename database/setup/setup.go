package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/goravel/framework/contracts/facades"
	contractspackages "github.com/goravel/framework/contracts/packages"
	contractsmodify "github.com/goravel/framework/contracts/packages/modify"
	"github.com/goravel/framework/packages"
	"github.com/goravel/framework/packages/match"
	"github.com/goravel/framework/packages/modify"
	"github.com/goravel/framework/support/file"
	"github.com/goravel/framework/support/path"
	supportstubs "github.com/goravel/framework/support/stubs"
)

func main() {
	setup := packages.Setup(os.Args)

	setup.Install(installActions(setup)...).Uninstall(uninstallActions(setup)...).Execute()
}

func installActions(setup contractspackages.Setup) []contractsmodify.Apply {
	stubs := Stubs{}
	moduleImport := setup.Paths().Module().Import()
	configPackageName := setup.Paths().Config().Package()
	facadesImport := setup.Paths().Facades().Import()
	databaseConfigPath := path.Config("database.go")
	dbFacadePath := path.Facade("db.go")
	ormFacadePath := path.Facade("orm.go")
	schemaFacadePath := path.Facade("schema.go")
	seederFacadePath := path.Facade("seeder.go")
	databaseServiceProvider := "&database.ServiceProvider{}"
	facadesPackage := setup.Paths().Facades().Package()
	env := stubs.Env()

	databaseConfigContent, err := file.GetContent(databaseConfigPath)
	if err != nil {
		// If the file does not exist, use the default content
		databaseConfigContent = supportstubs.DatabaseConfig(configPackageName, facadesImport, facadesPackage)
	}

	installConfigActionsFunc := func() []contractsmodify.Action {
		var actions []contractsmodify.Action

		for _, config := range stubs.Config() {
			// Skip if the configuration already exists
			if strings.Contains(databaseConfigContent, fmt.Sprintf(`%q`, config.Key)) {
				continue
			}
			actions = append(actions, modify.AddConfig(config.Key, config.Value, config.Annotations...))
		}

		return actions
	}

	return []contractsmodify.Apply{
		// Create config/database.go
		modify.WhenFileNotExists(databaseConfigPath, modify.File(databaseConfigPath).Overwrite(supportstubs.DatabaseConfig(configPackageName, facadesImport, facadesPackage))),

		// Add database configuration to config/database.go
		modify.GoFile(databaseConfigPath).Find(match.Config("database")).Modify(installConfigActionsFunc()...),

		// Add the database service provider to the providers array in bootstrap/providers.go
		modify.WhenFileNotContains(path.Bootstrap("providers.go"), databaseServiceProvider, modify.RegisterProvider(moduleImport, databaseServiceProvider)),

		// Register the DB, Orm, Schema and Seeder facades
		modify.WhenFacade(facades.DB, modify.File(dbFacadePath).Overwrite(stubs.DBFacade(facadesPackage))),
		modify.WhenFacade(facades.Orm, modify.File(ormFacadePath).Overwrite(stubs.OrmFacade(facadesPackage))),
		modify.WhenFacade(facades.Schema, modify.File(schemaFacadePath).Overwrite(stubs.SchemaFacade(facadesPackage))),
		modify.WhenFacade(facades.Seeder, modify.File(seederFacadePath).Overwrite(stubs.SeederFacade(facadesPackage))),

		// Add configurations to the .env and .env.example files
		modify.WhenFileExists(path.Base(".env"), modify.WhenFileNotContains(path.Base(".env"), "DB_HOST", modify.File(path.Base(".env")).Append(env))),
		modify.WhenFileExists(path.Base(".env.example"), modify.WhenFileNotContains(path.Base(".env.example"), "DB_HOST", modify.File(path.Base(".env.example")).Append(env))),
	}
}

func uninstallActions(setup contractspackages.Setup) []contractsmodify.Apply {
	stubs := Stubs{}
	moduleImport := setup.Paths().Module().Import()
	configPackageName := setup.Paths().Config().Package()
	facadesImport := setup.Paths().Facades().Import()
	databaseConfigPath := path.Config("database.go")
	dbFacadePath := path.Facade("db.go")
	ormFacadePath := path.Facade("orm.go")
	schemaFacadePath := path.Facade("schema.go")
	seederFacadePath := path.Facade("seeder.go")
	databaseServiceProvider := "&database.ServiceProvider{}"
	facadesPackage := setup.Paths().Facades().Package()

	databaseConfigContent, err := file.GetContent(databaseConfigPath)
	if err != nil {
		// If the file does not exist, use the default content
		databaseConfigContent = supportstubs.DatabaseConfig(configPackageName, facadesImport, facadesPackage)
	}

	uninstallConfigActionsFunc := func() []contractsmodify.Action {
		var actions []contractsmodify.Action

		for _, config := range stubs.Config() {
			// Skip if the configuration does not exist
			if !strings.Contains(databaseConfigContent, fmt.Sprintf(`%q`, config.Key)) {
				continue
			}
			actions = append(actions, modify.RemoveConfig(config.Key))
		}

		return actions
	}

	return []contractsmodify.Apply{
		modify.WhenNoFacades([]string{facades.DB, facades.Orm, facades.Schema, facades.Seeder},
			// Remove the database service provider from the providers array in bootstrap/providers.go
			modify.UnregisterProvider(moduleImport, databaseServiceProvider),

			// Remove database configuration from config/database.go
			modify.GoFile(databaseConfigPath).Find(match.Config("database")).Modify(uninstallConfigActionsFunc()...).Format(),

			// Remove config/database.go
			modify.When(func(_ map[string]any) bool {
				content, err := file.GetContent(databaseConfigPath)
				if err != nil {
					return false
				}
				return content == supportstubs.DatabaseConfig(configPackageName, facadesImport, facadesPackage)
			}, modify.File(databaseConfigPath).Remove()),
		),

		// Remove the DB, Orm, Schema and Seeder facades
		modify.WhenFacade(facades.Seeder, modify.File(seederFacadePath).Remove()),
		modify.WhenFacade(facades.Schema, modify.File(schemaFacadePath).Remove()),
		modify.WhenFacade(facades.Orm, modify.File(ormFacadePath).Remove()),
		modify.WhenFacade(facades.DB, modify.File(dbFacadePath).Remove()),
	}
}
