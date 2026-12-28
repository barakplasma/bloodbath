package apitokens

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/golang-jwt/jwt/v5"

	"pocketone.dev/ext/extkit"
)

// fileScopes is the claim that keeps a limit in PocketBase's token for protected files.
const fileScopes = "scopes"

// limitFileTokens makes a token for protected files as limited as the request that asked for it. PocketBase loads the
// account again when the file is asked for, so the limit is in the token, and the collection's view rule is checked
// once more with it.
func limitFileTokens(app core.App) {
	app.OnFileTokenRequest().BindFunc(func(e *core.FileTokenRequestEvent) error {
		if scopes, limited := extkit.AuthLimit(e.Record); limited {
			c := e.Record.Collection()
			token, err := security.NewJWT(jwt.MapClaims{
				core.TokenClaimType: core.TokenTypeFile, core.TokenClaimId: e.Record.Id, core.TokenClaimCollectionId: c.Id, fileScopes: scopes,
			}, e.Record.TokenKey()+c.FileToken.Secret, c.FileToken.DurationTime())
			if err != nil {
				return err
			}
			e.Token = token
		}
		return e.Next()
	})
	app.OnFileDownloadRequest().BindFunc(func(e *core.FileDownloadRequestEvent) error {
		if !e.FileField.Protected {
			return e.Next()
		}
		token := e.Request.URL.Query().Get("token")
		scopes, limited := fileTokenLimit(token)
		if !limited {
			return e.Next()
		}
		auth, err := e.App.FindAuthRecordByToken(token, core.TokenTypeFile)
		if err != nil {
			return e.Next() // not a valid token, so the file was allowed without one
		}
		extkit.LimitAuth(auth, scopes)
		original, err := e.RequestInfo()
		if err != nil {
			return err
		}
		info := *original
		info.Context, info.Auth = core.RequestInfoContextProtectedFile, auth
		if ok, _ := e.App.CanAccessRecord(e.Record, &info, e.Collection.ViewRule); !ok {
			return e.NotFoundError("", errors.New("the token's scopes don't allow this file"))
		}
		return e.Next()
	})
}

// fileTokenLimit is what a file token is limited to. The token isn't checked here: PocketBase refuses a changed one.
func fileTokenLimit(token string) (scopes []string, limited bool) {
	if token == "" {
		return nil, false
	}
	claims, _ := security.ParseUnverifiedJWT(token)
	list, limited := claims[fileScopes].([]any)
	for _, s := range list {
		if s, ok := s.(string); ok {
			scopes = append(scopes, s)
		}
	}
	return scopes, limited
}
