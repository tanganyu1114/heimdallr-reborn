package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	v1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/model/request"
	modelclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/model"
	"github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/transport"
	"github.com/tanganyu1114/heimdallr-reborn/server/utils"

	httpclientv1 "github.com/ClessLi/component-base/pkg/client-sdk/http/v1"
	"github.com/stretchr/testify/assert"
)

const (
	testAuthAPIKey    = "test-api-key"
	testAuthAPISecret = "test-api-secret"
)

// fakeAuthServer emulates the authentication endpoints of the Heimdallr server
// and one business endpoint, while counting the hits of each endpoint.
type fakeAuthServer struct {
	*httptest.Server

	mu            sync.Mutex
	challengeHits int
	loginHits     int
	businessHits  int
	requestTokens []string

	// loginExpiresAt returns the expiresAt value answered by /base/sdkLogin
	// for the given login sequence number.
	loginExpiresAt func(seq int) int64
	// loginCode and loginMessage turn /base/sdkLogin into a business failure.
	loginCode    int
	loginMessage string
	// loginDelay slows down /base/sdkLogin, so that concurrent requests are
	// guaranteed to queue up on the re-authentication lock.
	loginDelay time.Duration
	// businessHandler answers the business endpoint, returning false falls back
	// to the default success response.
	businessHandler func(w http.ResponseWriter, r *http.Request, token string) bool
	// newTokenHeader and newExpiresAtHeader are answered by the business endpoint.
	newTokenHeader     string
	newExpiresAtHeader string
}

func newFakeAuthServer(t *testing.T) *fakeAuthServer {
	t.Helper()

	utils.GenerateRSAKeys()
	publicKey, err := utils.GetPublicKeyPEM()
	assert.NoError(t, err)

	s := &fakeAuthServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/base/sdkChallenge":
			s.mu.Lock()
			s.challengeHits++
			s.mu.Unlock()

			writeJSONResponse(w, map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"publicKey": publicKey,
					"challenge": "test-challenge",
				},
			})
		case "/base/sdkLogin":
			s.mu.Lock()
			s.loginHits++
			seq := s.loginHits
			code := s.loginCode
			message := s.loginMessage
			expiresAtFn := s.loginExpiresAt
			delay := s.loginDelay
			s.mu.Unlock()

			if delay > 0 {
				time.Sleep(delay)
			}

			if code != 0 {
				writeJSONResponse(w, map[string]interface{}{"code": code, "msg": message})
				return
			}

			expiresAt := time.Now().Add(time.Hour).UnixMilli()
			if expiresAtFn != nil {
				expiresAt = expiresAtFn(seq)
			}
			writeJSONResponse(w, map[string]interface{}{
				"code": 0,
				"data": map[string]interface{}{
					"token":     fmt.Sprintf("token-%d", seq),
					"expiresAt": expiresAt,
				},
			})
		default:
			token := r.Header.Get(RequestTokenKey)

			s.mu.Lock()
			s.businessHits++
			s.requestTokens = append(s.requestTokens, token)
			handler := s.businessHandler
			newToken := s.newTokenHeader
			newExpiresAt := s.newExpiresAtHeader
			s.mu.Unlock()

			if newToken != "" {
				w.Header().Set("new-token", newToken)
				w.Header().Set("new-expires-at", newExpiresAt)
			}
			if handler != nil && handler(w, r, token) {
				return
			}
			writeJSONResponse(w, map[string]interface{}{"code": 0, "data": []interface{}{}})
		}
	}))
	t.Cleanup(s.Close)

	return s
}

func writeJSONResponse(w http.ResponseWriter, body interface{}) {
	data, err := json.Marshal(body)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	_, _ = w.Write(data)
}

func (s *fakeAuthServer) challengeCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.challengeHits
}

func (s *fakeAuthServer) loginCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.loginHits
}

func (s *fakeAuthServer) businessCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.businessHits
}

func (s *fakeAuthServer) capturedTokens() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	tokens := make([]string, len(s.requestTokens))
	copy(tokens, s.requestTokens)
	return tokens
}

func (s *fakeAuthServer) setLoginExpiresAt(fn func(seq int) int64) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.loginExpiresAt = fn
}

func (s *fakeAuthServer) setLoginFailure(code int, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.loginCode = code
	s.loginMessage = message
}

