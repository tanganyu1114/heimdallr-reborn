package v1

import (
	mwclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/middleware"
	mwauthv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/middleware/auth"
	"net/http"
	"time"
)

// defaultAuthBufferTime is the fallback value of Config.AuthBufferTime, in seconds.
const defaultAuthBufferTime = 60

// Config holds the configuration for the Heimdallr client
type Config struct {
	ServerAddress string
	Timeout       time.Duration
	APIKey        string
	APISecret     string
	// AuthBufferTime is the authentication buffer time in seconds. The SDK
	// re-authenticates before the next request once the remaining validity of
	// the cached token is lower than this value. Values lower than or equal to
	// 0 fall back to defaultAuthBufferTime.
	AuthBufferTime int64
	// PassthroughToken builds a client that speaks for its caller instead of
	// for itself: every request is sent with the token found in its context
	// under mwauthv1.RequestTokenKey and no credential is ever cached. It is the
	// mode a service uses to forward the credential of the user it answers for.
	// APIKey and APISecret are ignored when it is set, a client either speaks for
	// itself or for its caller.
	PassthroughToken bool
}

// CompletedConfig holds the completed configuration
type CompletedConfig struct {
	*Config
}

// Complete completes the configuration
func (c *Config) Complete() CompletedConfig {
	return CompletedConfig{c}
}

// NewClient creates a new client from the completed configuration.
//
// This is the recommended way to build an authenticated client. The
// authentication middleware is bound to the returned client only and is not
// written to the global middleware registry, so a later call to v1.NewClient
// never inherits these credentials and two clients built from two
// configurations stay isolated from each other.
//
// When APIKey and APISecret are both empty no authentication middleware is
// added and the returned client sends no X-Token header, unless
// Config.PassthroughToken is set: the middleware is then bound with an empty
// credential pair, which selects its pass through mode.
func (cc CompletedConfig) NewClient() (*Client, error) {
	mws := make(map[string]mwclientv1.Middleware)
	if cc.PassthroughToken || (cc.APIKey != "" && cc.APISecret != "") {
		bt := cc.AuthBufferTime
		if bt <= 0 {
			bt = defaultAuthBufferTime
		}
		// The auth middleware is bound to this client instance only, so that
		// credentials and token caches are never shared between clients.
		apiKey, apiSecret := cc.APIKey, cc.APISecret
		if cc.PassthroughToken {
			// The empty pair is the pass through mode of the middleware, see
			// mwauthv1.AuthMiddleware.
			apiKey, apiSecret = "", ""
		}
		mws[mwauthv1.MiddlewareName] = mwauthv1.AuthMiddleware(apiKey, apiSecret, bt)
	}
	return NewClientWithMiddlewares(cc.ServerAddress, &http.Client{Timeout: cc.Timeout}, mws)
}

// NewConfig creates a new Config with default values
func NewConfig() *Config {
	return &Config{
		Timeout: 30 * time.Second,
	}
}
