package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tanganyu1114/heimdallr-reborn/server/model/request"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/middleware"
	txpclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/transport"
	"github.com/tanganyu1114/heimdallr-reborn/server/utils"

	httpclientv1 "github.com/ClessLi/component-base/pkg/client-sdk/http/v1"
	"github.com/ClessLi/component-base/pkg/errors"
	logV1 "github.com/ClessLi/component-base/pkg/log/v1"
	http_transport "github.com/go-kit/kit/transport/http"
)

const (
	RequestTokenKey = "X-Token"
	MiddlewareName  = "AuthMiddleware"

	// millisecondThreshold is the boundary used to tell millisecond timestamps
	// from second timestamps. Second timestamps stay far below it (until the
	// year 5138), while millisecond timestamps are far above it.
	millisecondThreshold = int64(1e11)

	// refreshFailureTTL bounds how long a re-authentication failure is shared
	// with the requests that were waiting for the same refresh.
	refreshFailureTTL = time.Second
)

// Sentinels of the pass through mode.
//
// They are exported because the caller of the client maps them onto the error
// codes of the service it answers for, and that mapping must not depend on the
// wording of a message.
var (
	// ErrCallerTokenMissing is returned in pass through mode when the context of
	// the request carries no credential of the caller.
	ErrCallerTokenMissing = errors.New("the caller credential is missing from the request context")

	// ErrCallerTokenRejected is returned in pass through mode when the Heimdallr
	// server rejected the credential of the caller and the failure is only
	// visible in the body of an otherwise successful response. The middleware
	// never logs in and never replays the request on behalf of the caller, so
	// the caller has to obtain a new token itself.
	ErrCallerTokenRejected = errors.New("the Heimdallr server rejected the caller credential")
)

type authMiddleware struct {
	txp        txpclientv1.Factory
	apiKey     string
	apiSecret  string
	bufferTime int64
	mu         sync.RWMutex
	token      string
	expiresAt  int64
	// refreshMu serializes the re-authentication flow so that concurrent
	// requests do not trigger duplicated logins.
	refreshMu sync.Mutex
	// lastRefreshAt and lastRefreshErr record the outcome of the last
	// re-authentication attempt, they are guarded by refreshMu only.
	lastRefreshAt  time.Time
	lastRefreshErr error
}

// AuthMiddleware returns a middleware that authenticates the client with the
// given API key and secret.
//
// bufferTime is expressed in seconds, the middleware re-authenticates before a
// request once the remaining validity of the cached token drops below it. No
// fallback is applied here, a value lower than or equal to 0 makes the
// middleware re-authenticate on every request. CompletedConfig.NewClient falls
// back to defaultAuthBufferTime when the configured value is not positive.
//
// An empty credential pair selects the pass through mode: the middleware sends
// the token found in the context of the request under RequestTokenKey, never
// logs in, never caches a token and never replays a request, so a client that
// serves many callers cannot leak the credential of one of them into another.
// bufferTime is unused in that mode.
func AuthMiddleware(apiKey, apiSecret string, bufferTime int64) middleware.Middleware {
	return func(factory txpclientv1.Factory) txpclientv1.Factory {
		return &authMiddleware{
			txp:        factory,
			apiKey:     apiKey,
			apiSecret:  apiSecret,
			bufferTime: bufferTime,
		}
	}
}

// passthrough reports whether the middleware sends the credential of the caller
// instead of logging a service account in.
//
// The mode is selected by an empty credential pair, the only construction
// CompletedConfig.NewClient uses when Config.PassthroughToken is set.
func (a *authMiddleware) passthrough() bool {
	return a.apiKey == "" && a.apiSecret == ""
}

func (a *authMiddleware) SysUsers() txpclientv1.SysUserTransport {
	return a.txp.SysUsers()
}

func (a *authMiddleware) AgentInfos() txpclientv1.AgentInfoTransport {
	return newAgentInfoMiddleware(a)
}

func (a *authMiddleware) Groups() txpclientv1.GroupTransport {
	return newGroupMiddleware(a)
}

func (a *authMiddleware) Hosts() txpclientv1.HostTransport {
	return newHostMiddleware(a)
}

func (a *authMiddleware) WebServerConfigs() txpclientv1.WebServerConfigTransport {
	return newWebServerConfigMiddleware(a)
}

func (a *authMiddleware) WebServerBinCMDs() txpclientv1.WebServerBinCMDTransport {
	return newWebServerBinCMDMiddleware(a)
}

func (a *authMiddleware) WebServerStatistics() txpclientv1.WebServerStatisticsTransport {
	return newWebServerStatisticsMiddleware(a)
}

func (a *authMiddleware) Authz() txpclientv1.AuthTransport {
	return newAuthzMiddleware(a)
}

