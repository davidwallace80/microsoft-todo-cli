// Package auth signs in to a personal Microsoft account with the OAuth2 device
// code flow (via MSAL) and hands out access tokens for Microsoft Graph.
package auth

import (
	"context"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	msalerrors "github.com/AzureAD/microsoft-authentication-library-for-go/apps/errors"
	"github.com/AzureAD/microsoft-authentication-library-for-go/apps/public"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
)

// Authority restricts sign-in to personal Microsoft accounts.
const Authority = "https://login.microsoftonline.com/consumers"

// Scopes requested for Graph. MSAL adds openid, profile and offline_access itself.
var Scopes = []string{"Tasks.ReadWrite", "User.Read"}

// DeviceCodePrompt is what the user must do to finish signing in.
type DeviceCodePrompt struct {
	Message         string    `json:"message"`
	VerificationURL string    `json:"verification_url"`
	UserCode        string    `json:"user_code"`
	ExpiresAt       time.Time `json:"expires_at"`
}

// Account identifies the signed-in user.
type Account struct {
	Username string `json:"username"`
	Name     string `json:"name,omitempty"`
}

// Authenticator obtains Graph access tokens.
type Authenticator struct {
	app   public.Client
	cache *fileCache
}

// New creates an Authenticator whose token cache lives in dir.
func New(clientID, dir string) (*Authenticator, error) {
	fc := &fileCache{path: filepath.Join(dir, "token.json")}
	app, err := public.New(clientID, public.WithAuthority(Authority), public.WithCache(fc))
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeError, err, "initialising authentication")
	}
	return &Authenticator{app: app, cache: fc}, nil
}

// Login runs the device code flow. prompt is called once with the code to show
// the user; Login then blocks until the user finishes, the code expires or ctx ends.
func (a *Authenticator) Login(ctx context.Context, prompt func(DeviceCodePrompt)) (Account, error) {
	dc, err := a.app.AcquireTokenByDeviceCode(ctx, Scopes)
	if err != nil {
		return Account{}, classify(err, "starting device code sign-in")
	}
	prompt(DeviceCodePrompt{
		Message:         dc.Result.Message,
		VerificationURL: dc.Result.VerificationURL,
		UserCode:        dc.Result.UserCode,
		ExpiresAt:       dc.Result.ExpiresOn,
	})
	res, err := dc.AuthenticationResult(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return Account{}, apperr.Wrap(apperr.CodeError, ctx.Err(), "sign-in cancelled")
		}
		return Account{}, apperr.Wrap(apperr.CodeAuthRequired, err, "sign-in failed")
	}
	return toAccount(res.Account), nil
}

// Token returns a valid access token, refreshing silently if needed.
// It never prompts: with no usable session it returns an auth_required error.
func (a *Authenticator) Token(ctx context.Context) (string, error) {
	acct, err := a.account(ctx)
	if err != nil {
		return "", err
	}
	res, err := a.app.AcquireTokenSilent(ctx, Scopes, public.WithSilentAccount(acct))
	if err != nil {
		return "", classify(err, "refreshing token")
	}
	return res.AccessToken, nil
}

// Account returns the cached signed-in account.
func (a *Authenticator) Account(ctx context.Context) (Account, error) {
	acct, err := a.account(ctx)
	if err != nil {
		return Account{}, err
	}
	return toAccount(acct), nil
}

// Logout forgets all cached accounts and deletes the token cache file.
func (a *Authenticator) Logout(ctx context.Context) error {
	accts, err := a.app.Accounts(ctx)
	if err == nil {
		for _, acct := range accts {
			_ = a.app.RemoveAccount(ctx, acct)
		}
	}
	if err := a.cache.remove(); err != nil {
		return apperr.Wrap(apperr.CodeError, err, "removing token cache")
	}
	return nil
}

func (a *Authenticator) account(ctx context.Context) (public.Account, error) {
	accts, err := a.app.Accounts(ctx)
	if err != nil {
		return public.Account{}, apperr.Wrap(apperr.CodeError, err, "reading token cache")
	}
	if len(accts) == 0 {
		return public.Account{}, apperr.AuthRequired(nil)
	}
	return accts[0], nil
}

func toAccount(a public.Account) Account {
	return Account{Username: a.PreferredUsername, Name: a.Name}
}

// classify maps MSAL errors: network trouble is "unavailable" (worth retrying),
// anything the identity service rejected means the user must sign in again.
func classify(err error, what string) error {
	var netErr net.Error
	if errors.As(err, &netErr) {
		return apperr.Wrap(apperr.CodeUnavailable, err, "%s: cannot reach Microsoft sign-in", what)
	}
	var callErr msalerrors.CallErr
	if errors.As(err, &callErr) && callErr.Resp != nil && callErr.Resp.StatusCode >= http.StatusInternalServerError {
		return apperr.Wrap(apperr.CodeUnavailable, err, "%s: Microsoft sign-in unavailable", what)
	}
	if hint, ok := registrationProblem(err.Error()); ok {
		return apperr.Wrap(apperr.CodeConfigInvalid, err, "%s: the Azure app registration was rejected (%s)", what, hint)
	}
	return apperr.AuthRequired(err)
}

// registrationProblem recognises sign-in errors caused by the app registration
// rather than the user's session, so they aren't reported as "run todo login".
func registrationProblem(msg string) (string, bool) {
	switch {
	case strings.Contains(msg, "AADSTS70002"), strings.Contains(msg, "AADSTS7000218"):
		return "enable Authentication → \"Allow public client flows\"", true
	case strings.Contains(msg, "AADSTS700016"):
		return "client_id not found; check `todo config get client_id`", true
	case strings.Contains(msg, "AADSTS50194"), strings.Contains(msg, "AADSTS50020"):
		return "set supported account types to include personal Microsoft accounts", true
	case strings.Contains(msg, "unauthorized_client"), strings.Contains(msg, "invalid_client"):
		return "check client_id and the app's Authentication settings", true
	}
	return "", false
}
