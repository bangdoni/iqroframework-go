// Package models contains the application's ORM models and auth provider.
package models

import (
	"context"

	"iqroframework/system/orm"
)

// User is the example model mapped to the users table.
type User struct {
	*orm.Model
}

// NewUser creates a User model bound to db.
func NewUser(db *orm.DB) *User {
	model := orm.NewModel(db, "users")
	model.Timestamps = false
	model.Fillable = []string{"name", "description"}
	return &User{Model: model}
}

// Provider implements auth.Provider using the users table.
type Provider struct {
	Users *User
}

// NewProvider creates an auth provider.
func NewProvider(users *User) *Provider { return &Provider{Users: users} }

// FindByID resolves a user by primary key.
func (p *Provider) FindByID(ctx context.Context, id string) (any, error) {
	if p == nil || p.Users == nil {
		return nil, nil
	}
	return p.Users.Find(id)
}

// FindByCredentials resolves a user from credentials. The demo users table has
// no password column, so credential login is intentionally unsupported.
func (p *Provider) FindByCredentials(ctx context.Context, credentials map[string]string) (any, error) {
	return nil, nil
}

// FindByToken resolves a user from a bearer token. The demo users table has no
// token column, so token login is intentionally unsupported.
func (p *Provider) FindByToken(ctx context.Context, token string) (any, error) {
	return nil, nil
}
