// Package rolesv1 is the roles/v1 contract: names for sets of scopes. A role is a name ("editor") and the scopes it gives,
// chosen by a superuser. An account has any number of roles, and holds what they all give.
//
// Code never asks for a role. It asks for a scope (scopes/v1), and which roles give it is the superuser's choice.
//
// [Roles] is what a provider implements; ext/roles is the default one. A provider is also a source of scopes
// (scopesv1.AddSource).
package rolesv1

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"pocketone.dev/ext/extkit"
)

// Field is the field that holds an account's roles, on each auth collection with roles turned on: a hidden relation, so
// only superusers and server code read or change it.
const Field = "roles"

// Roles keeps the app's roles and who has them. Only code in the app calls it.
//
// Each method reads and writes with the app it's given: inside a transaction, pass the transaction's.
type Roles interface {
	// Collections is the names of the auth collections whose accounts can have roles.
	Collections(app core.App) ([]string, error)

	// Names is the names of the account's roles, sorted. Code checks scopes, not these.
	Names(app core.App, account *core.Record) ([]string, error)

	// Labels is what people call the account's roles ("Editor"), sorted, to show them. A role without a label has its name.
	Labels(app core.App, account *core.Record) ([]string, error)

	// Define adds the roles an app starts with. What's there already stays as it is, since a superuser may have changed
	// it, so it's safe to run again. Everything is added or nothing is. A role can name a scope that isn't declared yet,
	// since a dashboard page may still do that, but not one that ends in "@all".
	Define(app core.App, setup Setup) error

	// Assign gives the account exactly these roles, by name, and saves it. None takes them all away. Any other save of
	// an account that doesn't change its roles leaves the ones it has now, however long ago the account was loaded.
	Assign(app core.App, account *core.Record, roles []string) error
}

// Contract is roles/v1.
var Contract = extkit.NewContract[Roles]("roles/v1", extkit.One)

// Role is a role an app starts with.
type Role struct {
	Name        string   `json:"name"` // lowercase, with "-" or "_" ("editor")
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Scopes      []string `json:"scopes"` // by name
}

// Setup is what an app starts with.
type Setup struct {
	Roles []Role `json:"roles"`
	// Collections are the auth collections whose accounts can have roles.
	Collections []string `json:"collections"`
}
