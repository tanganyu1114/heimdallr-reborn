package v1

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mwclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/middleware"
	mwauthv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/middleware/auth"

	"github.com/ClessLi/component-base/pkg/errors"
	"github.com/stretchr/testify/assert"
)

// recordingRoundTripper records the credential of every outbound request and
// answers a successful empty body, so a test can prove which token was sent
// without standing up the whole API server.
type recordingRoundTripper struct {
	mu     sync.Mutex
	tokens []string
	// rotate, when set, is answered in the new-token header of every response to
	// imitate the passive refresh of the server.
	rotate string
}

func (r *recordingRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.tokens = append(r.tokens, req.Header.Get(mwauthv1.RequestTokenKey))
	r.mu.Unlock()

	header := make(http.Header)
	if r.rotate != "" {
		header.Set("new-token", r.rotate)
		header.Set("new-expires-at", "9999999999")
	}

	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     header,
		Body:       io.NopCloser(strings.NewReader(`{"code":0,"data":null}`)),
		Request:    req,
	}, nil
}

// recordedTokens returns a copy of the header values seen so far.
func (r *recordingRoundTripper) recordedTokens() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.tokens...)
}

// passthroughClient builds a client that authenticates with the token of ctx, the
// way the MCP server builds one client per request.
func passthroughClient(t *testing.T, ctx context.Context, httpClient *http.Client) *Client {
	t.Helper()

	client, err := NewClientWithMiddlewaresAndContext(ctx, httpClient, "http://heimdallr.test",
		map[string]mwclientv1.Middleware{
			mwauthv1.MiddlewareName: mwauthv1.AuthMiddleware("", "", 0),
		})
	assert.NoError(t, err)
	assert.NotNil(t, client)
	return client
}

// callGroupGet makes one request that the recording transport answers, the answer is
// irrelevant: the test only reads the credential that went out.
func callGroupGet(client *Client) error {
	_, err := client.Groups().Get(&apiv1.IDOptions{ID: 1})
	return err
}

func TestPassthroughSendsTheCredentialOfTheCaller(t *testing.T) {
	rt := &recordingRoundTripper{}
	ctx := context.WithValue(context.Background(), mwauthv1.RequestTokenKey, "caller-token")

	client := passthroughClient(t, ctx, &http.Client{Transport: rt})
	assert.NoError(t, callGroupGet(client))

	assert.Equal(t, []string{"caller-token"}, rt.recordedTokens())
}

// A pass through client owns no credential of its own, so a missing caller token is a
// failure of the call and never a silent request without the header.
func TestPassthroughRejectsAMissingCallerToken(t *testing.T) {
	rt := &recordingRoundTripper{}

	client := passthroughClient(t, context.Background(), &http.Client{Transport: rt})
	err := callGroupGet(client)

	assert.Error(t, err)
	assert.True(t, errors.Is(err, mwauthv1.ErrCallerTokenMissing), "got %v, want ErrCallerTokenMissing", err)
	assert.Empty(t, rt.recordedTokens(), "no request may leave the process without the credential of the caller")
}

// The token is cached per request and not per client: the same process serves many
// callers and a shared cache would answer one of them with the credential of another
// one. This is the regression test of that guarantee.
func TestPassthroughKeepsConcurrentCallersApart(t *testing.T) {
	const callers = 8

	rt := &recordingRoundTripper{}
	httpClient := &http.Client{Transport: rt}

	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			token := "caller-token-" + string(rune('a'+i))
			ctx := context.WithValue(context.Background(), mwauthv1.RequestTokenKey, token)
			client := passthroughClient(t, ctx, httpClient)

			_ = callGroupGet(client)
		}(i)
	}
	wg.Wait()

	seen := make(map[string]int, callers)
	for _, token := range rt.recordedTokens() {
		seen[token]++
	}
	assert.Len(t, seen, callers, "each caller must appear with its own credential, got %v", seen)
	for token, count := range seen {
		assert.Equal(t, 1, count, "the credential %q was sent %d times", token, count)
	}
}

// The server may hand out a rotated token in the answer. In pass through mode it
// belongs to one caller, so the client must not cache it: the next request of another
// caller still carries that caller's own credential.
func TestPassthroughDoesNotCacheTheRotatedToken(t *testing.T) {
	rt := &recordingRoundTripper{rotate: "rotated-token-of-the-first-caller"}
	httpClient := &http.Client{Transport: rt}

	first := context.WithValue(context.Background(), mwauthv1.RequestTokenKey, "first-caller-token")
	assert.NoError(t, callGroupGet(passthroughClient(t, first, httpClient)))

	// The middleware has seen the rotated token in the answer of the first call. A
	// client that cached it the way the service account mode does would now send it
	// for the second caller, whose own credential would be lost.
	second := context.WithValue(context.Background(), mwauthv1.RequestTokenKey, "second-caller-token")
	assert.NoError(t, callGroupGet(passthroughClient(t, second, httpClient)))

	assert.Equal(t, []string{"first-caller-token", "second-caller-token"}, rt.recordedTokens())
}

// Config.PassthroughToken is what a service sets to speak for its caller: the very same
// configuration that used to bind no middleware at all now binds the pass through one.
func TestCompletedConfigPassthroughBindsTheMiddleware(t *testing.T) {
	rt := &recordingRoundTripper{}

	cfg := NewConfig()
	cfg.ServerAddress = "http://heimdallr.test"
	cfg.PassthroughToken = true
	// A client either speaks for itself or for its caller, the credentials of the
	// configuration are ignored when the pass through is on.
	cfg.APIKey = "service-account-key"
	cfg.APISecret = "service-account-secret"

	client, err := cfg.Complete().NewClient()
	assert.NoError(t, err)
	assert.NotNil(t, client)
	// The global registry stays empty, the middleware is bound to this client only.
	assert.Empty(t, mwclientv1.GetMiddlewares())

	// CompletedConfig.NewClient uses the process wide context, which carries no
	// credential, so the call is refused before anything leaves the process.
	err = callGroupGet(client)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, mwauthv1.ErrCallerTokenMissing), "got %v, want ErrCallerTokenMissing", err)
	assert.Empty(t, rt.recordedTokens())
}

// A rejected caller token is answered as is: the middleware owns no credential to renew
// and must never log a service account in to replay the request of the caller.
func TestPassthroughDoesNotReplayARejectedRequest(t *testing.T) {
	var calls int
	var mu sync.Mutex
	server := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		return &http.Response{
			StatusCode: http.StatusUnauthorized,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"code":401,"msg":"token is expired"}`)),
			Request:    req,
		}, nil
	})}

	ctx := context.WithValue(context.Background(), mwauthv1.RequestTokenKey, "expired-caller-token")
	err := callGroupGet(passthroughClient(t, ctx, server))

	assert.Error(t, err)
	assert.Equal(t, 1, calls, "the request of the caller must not be replayed")
}

// roundTripFunc adapts a function to http.RoundTripper.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
