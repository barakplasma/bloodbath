package apitokens

import (
	"errors"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"net/http"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	"pocketone.dev/ext/contracts/types/grant/v1"
	"pocketone.dev/ext/extkit"
	"strings"
	"time"
)

// TokenView is a token as the API returns it (never the hash).
type TokenView struct {
	Id              string   `json:"id"`
	Name            string   `json:"name"`
	Prefix          string   `json:"prefix"`
	Scopes          []string `json:"scopes"`
	Expires         string   `json:"expires"`
	LastUsed        string   `json:"lastUsed"`
	LastIP          string   `json:"lastIp"`
	ClientId        string   `json:"clientId"`
	Audience        string   `json:"audience"`
	Created         string   `json:"created"`
	OwnerCollection string   `json:"ownerCollection"` // collection name
	Owner           string   `json:"owner"`
	OwnerEmail      string   `json:"ownerEmail,omitempty"`
}

// View converts a token record for API responses.
func (t *Tokens) View(rec *core.Record) TokenView {
	v := TokenView{
		Id:       rec.Id,
		Name:     rec.GetString("name"),
		Prefix:   rec.GetString("prefix"),
		Scopes:   scopesOf(rec),
		Expires:  rec.GetString("expires"),
		LastUsed: rec.GetString("last_used"),
		LastIP:   rec.GetString("last_ip"),
		ClientId: rec.GetString("client_id"),
		Audience: rec.GetString("audience"),
		Created:  rec.GetString("created"),
		Owner:    rec.GetString("owner"),
	}
	if v.Scopes == nil {
		v.Scopes = []string{}
	}
	if col, err := t.app.FindCachedCollectionByNameOrId(rec.GetString("owner_collection")); err == nil {
		v.OwnerCollection = col.Name
		if owner, err := t.app.FindRecordById(col, v.Owner); err == nil {
			v.OwnerEmail = owner.Email()
		}
	}
	return v
}

type createBody struct {
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
	// Expires (RFC 3339) or TTL (seconds); neither: never expires (unless capped).
	Expires string `json:"expires"`
	TTL     int64  `json:"ttl"`
	// OwnerCollection + Owner: superusers may create tokens for any record (collection name or id).
	OwnerCollection string `json:"ownerCollection"`
	Owner           string `json:"owner"`
}

type ownerBody struct {
	OwnerCollection string `json:"ownerCollection"`
	Owner           string `json:"owner"`
}

// BindRoutes implements extkit.RouteBinder: api-tokens/v1's API, on a group at /api/_c/api-tokens/v1.
func (i issuer) BindRoutes(g *router.RouterGroup[*core.RequestEvent]) { i.t.bindAPI(g) }

