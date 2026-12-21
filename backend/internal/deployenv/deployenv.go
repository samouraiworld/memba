// Package deployenv says where the backend runs: in production or not, and on
// Fly or not. Production turns on the fail-closed startup checks; Fly turns on
// the behavior that only holds behind the Fly edge (the .fly.dev API host and
// the implicit proxy trust). The two are separate so a host other than Fly can
// run in production without inheriting Fly's network assumptions.
package deployenv

import "strings"

const (
	// EnvVar names the deployment environment. Only "production" (any case,
	// surrounding spaces ignored) has a meaning: it turns on production mode
	// off Fly. Unset, or any other value, is dev unless FLY_APP_NAME is set.
	EnvVar = "MEMBA_ENV"
	// FlyAppEnv is set by the Fly platform on every machine of the app.
	FlyAppEnv = "FLY_APP_NAME"

	production  = "production"
	development = "development"
)

// Production reports whether the backend runs in production: on Fly
// (FLY_APP_NAME set) or with MEMBA_ENV=production. FLY_APP_NAME keeps meaning
// production on its own, so Fly and another host can run the same image while
// both are live.
func Production(getenv func(string) string) bool {
	return OnFly(getenv) || strings.EqualFold(strings.TrimSpace(getenv(EnvVar)), production)
}

// OnFly reports whether the backend runs on Fly (FLY_APP_NAME set). Use it only
// for behavior that depends on the Fly edge, never as the production signal.
// Any non-empty value counts, as it always has.
func OnFly(getenv func(string) string) bool {
	return getenv(FlyAppEnv) != ""
}

// UnknownEnv reports a MEMBA_ENV value other than empty, production or
// development: most likely a typo (such as "prod") that leaves the backend in
// dev mode. Startup refuses it (productionConfigErrors).
func UnknownEnv(getenv func(string) string) bool {
	switch strings.ToLower(strings.TrimSpace(getenv(EnvVar))) {
	case "", production, development:
		return false
	}
	return true
}
