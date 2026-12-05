package schema

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	contractsdatabase "github.com/goravel/framework/contracts/database"
	contractsdriver "github.com/goravel/framework/contracts/database/driver"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	contractsschema "github.com/goravel/framework/contracts/database/schema"
	mocksconfig "github.com/goravel/framework/mocks/config"
	mocksdriver "github.com/goravel/framework/mocks/database/driver"
	mocksorm "github.com/goravel/framework/mocks/database/orm"
)

type User struct {
	ID int64 `gorm:"primaryKey"`
}

type Address struct {
	ID int64 `gorm:"primaryKey"`
}

type Relation struct {
	UserID    int64 `gorm:"primaryKey"`
	AddressID int64 `gorm:"primaryKey"`
}

func defaultModels() []any {
	return []any{&User{}}
}

type SchemaTestSuite struct {
	suite.Suite
}

func TestSchemaTestSuite(t *testing.T) {
	suite.Run(t, new(SchemaTestSuite))
}

func (r *SchemaTestSuite) TestExtendGoTypes() {
	defaultLen := len(defaultGoTypes())
	tests := []struct {
		name      string
		overrides []contractsschema.GoType
		assert    func(schema *Schema)
	}{
		{
			name:      "empty_overrides",
			overrides: nil,
			assert: func(schema *Schema) {
				r.Equal(defaultLen, len(schema.goTypes), "goTypes length should remain unchanged with nil overrides")
			},
		},
		{
			name: "add_single_new_type",
			overrides: []contractsschema.GoType{
				{Pattern: "custom_type", Type: "CustomType", NullType: "*CustomType", Import: "github.com/custom/pkg"},
			},
			assert: func(schema *Schema) {
				r.Equal(defaultLen+1, len(schema.goTypes), "goTypes length should increase by 1")

				customType, found := findGoTypeByPattern("custom_type", schema.goTypes)
				r.True(found, "custom_type should be found in goTypes")
				r.Equal("CustomType", customType.Type, "Type should match")
				r.Equal("*CustomType", customType.NullType, "NullType should match")
				r.Equal("github.com/custom/pkg", customType.Import, "Import should match")
			},
		},
		{
			name: "add_multiple_new_types",
			overrides: []contractsschema.GoType{
				{Pattern: "type1", Type: "Type1", NullType: "*Type1", Import: "pkg1"},
				{Pattern: "type2", Type: "Type2", NullType: "*Type2", Import: "pkg2"},
			},
			assert: func(schema *Schema) {
				r.Equal(defaultLen+2, len(schema.goTypes), "goTypes length should increase by 2")

				type1, found := findGoTypeByPattern("type1", schema.goTypes)
				r.True(found, "type1 should be found in goTypes")
				r.Equal("Type1", type1.Type, "Type should match for type1")

				type2, found := findGoTypeByPattern("type2", schema.goTypes)
				r.True(found, "type2 should be found in goTypes")
				r.Equal("Type2", type2.Type, "Type should match for type2")
			},
		},
		{
			name: "override_existing_type_fully",
			overrides: []contractsschema.GoType{
				{Pattern: "(?i)^uuid$", Type: "custom.UUID", NullType: "*custom.UUID", Import: "custom/uuid", NullImport: "custom/uuid/null"},
			},
			assert: func(schema *Schema) {
				r.Equal(defaultLen, len(schema.goTypes), "goTypes length should remain unchanged when overriding")

				// Find the overridden type
				uuidType, found := findGoTypeByPattern("(?i)^uuid$", schema.goTypes)
				r.True(found, "uuid type should be found in goTypes")
				r.Equal("custom.UUID", uuidType.Type, "Type should be overridden")
				r.Equal("*custom.UUID", uuidType.NullType, "NullType should be overridden")
				r.Equal("custom/uuid", uuidType.Import, "Import should be overridden")
				r.Equal("custom/uuid/null", uuidType.NullImport, "NullImport should be overridden")
			},
		},
		{
			name: "override_existing_type_partially",
			overrides: []contractsschema.GoType{
				{Pattern: "(?i)^timestamp$", Type: "time.Time", NullType: "", Import: "time"},
			},
			assert: func(schema *Schema) {
				timestampType, found := findGoTypeByPattern("(?i)^timestamp$", schema.goTypes)
				r.True(found, "timestamp type should be found in goTypes")
				r.Equal("time.Time", timestampType.Type, "Type should be overridden")
				r.Equal("time", timestampType.Import, "Import should be overridden")

				originalTimestamp, _ := findGoTypeByPattern("(?i)^timestamp$", defaultGoTypes())
				r.Equal(originalTimestamp.NullType, timestampType.NullType, "NullType should remain unchanged")
			},
		},
		{
			name: "mix_new_and_override",
			overrides: []contractsschema.GoType{
				{Pattern: "new_pattern", Type: "NewType", NullType: "*NewType"},
				{Pattern: "(?i)^json$", Type: "CustomJSON", NullType: "*CustomJSON"},
			},
			assert: func(schema *Schema) {
				r.Equal(defaultLen+1, len(schema.goTypes), "goTypes length should increase by 1")

				// Check new type
				newType, found := findGoTypeByPattern("new_pattern", schema.goTypes)
				r.True(found, "new_pattern should be found in goTypes")
				r.Equal("NewType", newType.Type, "Type should match for new pattern")

				// Check overridden type
				jsonType, found := findGoTypeByPattern("(?i)^json$", schema.goTypes)
				r.True(found, "json type should be found in goTypes")
				r.Equal("CustomJSON", jsonType.Type, "Type should be overridden for json")
				r.Equal("*CustomJSON", jsonType.NullType, "NullType should be overridden for json")
			},
		},
		{
			name: "multiple_overrides_for_same_pattern",
			overrides: []contractsschema.GoType{
				{Pattern: "(?i)^uuid$", Type: "FirstUUID", NullType: "*FirstUUID"},
				{Pattern: "(?i)^uuid$", Type: "LastUUID", NullType: "*LastUUID"},
			},
			assert: func(schema *Schema) {
				uuidType, found := findGoTypeByPattern("(?i)^uuid$", schema.goTypes)
				r.True(found, "uuid type should be found in goTypes")
				r.Equal("LastUUID", uuidType.Type, "Type should be set to the last override value")
				r.Equal("*LastUUID", uuidType.NullType, "NullType should be set to the last override value")
			},
		},
	}

	for _, test := range tests {
		r.Run(test.name, func() {
			schema := getSchema()
			schema.extendGoTypes(test.overrides)
			test.assert(schema)
		})
	}
}