func (s *fakeAuthServer) setLoginDelay(delay time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.loginDelay = delay
}

func (s *fakeAuthServer) setBusinessHandler(fn func(w http.ResponseWriter, r *http.Request, token string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.businessHandler = fn
}

func (s *fakeAuthServer) setNewTokenHeaders(token, expiresAt string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.newTokenHeader = token
	s.newExpiresAtHeader = expiresAt
}

func newTestAuthMiddleware(t *testing.T, serverURL string, bufferTime int64) *authMiddleware {
	t.Helper()

	txp, err := transport.NewTransport(&http.Client{Timeout: 5 * time.Second}, serverURL)
	assert.NoError(t, err)

	return AuthMiddleware(testAuthAPIKey, testAuthAPISecret, bufferTime)(txp).(*authMiddleware)
}

func agentInfoEndpoint(authMw *authMiddleware) httpclientv1.Endpoint[httpclientv1.NilBody, modelclientv1.ResponseBody[[]v1.GroupInfo]] {
	return authMw.AgentInfos().Get().Build().Endpoint()
}

func callAgentInfo(ep httpclientv1.Endpoint[httpclientv1.NilBody, modelclientv1.ResponseBody[[]v1.GroupInfo]]) (modelclientv1.ResponseBody[[]v1.GroupInfo], error) {
	return ep(context.Background(), httpclientv1.HTTPRequest[httpclientv1.NilBody]{})
}

func Test_normalizeExpiresAt(t *testing.T) {
	tests := []struct {
		name      string
		expiresAt int64
		want      int64
	}{
		{
			name:      "millisecond timestamp is converted to seconds",
			expiresAt: time.Now().UnixMilli(),
			want:      time.Now().Unix(),
		},
		{
			name:      "second timestamp is kept as is",
			expiresAt: time.Now().Unix(),
			want:      time.Now().Unix(),
		},
		{
			name:      "zero is kept as is",
			expiresAt: 0,
			want:      0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.InDelta(t, tt.want, normalizeExpiresAt(tt.expiresAt), 1)
		})
	}
}

func TestAuthMiddleware_FirstRequestFetchesToken(t *testing.T) {
	server := newFakeAuthServer(t)
	authMw := newTestAuthMiddleware(t, server.URL, 60)

	resp, err := callAgentInfo(agentInfoEndpoint(authMw))
	assert.NoError(t, err)

	data, err := resp.Response()
	assert.NoError(t, err)
	assert.Empty(t, data)

	assert.Equal(t, 1, server.challengeCount())
	assert.Equal(t, 1, server.loginCount())
	assert.Equal(t, "token-1", authMw.GetToken())
	assert.Equal(t, []string{"token-1"}, server.capturedTokens())
	// The cached expiration must be normalized to seconds.
	assert.Less(t, authMw.GetExpiresAt(), millisecondThreshold)
}

func TestAuthMiddleware_ReusesValidToken(t *testing.T) {
	server := newFakeAuthServer(t)
	authMw := newTestAuthMiddleware(t, server.URL, 60)
	ep := agentInfoEndpoint(authMw)

	for i := 0; i < 3; i++ {
		_, err := callAgentInfo(ep)
		assert.NoError(t, err)
	}

	assert.Equal(t, 1, server.loginCount())
	assert.Equal(t, []string{"token-1", "token-1", "token-1"}, server.capturedTokens())
}

func TestAuthMiddleware_RefreshesExpiredToken(t *testing.T) {
	tests := []struct {
		name      string
		expiresAt func(seq int) int64
	}{
		{
			name: "millisecond timestamp in the past",
			expiresAt: func(int) int64 {
				return time.Now().Add(-time.Minute).UnixMilli()
			},
		},
		{
			name: "second timestamp in the past",
			expiresAt: func(int) int64 {
				return time.Now().Add(-time.Minute).Unix()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newFakeAuthServer(t)
			server.setLoginExpiresAt(func(seq int) int64 {
				if seq == 1 {
					return tt.expiresAt(seq)
				}
				return time.Now().Add(time.Hour).UnixMilli()
			})
			authMw := newTestAuthMiddleware(t, server.URL, 60)
			ep := agentInfoEndpoint(authMw)

			_, err := callAgentInfo(ep)
			assert.NoError(t, err)
			_, err = callAgentInfo(ep)
			assert.NoError(t, err)

			assert.Equal(t, 2, server.loginCount())
			assert.Equal(t, "token-2", authMw.GetToken())
			assert.Equal(t, []string{"token-1", "token-2"}, server.capturedTokens())
		})
	}
}

