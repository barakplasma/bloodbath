package roles

import (
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	rolesv1 "pocketone.dev/ext/contracts/roles/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/extkit"
)

// guardRules refuses an API rule that reads the scopes of an account's roles from the roles, for an account that a token or
// a connected app limits to some scopes: the roles don't know about the limit, and @request.auth.scopes does.
func guardRules(app core.App) {
	app.OnRequestAuthField().BindFunc(func(e *core.RequestAuthFieldEvent) error {
		_, limited := extkit.AuthLimit(e.Auth)
		if limited && hasRoles(e.Auth.Collection()) && strings.HasPrefix(e.Field, rolesv1.Field+".") &&
			(strings.Contains(e.Field, ".scopes") || strings.Contains(e.Field, "_via_")) {
			return fmt.Errorf("@request.auth.%s can't be read for a token or an app that is limited to some scopes: use @request.auth.%s", e.Field, scopesv1.Field)
		}
		return e.Next()
	})
}