func (r *SchemaTestSuite) TestExtendModels() {
	defaultLen := len(defaultModels())
	tests := []struct {
		name      string
		overrides []any
		assert    func(schema *Schema)
	}{
		{
			name:      "empty_overrides",
			overrides: nil,
			assert: func(schema *Schema) {
				r.Equal(defaultLen, len(schema.models), "models length should remain unchanged with nil overrides")
			},
		},
		{
			name:      "add_single_new_model",
			overrides: []any{&Address{}},
			assert: func(schema *Schema) {
				r.Equal(defaultLen+1, len(schema.models), "models length should increase by 1")

				addressModel := schema.GetModel("schema.Address")
				r.NotNil(addressModel, "Address model should not be nil")
			},
		},
		{
			name:      "add_multiple_new_models",
			overrides: []any{&Address{}, &Relation{}},
			assert: func(schema *Schema) {
				r.Equal(defaultLen+2, len(schema.models), "models length should increase by 2")

				addressModel := schema.GetModel("schema.Address")
				r.NotNil(addressModel, "Address model should not be nil")

				relationModel := schema.GetModel("schema.Relation")
				r.NotNil(relationModel, "Relation model should not be nil")
			},
		},
		{
			name:      "duplicate_model_ignored",
			overrides: []any{&User{}},
			assert: func(schema *Schema) {
				r.Equal(defaultLen, len(schema.models), "models length should remain unchanged for duplicates")

				userModel := schema.GetModel("schema.User")
				r.NotNil(userModel, "User model should not be nil")
			},
		},
	}

	for _, test := range tests {
		r.Run(test.name, func() {
			schema := getSchema()
			schema.extendModels(test.overrides)
			test.assert(schema)
		})
	}
}

