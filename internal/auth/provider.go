package auth

import (
	"context"
	"net/http"

	"golang.org/x/oauth2"
)

// Provider contains the service-specific parts of OAuth sign-in. OAuth2 itself
// does not define a user-profile endpoint or its response format.
type Provider interface {
	Name() string
	LoginPath() string
	Endpoint() oauth2.Endpoint
	Scopes() []string
	User(context.Context, *http.Client) (User, error)
}

type tokenProvider interface {
	Provider
	UserFromToken(context.Context, *oauth2.Token, string) (User, error)
}

func providerUser(ctx context.Context, provider Provider, token *oauth2.Token, nonce string) (User, error) {
	if p, ok := provider.(tokenProvider); ok {
		return p.UserFromToken(ctx, token, nonce)
	}
	return provider.User(ctx, oauth2.NewClient(ctx, oauth2.StaticTokenSource(token)))
}