func (a *authMiddleware) Apis() txpclientv1.ApiTransport {
	return newApisMiddleware(a)
}

func (a *authMiddleware) fetchNewToken() error {
	a.mu.RLock()
	currentAPIKey := a.apiKey
	currentAPISecret := a.apiSecret
	txp := a.txp
	a.mu.RUnlock()

	if txp == nil {
		return errors.New("transport is nil")
	}

	sysUsers := txp.SysUsers()
	if sysUsers == nil {
		return errors.New("sysUser transport is nil")
	}

	// Step 1: Get SDK challenge (public key + challenge)
	sdkChallengeBuilder := sysUsers.GetSDKChallenge()
	if sdkChallengeBuilder == nil {
		return errors.New("sdkChallenge client builder is nil")
	}

	sdkChallengeClient := sdkChallengeBuilder.Build()
	if sdkChallengeClient == nil {
		return errors.New("sdkChallenge client is nil")
	}

	sdkChallengeEP := sdkChallengeClient.Endpoint()
	if sdkChallengeEP == nil {
		return errors.New("sdk challenge endpoint is nil")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	challengeReq := &request.SDKChallengeRequest{
		APIKey: currentAPIKey,
	}

	challengeHTTPReq := httpclientv1.HTTPRequest[*request.SDKChallengeRequest]{
		Body: challengeReq,
	}

	challengeResp, err := sdkChallengeEP(ctx, challengeHTTPReq)
	if err != nil {
		logV1.Errorf("failed to get SDK challenge: %v", err)
		return err
	}

	challengeRespData, err := challengeResp.Response()
	if err != nil {
		logV1.Errorf("failed to parse SDK challenge response: %v", err)
		return err
	}

	// Step 2: Build SDK login request with challenge and encrypt it
	loginReq := &request.SDKLogin{
		APIKey:    currentAPIKey,
		APISecret: currentAPISecret,
		Challenge: challengeRespData.Challenge,
	}

	// Serialize login request to JSON
	loginJSON, err := json.Marshal(loginReq)
	if err != nil {
		logV1.Errorf("failed to marshal SDK login request: %v", err)
		return err
	}

	// Encrypt the login request with the public key
	encryptedData, err := utils.RSAEncrypt(challengeRespData.PublicKey, string(loginJSON))
	if err != nil {
		logV1.Errorf("failed to encrypt SDK login request: %v", err)
		return err
	}

	// Step 3: Send encrypted SDK login request
	sdkLoginBuilder := sysUsers.SDKLogin()
	if sdkLoginBuilder == nil {
		return errors.New("sdkLogin client builder is nil")
	}

	sdkLoginClient := sdkLoginBuilder.Build()
	if sdkLoginClient == nil {
		return errors.New("sdkLogin client is nil")
	}

	sdkLoginEP := sdkLoginClient.Endpoint()
	if sdkLoginEP == nil {
		return errors.New("sdk login endpoint is nil")
	}

	// Create encrypted request wrapper
	encryptedReq := request.EncryptedLoginRequest{
		EncryptedData: encryptedData,
	}

	req := httpclientv1.HTTPRequest[*request.EncryptedLoginRequest]{
		Body: &encryptedReq,
	}

	resp, err := sdkLoginEP(ctx, req)
	if err != nil {
		logV1.Errorf("failed to login and refresh token: %v", err)
		return err
	}

	loginResp, err := resp.Response()
	if err != nil {
		logV1.Errorf("failed to login and refresh token: %v", err)
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.token = loginResp.Token
	// /base/sdkLogin returns expiresAt in milliseconds, normalize it to seconds
	// to keep the cached value comparable with time.Now().Unix() and with the
	// new-expires-at response header.
	a.expiresAt = normalizeExpiresAt(loginResp.ExpiresAt)

	return nil
}

// normalizeExpiresAt converts an expiration timestamp to seconds.
// The server returns expiresAt in milliseconds for /base/sdkLogin while the
// new-expires-at response header is expressed in seconds, the cached value is
// always kept in seconds.
func normalizeExpiresAt(expiresAt int64) int64 {
	if expiresAt >= millisecondThreshold {
		return expiresAt / 1000
	}
	return expiresAt
}

func (a *authMiddleware) ensureValidToken() error {
	if a.tokenIsValid() {
		return nil
	}

	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()

	// Double check: another request may have re-authenticated while this one
	// was waiting for the lock.
	if a.tokenIsValid() {
		return nil
	}

	if err := a.refreshToken(); err != nil {
		logV1.Errorf("failed to ensure valid token: %v", err)
		return err
	}
	return nil
}

// refreshToken re-authenticates and records the outcome. A recent failure is
// replayed to the requests waiting for refreshMu, so that a failing
// authentication endpoint is not hit once per concurrent request.
// It must be called with refreshMu held.
func (a *authMiddleware) refreshToken() error {
	if err := a.lastRefreshError(); err != nil {
		logV1.Warnf("reusing the recent re-authentication failure: %v", err)
		return err
	}

	err := a.fetchNewToken()
	a.lastRefreshAt = time.Now()
	a.lastRefreshErr = err
	return err
}

// lastRefreshError returns the error of the last re-authentication attempt when
// it failed recently, nil otherwise. It must be called with refreshMu held.
func (a *authMiddleware) lastRefreshError() error {
	if a.lastRefreshErr == nil || time.Since(a.lastRefreshAt) >= refreshFailureTTL {
		return nil
	}
	return a.lastRefreshErr
}

// tokenIsValid reports whether the cached token can still be used.
func (a *authMiddleware) tokenIsValid() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if a.token == "" {
		return false
	}
	return a.expiresAt-time.Now().Unix() >= a.bufferTime
}

// forceRefreshToken re-authenticates after an authentication failure.
// staleToken is the token carried by the failed request, when the cached token
// has already been renewed by another request it is reused as is.
func (a *authMiddleware) forceRefreshToken(staleToken string) error {
	a.refreshMu.Lock()
	defer a.refreshMu.Unlock()

	a.mu.RLock()
	currentToken := a.token
	a.mu.RUnlock()

	if currentToken != "" && currentToken != staleToken {
		return nil
	}

	if err := a.refreshToken(); err != nil {
		logV1.Errorf("failed to refresh token after authentication failure: %v", err)
		return err
	}
	return nil
}

func (a *authMiddleware) injectTokenToContext(ctx context.Context) (context.Context, error) {
	if a.passthrough() {
		// The credential of the caller travels with the request and is reused as
		// is. Logging in here would authenticate the process instead of the
		// caller, and overwriting the value would send the request of one caller
		// with the credential of another one.
		if token, ok := ctx.Value(RequestTokenKey).(string); ok && token != "" {
			return ctx, nil
		}
		return ctx, ErrCallerTokenMissing
	}

	if err := a.ensureValidToken(); err != nil {
		logV1.Errorf("failed to inject token to context: %v", err)
		return ctx, err
	}
	a.mu.RLock()
	token := a.token
	a.mu.RUnlock()
	return context.WithValue(ctx, RequestTokenKey, token), nil
}

func (a *authMiddleware) buildClientOptions() []http_transport.ClientOption {
	return []http_transport.ClientOption{
		http_transport.ClientBefore(a.injectTokenToHeader),
		http_transport.ClientAfter(a.handleTokenRefreshFromResponse),
	}
}

func (a *authMiddleware) injectTokenToHeader(ctx context.Context, req *http.Request) context.Context {
	if token, ok := ctx.Value(RequestTokenKey).(string); ok {
		req.Header.Set(RequestTokenKey, token)
	}
	return ctx
}

func (a *authMiddleware) handleTokenRefreshFromResponse(ctx context.Context, response *http.Response) context.Context {
	if holder, ok := ctx.Value(responseStatusKey{}).(*responseStatus); ok {
		holder.statusCode = response.StatusCode
	}

	newToken := response.Header.Get("new-token")
	if newToken == "" {
		return ctx
	}

	newExpiresAtStr := response.Header.Get("new-expires-at")
	parsedExpiresAt, err := strconv.ParseInt(newExpiresAtStr, 10, 64)
	if err != nil {
		logV1.Errorf("failed to parse new-expires-at header: %v", err)
		return ctx
	}
	newExpiresAt := normalizeExpiresAt(parsedExpiresAt)

	if a.passthrough() {
		// The rotated token belongs to one caller only. Caching it in the shared
		// state of the middleware would hand the credential of that caller to
		// every other caller of the process, so the caller has to pick the new
		// token up itself.
		logV1.Debugf("the Heimdallr server rotated the caller token, it is not cached in pass through mode")
		return ctx
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if newExpiresAt > a.expiresAt {
		a.token = newToken
		a.expiresAt = newExpiresAt
		ctx = context.WithValue(ctx, RequestTokenKey, newToken)
	}

	return ctx
}

// responseStatusKey is the context key of the response status holder.
type responseStatusKey struct{}

// responseStatus carries the HTTP status code of a response back to the
// endpoint middleware. The go-kit client derives its own context for the
// ClientAfter options and never propagates it back to the caller, so the
// status code has to be shared through a holder placed in the context by the
// endpoint middleware.
type responseStatus struct {
	statusCode int
}

// authFailureDetected reports whether the request was rejected because of an
// authentication failure. The status code is the reliable signal for gateways
// answering 401/403, the decoded body and the error cover the business level
// failures answered with HTTP 200.
func authFailureDetected[RESP any](statusCode int, response RESP, err error) bool {
	if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
		return true
	}
	return isAuthFailure(response, err)
}

// businessResponse exposes the business code and message of a response body
// without depending on its concrete generic type.
type businessResponse interface {
	BusinessCode() int
	BusinessMessage() string
}

// authFailureKeywords are the messages returned when the token is missing,
// expired or invalidated.
var authFailureKeywords = []string{
	"unauthorized",
	"forbidden",
	"status: 401",
	"status: 403",
	"token is expired",
	"token expired",
	// jwt-go parse failures, answered by the server with the raw error string
	"that's not even a token",
	"token not active yet",
	"couldn't handle this token",
	"未登录或非法访问",
	// The blacklisted token answer "您的帐户异地登陆或令牌失效" is already covered
	// by the "令牌失效" keyword below.
	"授权已过期",
	"令牌失效",
}

// isAuthFailure reports whether the response was rejected because of an
// authentication failure. The server answers authentication failures with
// HTTP 200 and a non-zero business code, while gateways answer with 401/403.
func isAuthFailure[RESP any](response RESP, err error) bool {
	if err != nil {
		return containsAuthFailureKeyword(err.Error())
	}

	br, ok := any(response).(businessResponse)
	if !ok || br.BusinessCode() == 0 {
		return false
	}
	return containsAuthFailureKeyword(br.BusinessMessage())
}

func containsAuthFailureKeyword(message string) bool {
	if message == "" {
		return false
	}

	lowered := strings.ToLower(message)
	for _, keyword := range authFailureKeywords {
		if strings.Contains(lowered, strings.ToLower(keyword)) {
			return true
		}
	}
	return false
}

func wrapWithAuth[REQ any, RESP any](mw *authMiddleware, clientBuilder httpclientv1.ClientBuilder[REQ, RESP]) httpclientv1.ClientBuilder[REQ, RESP] {
	return wrapWithAuthAndRetry(mw, clientBuilder, true)
}

// wrapWithAuthNoRetry injects the token without retrying on authentication
// failure. It is used by the authorization endpoints to avoid recursive
// re-authentication.
func wrapWithAuthNoRetry[REQ any, RESP any](mw *authMiddleware, clientBuilder httpclientv1.ClientBuilder[REQ, RESP]) httpclientv1.ClientBuilder[REQ, RESP] {
	return wrapWithAuthAndRetry(mw, clientBuilder, false)
}

func wrapWithAuthAndRetry[REQ any, RESP any](mw *authMiddleware, clientBuilder httpclientv1.ClientBuilder[REQ, RESP], retryOnAuthFailure bool) httpclientv1.ClientBuilder[REQ, RESP] {
	return clientBuilder.
		Use(func(ep httpclientv1.Endpoint[REQ, RESP]) httpclientv1.Endpoint[REQ, RESP] {
			return func(ctx context.Context, request httpclientv1.HTTPRequest[REQ]) (response RESP, err error) {
				ctx, err = mw.injectTokenToContext(ctx)
				if err != nil {
					return
				}

				status := &responseStatus{}
				ctx = context.WithValue(ctx, responseStatusKey{}, status)

				response, err = ep(ctx, request)
				if !retryOnAuthFailure || !authFailureDetected(status.statusCode, response, err) {
					return
				}

				// Pass through mode owns no credential to renew: logging a service
				// account in and replaying the request would turn the failure of the
				// caller into a success under another identity. The rejection is
				// reported as is, or as the sentinel when the server only answered
				// with a business code inside the body.
				if mw.passthrough() {
					if err == nil {
						err = ErrCallerTokenRejected
					}
					return
				}

				// Re-authenticate once and replay the request, a second failure
				// is returned to the caller to avoid an infinite retry loop.
				staleToken, _ := ctx.Value(RequestTokenKey).(string)
				logV1.Warnf("authentication failure detected, re-authenticating and retrying once: %v", err)
				if refreshErr := mw.forceRefreshToken(staleToken); refreshErr != nil {
					return response, err
				}

				ctx = context.WithValue(ctx, RequestTokenKey, mw.GetToken())
				return ep(ctx, request)
			}
		}).
		WithOptions(mw.buildClientOptions()...)
}

func (a *authMiddleware) GetToken() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.token
}

func (a *authMiddleware) GetExpiresAt() int64 {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.expiresAt
}

func (a *authMiddleware) GetAPIKey() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.apiKey
}

func (a *authMiddleware) GetAPISecret() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.apiSecret
}
