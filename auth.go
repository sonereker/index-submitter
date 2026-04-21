package indexsubmitter

import (
	"context"
	"net/http"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

// NewAuthenticatedClient returns an *http.Client that attaches a fresh
// OAuth2 bearer token (from the supplied Google credentials) to each
// outgoing request. Tokens are refreshed automatically.
//
// It's a thin wrapper around oauth2.NewClient, kept so that callers of
// this package only need to deal with a single constructor.
func NewAuthenticatedClient(ctx context.Context, creds *google.Credentials) *http.Client {
	return oauth2.NewClient(ctx, creds.TokenSource)
}