func (r *SchemaTestSuite) TestConnectionUsesConnectionDriver() {
	mockConfig := mocksconfig.NewConfig(r.T())
	mockOrm := mocksorm.NewOrm(r.T())
	mockConnectionOrm := mocksorm.NewOrm(r.T())
	mockDriver := mocksdriver.NewDriver(r.T())
	mockGrammar := mocksdriver.NewGrammar(r.T())
	mockProcessor := mocksdriver.NewProcessor(r.T())

	mockConfig.EXPECT().Get("database.connections.analytics.via").Return(func() (contractsdriver.Driver, error) {
		return mockDriver, nil
	}).Once()
	mockOrm.EXPECT().Connection("analytics").Return(mockConnectionOrm).Once()
	mockDriver.EXPECT().Pool().Return(contractsdatabase.Pool{Writers: []contractsdatabase.Config{{Prefix: "tenant_", Schema: "reporting"}}}).Once()
	mockDriver.EXPECT().Grammar().Return(mockGrammar).Once()
	mockDriver.EXPECT().Processor().Return(mockProcessor).Once()

	schema := &Schema{
		config: mockConfig,
		orm:    mockOrm,
	}

	got, ok := schema.Connection("analytics").(*Schema)
	r.Require().True(ok)
	r.Same(mockConnectionOrm, got.orm)
	r.Same(mockDriver, got.driver)
	r.Same(mockGrammar, got.grammar)
	r.Same(mockProcessor, got.processor)
	r.Equal("tenant_", got.prefix)
	r.Equal("reporting", got.schema)
}

func (r *SchemaTestSuite) TestSetConnectionUsesConnectionDriver() {
	mockConfig := mocksconfig.NewConfig(r.T())
	mockOrm := mocksorm.NewOrm(r.T())
	mockConnectionOrm := mocksorm.NewOrm(r.T())
	mockDriver := mocksdriver.NewDriver(r.T())
	mockGrammar := mocksdriver.NewGrammar(r.T())
	mockProcessor := mocksdriver.NewProcessor(r.T())

	mockConfig.EXPECT().Get("database.connections.analytics.via").Return(func() (contractsdriver.Driver, error) {
		return mockDriver, nil
	}).Once()
	mockOrm.EXPECT().Connection("analytics").Return(mockConnectionOrm).Once()
	mockDriver.EXPECT().Pool().Return(contractsdatabase.Pool{Writers: []contractsdatabase.Config{{Prefix: "tenant_", Schema: "reporting"}}}).Once()
	mockDriver.EXPECT().Grammar().Return(mockGrammar).Once()
	mockDriver.EXPECT().Processor().Return(mockProcessor).Once()

	schema := &Schema{
		config: mockConfig,
		orm:    mockOrm,
	}

	schema.SetConnection("analytics")
	r.Same(mockConnectionOrm, schema.orm)
	r.Same(mockDriver, schema.driver)
	r.Same(mockGrammar, schema.grammar)
	r.Same(mockProcessor, schema.processor)
	r.Equal("tenant_", schema.prefix)
	r.Equal("reporting", schema.schema)
}

func getSchema() *Schema {
	schema := &Schema{
		goTypes:          defaultGoTypes(),
		modelsByFullName: make(map[string]any),
	}
	schema.Extend(contractsschema.Extension{
		Models: defaultModels(),
	})
	return schema
}

func TestSchema_Orm(t *testing.T) {
	resolverOption := func(resolve func() contractsorm.Orm) []Option {
		return []Option{WithOrmResolver(resolve)}
	}

	tests := []struct {
		name      string
		options   func(resolve func() contractsorm.Orm) []Option
		switchTo  []string
		expectOrm string
	}{
		{
			name:      "uses the built Orm without a resolver",
			options:   func(func() contractsorm.Orm) []Option { return nil },
			expectOrm: "built",
		},
		{
			name:      "uses the built Orm with a nil resolver",
			options:   func(func() contractsorm.Orm) []Option { return []Option{WithOrmResolver(nil)} },
			expectOrm: "built",
		},
		{
			name:      "resolves the Orm replaced by Fresh",
			options:   resolverOption,
			expectOrm: "fresh",
		},
		{
			name:      "derives a switched connection from the Orm replaced by Fresh",
			options:   resolverOption,
			switchTo:  []string{"analytics"},
			expectOrm: "analytics",
		},
		{
			name:      "resolves the Orm again after switching back to the built connection",
			options:   resolverOption,
			switchTo:  []string{"analytics", "primary"},
			expectOrm: "fresh",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orms := map[string]*mocksorm.Orm{
				"built":     mocksorm.NewOrm(t),
				"fresh":     mocksorm.NewOrm(t),
				"analytics": mocksorm.NewOrm(t),
				"primary":   mocksorm.NewOrm(t),
			}
			mockConfig := mocksconfig.NewConfig(t)
			newDriver := func() *mocksdriver.Driver {
				mockDriver := mocksdriver.NewDriver(t)
				mockDriver.EXPECT().Pool().Return(contractsdatabase.Pool{Writers: []contractsdatabase.Config{{}}}).Once()
				mockDriver.EXPECT().Grammar().Return(nil).Once()
				mockDriver.EXPECT().Processor().Return(nil).Once()

				return mockDriver
			}

			for _, name := range tt.switchTo {
				mockDriver := newDriver()
				mockConfig.EXPECT().Get("database.connections." + name + ".via").Return(func() (contractsdriver.Driver, error) {
					return mockDriver, nil
				}).Once()
				orms["fresh"].EXPECT().Connection(name).Return(orms[name]).Once()
				orms["fresh"].EXPECT().Name().Return("primary").Once()
				orms[name].EXPECT().Name().Return(name).Once()
			}

			schema, err := NewSchema(mockConfig, nil, orms["built"], newDriver(), nil, tt.options(func() contractsorm.Orm {
				return orms["fresh"]
			})...)
			require.NoError(t, err)

			for _, name := range tt.switchTo {
				schema.SetConnection(name)
			}

			assert.Same(t, orms[tt.expectOrm], schema.Orm())
		})
	}
}