func TestAuthMiddleware_RefreshesWithinBufferTime(t *testing.T) {
	tests := []struct {
		name           string
		bufferTime     int64
		wantLoginCount int
	}{
		{
			name:           "remaining validity lower than buffer time triggers refresh",
			bufferTime:     60,
			wantLoginCount: 2,
		},
		{
			name:           "remaining validity higher than buffer time keeps token",
			bufferTime:     10,
			wantLoginCount: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newFakeAuthServer(t)
			server.setLoginExpiresAt(func(seq int) int64 {
				if seq == 1 {
					return time.Now().Add(30 * time.Second).UnixMilli()
				}
				return time.Now().Add(time.Hour).UnixMilli()
			})
			authMw := newTestAuthMiddleware(t, server.URL, tt.bufferTime)
			ep := agentInfoEndpoint(authMw)

			_, err := callAgentInfo(ep)
			assert.NoError(t, err)
			_, err = callAgentInfo(ep)
			assert.NoError(t, err)

			assert.Equal(t, tt.wantLoginCount, server.loginCount())
		})
	}
}

func TestAuthMiddleware_LoginFailurePropagates(t *testing.T) {
	server := newFakeAuthServer(t)
	server.setLoginFailure(7, "API Key或Secret错误")
	authMw := newTestAuthMiddleware(t, server.URL, 60)

	_, err := callAgentInfo(agentInfoEndpoint(authMw))
	assert.Error(t, err)

	assert.Empty(t, authMw.GetToken())
	assert.Equal(t, 0, server.businessCount())
	// A failing authentication endpoint must not be retried endlessly.
	assert.Equal(t, 1, server.loginCount())
}

func TestAuthMiddleware_RetriesOnceOnBusinessAuthFailure(t *testing.T) {
	server := newFakeAuthServer(t)
	server.setBusinessHandler(func(w http.ResponseWriter, r *http.Request, token string) bool {
		if token == "token-1" {
			writeJSONResponse(w, map[string]interface{}{"code": 7, "msg": "授权已过期"})
			return true
		}
		return false
	})
	authMw := newTestAuthMiddleware(t, server.URL, 60)

	resp, err := callAgentInfo(agentInfoEndpoint(authMw))
	assert.NoError(t, err)

	data, err := resp.Response()
	assert.NoError(t, err)
	assert.Empty(t, data)

	assert.Equal(t, 2, server.loginCount())
	assert.Equal(t, 2, server.businessCount())
	assert.Equal(t, "token-2", authMw.GetToken())
	assert.Equal(t, []string{"token-1", "token-2"}, server.capturedTokens())
}

func TestAuthMiddleware_RetriesOnceOnUnauthorizedStatus(t *testing.T) {
	server := newFakeAuthServer(t)
	server.setBusinessHandler(func(w http.ResponseWriter, r *http.Request, token string) bool {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSONResponse(w, map[string]interface{}{
			"success": false,
			"data":    map[string]interface{}{"reload": true},
			"message": "未登录或非法访问",
		})
		return true
	})
	authMw := newTestAuthMiddleware(t, server.URL, 60)

	_, err := callAgentInfo(agentInfoEndpoint(authMw))
	assert.Error(t, err)

	// The request is replayed exactly once, a second failure is returned.
	assert.Equal(t, 2, server.businessCount())
	assert.Equal(t, 2, server.loginCount())
}

func TestAuthMiddleware_ConcurrentRefreshIsSingleFlight(t *testing.T) {
	server := newFakeAuthServer(t)
	server.setLoginExpiresAt(func(seq int) int64 {
		if seq == 1 {
			return time.Now().Add(-time.Minute).UnixMilli()
		}
		return time.Now().Add(time.Hour).UnixMilli()
	})
	authMw := newTestAuthMiddleware(t, server.URL, 60)
	ep := agentInfoEndpoint(authMw)

	const goroutines = 20
	var wg sync.WaitGroup
	errs := make([]error, goroutines)
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()

			_, errs[idx] = callAgentInfo(ep)
		}(i)
	}
	wg.Wait()

	for _, err := range errs {
		assert.NoError(t, err)
	}

	// One login for the initial request, one for the expired token, no
	// duplicated re-authentication despite the concurrent requests.
	assert.Equal(t, 2, server.loginCount())
	assert.Equal(t, "token-2", authMw.GetToken())
}

