package auth

import (
	"gorm.io/gorm/clause"

	contractsauth "github.com/goravel/framework/contracts/auth"
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/errors"
	"github.com/goravel/framework/support/database"
)

var _ contractsauth.UserProviderFunc = NewOrmUserProvider

type OrmUserProvider struct {
	ctx http.Context
	orm orm.Orm
}

// NewOrmUserProvider keeps the ORM facade it resolves for the provider's own
// lifetime, so a caller must not keep the provider across Orm.Fresh.
func NewOrmUserProvider(ctx http.Context) (contractsauth.UserProvider, error) {
	ormFacade := makeOrm()
	if ormFacade == nil {
		return nil, errors.OrmFacadeNotSet.SetModule(errors.ModuleAuth)
	}

	return &OrmUserProvider{
		ctx: ctx,
		orm: ormFacade,
	}, nil
}

// GetID implements auth.UserProvider.
func (r *OrmUserProvider) GetID(user any) (any, error) {
	return database.GetID(user), nil
}

// RetriveByID implements auth.UserProvider.
func (r *OrmUserProvider) RetriveByID(user any, id any) error {
	// The HTTP context may be pooled and reused after the request, while database/sql
	// can still be reading it, so hand over the context it wraps instead.
	return r.orm.WithContext(r.ctx.Context()).Query().FindOrFail(user, clause.Eq{Column: clause.PrimaryColumn, Value: id})
}
