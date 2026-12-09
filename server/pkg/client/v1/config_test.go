package v1

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	mwclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/middleware"
	mwauthv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/middleware/auth"
	"github.com/tanganyu1114/heimdallr-reborn/server/utils"

	"github.com/stretchr/testify/assert"
)

func TestCompletedConfig_NewClientDoesNotRegisterGlobally(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := NewConfig()
	cfg.ServerAddress = server.URL
	cfg.APIKey = "test-api-key"
	cfg.APISecret = "test-api-secret"

	client, err := cfg.Complete().NewClient()
	assert.NoError(t, err)
	assert.NotNil(t, client)
	defer client.Close()

	// The auth middleware is bound to the client instance, credentials must not
	// leak into the global registry and be reused by other clients.
	assert.Empty(t, mwclientv1.GetMiddlewares())
}

func TestCompletedConfig_NewClientWithoutCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cfg := NewConfig()
	cfg.ServerAddress = server.URL

	client, err := cfg.Complete().NewClient()
	assert.NoError(t, err)
	assert.NotNil(t, client)
	defer client.Close()

	assert.Empty(t, mwclientv1.GetMiddlewares())
}

func TestNewClient_DoesNotCarryAuthentication(t *testing.T) {
	var (
		mu            sync.Mutex
		capturedToken string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		capturedToken = r.Header.Get("X-Token")
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":[]}`))
	}))
	defer server.Close()

	client, err := NewClient(server.URL, server.Client())
	assert.NoError(t, err)
	defer client.Close()

	_, err = client.AgentInfos().Get()
	assert.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	// v1.NewClient only loads the global registry, which CompletedConfig.NewClient
	// no longer writes to, so the request carries no token at all.
	assert.Empty(t, capturedToken)
}

func TestNewClientWithMiddlewares_CarriesAuthentication(t *testing.T) {
	utils.GenerateRSAKeys()
	publicKey, err := utils.GetPublicKeyPEM()
	assert.NoError(t, err)

	var (
		mu            sync.Mutex
		capturedToken string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/base/sdkChallenge":
			_, _ = fmt.Fprintf(w, `{"code":0,"data":{"publicKey":%q,"challenge":"test-challenge"}}`, publicKey)
		case "/base/sdkLogin":
			_, _ = fmt.Fprintf(w, `{"code":0,"data":{"token":"token-1","expiresAt":%d}}`, time.Now().Add(time.Hour).UnixMilli())
		default:
			mu.Lock()
			capturedToken = r.Header.Get("X-Token")
			mu.Unlock()
			_, _ = w.Write([]byte(`{"code":0,"data":[]}`))
		}
	}))
	defer server.Close()

	client, err := NewClientWithMiddlewares(server.URL, server.Client(), map[string]mwclientv1.Middleware{
		mwauthv1.MiddlewareName: mwauthv1.AuthMiddleware("test-api-key", "test-api-secret", 60),
	})
	assert.NoError(t, err)
	defer client.Close()

	_, err = client.AgentInfos().Get()
	assert.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	// The documented migration path restores the authentication for callers that
	// used to rely on the global registration side effect.
	assert.Equal(t, "token-1", capturedToken)
}