func TestAuthMiddleware_ConcurrentLoginFailureIsShared(t *testing.T) {
	server := newFakeAuthServer(t)
	server.setLoginFailure(7, "API Key或Secret错误")
	// The delay guarantees that every request queues up on the re-authentication
	// lock before the first attempt fails.
	server.setLoginDelay(50 * time.Millisecond)
	authMw := newTestAuthMiddleware(t, server.URL, 60)
	ep := agentInfoEndpoint(authMw)

	const goroutines = 20
	var wg sync.WaitGroup
	errs := make([]error, goroutines)
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()

			_, errs[idx] = callAgentInfo(ep)
		}(i)
	}
	wg.Wait()

	for _, err := range errs {
		assert.Error(t, err)
	}

	// A failing authentication endpoint must be hit once, the requests waiting
	// for the lock share the failure instead of each triggering a new login.
	assert.Equal(t, 1, server.loginCount())
	assert.Equal(t, 0, server.businessCount())
	assert.Empty(t, authMw.GetToken())
}

func TestAuthMiddleware_RetriesOnceOnTokenInvalidMessage(t *testing.T) {
	server := newFakeAuthServer(t)
	server.setBusinessHandler(func(w http.ResponseWriter, r *http.Request, token string) bool {
		if token == "token-1" {
			// The server answers jwt-go parse failures with the raw error string.
			writeJSONResponse(w, map[string]interface{}{"code": 7, "msg": "Couldn't handle this token:"})
			return true
		}
		return false
	})
	authMw := newTestAuthMiddleware(t, server.URL, 60)

	resp, err := callAgentInfo(agentInfoEndpoint(authMw))
	assert.NoError(t, err)

	data, err := resp.Response()
	assert.NoError(t, err)
	assert.Empty(t, data)

	assert.Equal(t, 2, server.loginCount())
	assert.Equal(t, 2, server.businessCount())
	assert.Equal(t, "token-2", authMw.GetToken())
	assert.Equal(t, []string{"token-1", "token-2"}, server.capturedTokens())
}

func TestAuthMiddleware_UpdatesTokenFromResponseHeaders(t *testing.T) {
	server := newFakeAuthServer(t)
	newExpiresAt := time.Now().Add(2 * time.Hour).Unix()
	server.setNewTokenHeaders("server-token", strconv.FormatInt(newExpiresAt, 10))
	authMw := newTestAuthMiddleware(t, server.URL, 60)

	_, err := callAgentInfo(agentInfoEndpoint(authMw))
	assert.NoError(t, err)

	assert.Equal(t, "server-token", authMw.GetToken())
	assert.Equal(t, newExpiresAt, authMw.GetExpiresAt())
}

func TestAuthMiddleware_KeepsTokenWhenResponseHeaderIsOlder(t *testing.T) {
	server := newFakeAuthServer(t)
	olderExpiresAt := time.Now().Add(time.Minute).Unix()
	server.setNewTokenHeaders("server-token", strconv.FormatInt(olderExpiresAt, 10))
	authMw := newTestAuthMiddleware(t, server.URL, 60)

	_, err := callAgentInfo(agentInfoEndpoint(authMw))
	assert.NoError(t, err)

	assert.Equal(t, "token-1", authMw.GetToken())
}

func TestAuthMiddleware_IsolatesTokenCacheBetweenInstances(t *testing.T) {
	server := newFakeAuthServer(t)

	firstMw := newTestAuthMiddleware(t, server.URL, 60)
	secondMw := newTestAuthMiddleware(t, server.URL, 60)

	_, err := callAgentInfo(agentInfoEndpoint(firstMw))
	assert.NoError(t, err)

	assert.Equal(t, "token-1", firstMw.GetToken())
	assert.Empty(t, secondMw.GetToken())

	_, err = callAgentInfo(agentInfoEndpoint(secondMw))
	assert.NoError(t, err)

	assert.Equal(t, "token-2", secondMw.GetToken())
	assert.Equal(t, "token-1", firstMw.GetToken())
	assert.Equal(t, 2, server.loginCount())
}