func TestSchema_GetOrm(t *testing.T) {
	// The transaction callback is a runtime closure that cannot be compared, so the rows only verify
	// which Orm runs the transaction.
	anyTransaction := mock.MatchedBy(func(func(contractsorm.Query) error) bool { return true })
	// expectScan expects a raw query scanned into dest through the Orm.
	expectScan := func(orm *mocksorm.Orm, query *mocksorm.Query, sql string, dest any) {
		orm.EXPECT().Query().Return(query).Once()
		query.EXPECT().Raw(sql).Return(query).Once()
		query.EXPECT().Scan(dest).Return(nil).Once()
	}

	tests := []struct {
		name   string
		expect func(orm *mocksorm.Orm, query *mocksorm.Query, grammar *mocksdriver.Grammar, processor *mocksdriver.Processor)
		call   func(schema *Schema) error
	}{
		{
			name: "DropAllTables",
			expect: func(orm *mocksorm.Orm, query *mocksorm.Query, grammar *mocksdriver.Grammar, _ *mocksdriver.Processor) {
				orm.EXPECT().DatabaseName().Return("db").Once()
				grammar.EXPECT().CompileTables("db").Return("tables").Once()
				expectScan(orm, query, "tables", new([]contractsdriver.Table))
				grammar.EXPECT().CompileDropAllTables("", []contractsdriver.Table(nil)).Return([]string{"drop"}).Once()
				orm.EXPECT().Transaction(anyTransaction).Return(nil).Once()
			},
			call: func(schema *Schema) error { return schema.DropAllTables() },
		},
		{
			name: "DropAllTypes",
			expect: func(orm *mocksorm.Orm, query *mocksorm.Query, grammar *mocksdriver.Grammar, processor *mocksdriver.Processor) {
				grammar.EXPECT().CompileTypes().Return("types").Once()
				expectScan(orm, query, "types", new([]contractsdriver.Type))
				processor.EXPECT().ProcessTypes([]contractsdriver.Type(nil)).Return(nil).Once()
				orm.EXPECT().Transaction(anyTransaction).Return(nil).Once()
			},
			call: func(schema *Schema) error { return schema.DropAllTypes() },
		},
		{
			name: "DropAllViews",
			expect: func(orm *mocksorm.Orm, query *mocksorm.Query, grammar *mocksdriver.Grammar, _ *mocksdriver.Processor) {
				orm.EXPECT().DatabaseName().Return("db").Once()
				grammar.EXPECT().CompileViews("db").Return("views").Once()
				expectScan(orm, query, "views", new([]contractsdriver.View))
				grammar.EXPECT().CompileDropAllViews("", []contractsdriver.View(nil)).Return([]string{"drop"}).Once()
				orm.EXPECT().Transaction(anyTransaction).Return(nil).Once()
			},
			call: func(schema *Schema) error { return schema.DropAllViews() },
		},
		{
			name: "GetColumns",
			expect: func(orm *mocksorm.Orm, query *mocksorm.Query, grammar *mocksdriver.Grammar, processor *mocksdriver.Processor) {
				grammar.EXPECT().CompileColumns("", "users").Return("columns", nil).Once()
				expectScan(orm, query, "columns", new([]contractsdriver.DBColumn))
				processor.EXPECT().ProcessColumns([]contractsdriver.DBColumn(nil)).Return(nil).Once()
			},
			call: func(schema *Schema) error {
				_, err := schema.GetColumns("users")

				return err
			},
		},
		{
			name: "GetForeignKeys",
			expect: func(orm *mocksorm.Orm, query *mocksorm.Query, grammar *mocksdriver.Grammar, processor *mocksdriver.Processor) {
				grammar.EXPECT().CompileForeignKeys("", "users").Return("foreign keys").Once()
				expectScan(orm, query, "foreign keys", new([]contractsdriver.DBForeignKey))
				processor.EXPECT().ProcessForeignKeys([]contractsdriver.DBForeignKey(nil)).Return(nil).Once()
			},
			call: func(schema *Schema) error {
				_, err := schema.GetForeignKeys("users")

				return err
			},
		},
		{
			name: "GetIndexes",
			expect: func(orm *mocksorm.Orm, query *mocksorm.Query, grammar *mocksdriver.Grammar, processor *mocksdriver.Processor) {
				grammar.EXPECT().CompileIndexes("", "users").Return("indexes", nil).Once()
				expectScan(orm, query, "indexes", new([]contractsdriver.DBIndex))
				processor.EXPECT().ProcessIndexes([]contractsdriver.DBIndex(nil)).Return(nil).Once()
			},
			call: func(schema *Schema) error {
				_, err := schema.GetIndexes("users")

				return err
			},
		},
		{
			name: "Prune",
			expect: func(orm *mocksorm.Orm, query *mocksorm.Query, grammar *mocksdriver.Grammar, _ *mocksdriver.Processor) {
				orm.EXPECT().DatabaseName().Return("db").Once()
				grammar.EXPECT().CompilePrune("db").Return("prune").Once()
				orm.EXPECT().Query().Return(query).Once()
				query.EXPECT().Exec("prune").Return(nil, nil).Once()
			},
			call: func(schema *Schema) error { return schema.Prune() },
		},
		{
			name: "Sql",
			expect: func(orm *mocksorm.Orm, query *mocksorm.Query, _ *mocksdriver.Grammar, _ *mocksdriver.Processor) {
				orm.EXPECT().Query().Return(query).Once()
				query.EXPECT().Exec("sql").Return(nil, nil).Once()
			},
			call: func(schema *Schema) error { return schema.Sql("sql") },
		},
		{
			name: "Table in a transaction",
			expect: func(orm *mocksorm.Orm, query *mocksorm.Query, grammar *mocksdriver.Grammar, _ *mocksdriver.Processor) {
				orm.EXPECT().Query().Return(query).Times(2)
				query.EXPECT().InTransaction().Return(true).Once()
				grammar.EXPECT().GetAttributeCommands().Return(nil).Once()
			},
			call: func(schema *Schema) error {
				return schema.Table("users", func(contractsschema.Blueprint) {})
			},
		},
		{
			name: "Table outside a transaction",
			expect: func(orm *mocksorm.Orm, query *mocksorm.Query, _ *mocksdriver.Grammar, _ *mocksdriver.Processor) {
				orm.EXPECT().Query().Return(query).Once()
				query.EXPECT().InTransaction().Return(false).Once()
				orm.EXPECT().Transaction(anyTransaction).Return(nil).Once()
			},
			call: func(schema *Schema) error {
				return schema.Table("users", func(contractsschema.Blueprint) {})
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orm := mocksorm.NewOrm(t)
			grammar := mocksdriver.NewGrammar(t)
			processor := mocksdriver.NewProcessor(t)
			schema := &Schema{
				grammar:    grammar,
				processor:  processor,
				resolveOrm: func() contractsorm.Orm { return orm },
			}
			tt.expect(orm, mocksorm.NewQuery(t), grammar, processor)

			assert.NoError(t, tt.call(schema))
		})
	}
}

func TestGetModelName(t *testing.T) {
	tests := []struct {
		name  string
		model any
		want  string
	}{
		{"Pointer to struct", &User{}, "schema.User"},
		{"Value struct", User{}, "schema.User"},
		{"Nil", nil, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := getModelName(tc.model)
			assert.Equal(t, tc.want, got)
		})
	}
}

func findGoTypeByPattern(pattern string, types []contractsschema.GoType) (contractsschema.GoType, bool) {
	for _, t := range types {
		if t.Pattern == pattern {
			return t, true
		}
	}
	return contractsschema.GoType{}, false
}