func (t *Tokens) bindAPI(g *router.RouterGroup[*core.RequestEvent]) {
	g.Bind(apis.RequireAuth())

	g.GET("/scopes", func(e *core.RequestEvent) error {
		cols, err := t.Collections()
		if err != nil {
			return err
		}
		scopes := []scopeView{}
		for _, sc := range scopesv1.List(e.App) {
			// everyone else sees what theirs can be limited to: the rest is the superuser's to know
			can := e.HasSuperuserAuth() && !strings.HasSuffix(sc.Name, extkit.AllSuffix)
			if !e.HasSuperuserAuth() {
				if can, err = scopesv1.CanLimit(e.App, e.Auth, sc); err != nil {
					return err
				}
			}
			if can {
				scopes = append(scopes, viewScope(sc))
			}
		}
		return e.JSON(http.StatusOK, map[string]any{
			"scopes":      scopes,
			"collections": cols,
			"canCreate":   t.AllowedCollection(e.Auth.Collection()),
		})
	})

	g.GET("", func(e *core.RequestEvent) error {
		var owner *core.Record
		if !e.HasSuperuserAuth() {
			owner = e.Auth
		} else if q := e.Request.URL.Query(); q.Get("owner") != "" {
			o, err := t.findOwner(q.Get("ownerCollection"), q.Get("owner"))
			if err != nil {
				return e.NotFoundError("Owner not found.", err)
			}
			owner = o
		}
		recs, err := t.List(owner)
		if err != nil {
			return e.InternalServerError("", err)
		}
		out := make([]TokenView, 0, len(recs))
		for _, r := range recs {
			out = append(out, t.View(r))
		}
		return e.JSON(http.StatusOK, map[string]any{"items": out})
	})

	g.POST("", func(e *core.RequestEvent) error {
		var body createBody
		if err := e.BindBody(&body); err != nil {
			return e.BadRequestError("Invalid body.", err)
		}
		owner := e.Auth
		if body.Owner != "" && (body.Owner != e.Auth.Id || (body.OwnerCollection != "" &&
			body.OwnerCollection != e.Auth.Collection().Name && body.OwnerCollection != e.Auth.Collection().Id)) {
			if !e.HasSuperuserAuth() {
				return e.ForbiddenError("Only superusers can create tokens for other records.", nil)
			}
			o, err := t.findOwner(body.OwnerCollection, body.Owner)
			if err != nil {
				return e.NotFoundError("Owner not found.", err)
			}
			owner = o
		}
		if !t.AllowedCollection(owner.Collection()) {
			return e.ForbiddenError("Records of "+owner.Collection().Name+" can't own API tokens.", nil)
		}
		// a scoped token can only mint tokens within its own scopes
		if limit, limited := limitOf(e); limited {
			if len(limit) == 0 {
				return e.ForbiddenError("This request's scopes don't allow creating a token.", nil)
			}
			if len(body.Scopes) == 0 {
				body.Scopes = limit
			}
			for _, s := range body.Scopes {
				if !granttypesv1.CoversScope(limit, s) {
					return e.ForbiddenError("A scoped token can't create a token with more scopes.", nil)
				}
			}
		}
		opts := CreateOptions{Name: body.Name, Scopes: body.Scopes}
		switch {
		case body.Expires != "":
			exp, err := time.Parse(time.RFC3339, body.Expires)
			if err != nil {
				return e.BadRequestError("expires must be RFC 3339.", err)
			}
			opts.Expires = exp
		case body.TTL > 0:
			opts.Expires = t.cfg.Now().Add(time.Duration(body.TTL) * time.Second)
		}
		secret, rec, err := t.Create(owner, opts)
		if err != nil {
			return e.BadRequestError(err.Error(), nil)
		}
		return e.JSON(http.StatusOK, map[string]any{"token": secret, "record": t.View(rec)})
	})

	g.DELETE("/{id}", func(e *core.RequestEvent) error {
		rec, err := t.Get(e.Request.PathValue("id"))
		if err != nil || !t.mayManage(e, rec) {
			return e.NotFoundError("Token not found.", nil)
		}
		if err := t.app.Delete(rec); err != nil {
			return e.InternalServerError("", err)
		}
		return e.NoContent(http.StatusNoContent)
	})

	g.POST("/revoke-all", func(e *core.RequestEvent) error {
		var body ownerBody
		_ = e.BindBody(&body)
		owner := e.Auth
		if body.Owner != "" && body.Owner != e.Auth.Id {
			if !e.HasSuperuserAuth() {
				return e.ForbiddenError("Only superusers can revoke other records' tokens.", nil)
			}
			o, err := t.findOwner(body.OwnerCollection, body.Owner)
			if err != nil {
				return e.NotFoundError("Owner not found.", err)
			}
			owner = o
		}
		n, err := t.RevokeAll(owner)
		if err != nil {
			return e.InternalServerError("", err)
		}
		return e.JSON(http.StatusOK, map[string]any{"revoked": n})
	})
}

func (t *Tokens) mayManage(e *core.RequestEvent, rec *core.Record) bool {
	if e.HasSuperuserAuth() {
		return true
	}
	return rec.GetString("owner") == e.Auth.Id && rec.GetString("owner_collection") == e.Auth.Collection().Id
}

func (t *Tokens) findOwner(collection, id string) (*core.Record, error) {
	if collection == "" {
		collection = core.CollectionNameSuperusers
	}
	col, err := t.app.FindCachedCollectionByNameOrId(collection)
	if err != nil {
		return nil, err
	}
	if !col.IsAuth() {
		return nil, errors.New("not an auth collection")
	}
	if rec, err := t.app.FindRecordById(col, id); err == nil {
		return rec, nil
	}
	return t.app.FindAuthRecordByEmail(col, id) // an email works too
}

// scopeView is a scope as the API lists it.
type scopeView struct {
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Group       string   `json:"group,omitempty"`
	Paths       []string `json:"paths,omitempty"`
	Methods     []string `json:"methods,omitempty"`
	// Collections are the only ones whose accounts' tokens can have it.
	Collections []string         `json:"collections,omitempty"`
	Values      *scopesv1.Values `json:"values,omitempty"`
}

func viewScope(s scopesv1.Scope) scopeView {
	v := scopeView{Name: s.Name, Title: s.Label, Description: s.Description, Group: s.Group, Paths: s.Paths, Methods: s.Methods,
		Collections: s.Collections, Values: s.Values}
	if v.Description == "" {
		v.Description = s.Label
	}
	return v
}