func TestAuthMiddleware_DoesNotRetryAuthorizationEndpoints(t *testing.T) {
	server := newFakeAuthServer(t)
	server.setBusinessHandler(func(w http.ResponseWriter, r *http.Request, token string) bool {
		writeJSONResponse(w, map[string]interface{}{"code": 7, "msg": "授权已过期"})
		return true
	})
	authMw := newTestAuthMiddleware(t, server.URL, 60)

	client := authMw.Authz().CheckPermission().Build()
	resp, err := client.Endpoint()(context.Background(), httpclientv1.HTTPRequest[*request.CheckPermissionRequest]{
		Body: &request.CheckPermissionRequest{Sub: "888", Obj: "/agent/getAgentInfo", Act: "GET"},
	})
	assert.NoError(t, err)

	_, err = resp.Response()
	assert.Error(t, err)

	// The authorization endpoints must not trigger a re-authentication loop.
	assert.Equal(t, 1, server.loginCount())
	assert.Equal(t, 1, server.businessCount())
}

func Test_isAuthFailure(t *testing.T) {
	tests := []struct {
		name     string
		response modelclientv1.ResponseBody[httpclientv1.NilBody]
		err      error
		want     bool
	}{
		{
			name:     "successful response",
			response: modelclientv1.ResponseBody[httpclientv1.NilBody]{Code: 0},
			want:     false,
		},
		{
			name:     "business failure unrelated to authentication",
			response: modelclientv1.ResponseBody[httpclientv1.NilBody]{Code: 7, Message: "参数错误"},
			want:     false,
		},
		{
			name:     "business authentication failure",
			response: modelclientv1.ResponseBody[httpclientv1.NilBody]{Code: 7, Message: "授权已过期"},
			want:     true,
		},
		{
			name:     "token malformed message",
			response: modelclientv1.ResponseBody[httpclientv1.NilBody]{Code: 7, Message: "That's not even a token"},
			want:     true,
		},
		{
			name:     "token not valid yet message",
			response: modelclientv1.ResponseBody[httpclientv1.NilBody]{Code: 7, Message: "Token not active yet"},
			want:     true,
		},
		{
			name:     "token invalid message",
			response: modelclientv1.ResponseBody[httpclientv1.NilBody]{Code: 7, Message: "Couldn't handle this token:"},
			want:     true,
		},
		{
			name:     "blacklisted token message",
			response: modelclientv1.ResponseBody[httpclientv1.NilBody]{Code: 7, Message: "您的帐户异地登陆或令牌失效"},
			want:     true,
		},
		{
			// A failing user lookup must not be mistaken for an expired token.
			name:     "unrelated database failure",
			response: modelclientv1.ResponseBody[httpclientv1.NilBody]{Code: 7, Message: "record not found"},
			want:     false,
		},
		{
			name: "unauthorized transport error",
			err:  fmt.Errorf("failed to unmarshal error response, status: 401 Unauthorized"),
			want: true,
		},
		{
			name: "unrelated transport error",
			err:  fmt.Errorf("connection refused"),
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isAuthFailure(tt.response, tt.err))
		})
	}
}

func Test_authFailureDetected(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		response   modelclientv1.ResponseBody[httpclientv1.NilBody]
		err        error
		want       bool
	}{
		{
			name:       "unauthorized status",
			statusCode: http.StatusUnauthorized,
			want:       true,
		},
		{
			name:       "forbidden status",
			statusCode: http.StatusForbidden,
			want:       true,
		},
		{
			// component-base answers non 200 responses with a generic error
			// message, only the status code identifies the failure.
			name:       "generic error with unauthorized status",
			statusCode: http.StatusUnauthorized,
			err:        fmt.Errorf("An internal server error occurred"),
			want:       true,
		},
		{
			name:       "business authentication failure with ok status",
			statusCode: http.StatusOK,
			response:   modelclientv1.ResponseBody[httpclientv1.NilBody]{Code: 7, Message: "授权已过期"},
			want:       true,
		},
		{
			name:       "server error status",
			statusCode: http.StatusInternalServerError,
			err:        fmt.Errorf("An internal server error occurred"),
			want:       false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, authFailureDetected(tt.statusCode, tt.response, tt.err))
		})
	}
}
