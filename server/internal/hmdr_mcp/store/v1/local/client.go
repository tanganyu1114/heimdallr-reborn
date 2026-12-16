package local

import (
	"context"
	"net/http"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/token"
	clientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1"
	mwclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/middleware"
	mwauthv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/middleware/auth"
	svcclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/service"

	"github.com/ClessLi/component-base/pkg/errors"
)

// clientBuilder creates one SDK client per request.
//
// The services of the SDK capture the context they are built with, so a shared
// client would carry the credential of whichever caller happened to build it.
// The builder is a constructor and never a cache: running it is cheap (an HTTP
// transport wrapper around the shared http.ClientOptions and a few structs) and it is
// what keeps concurrent callers apart.
type clientBuilder struct {
	httpClient *http.Client
	baseURL    string
}

// build returns a client bound to the credential carried by ctx.
//
// The credential is required here again instead of trusted from the layer
// above: this is the last point where a missing credential can become the
// documented error code instead of an anonymous outbound request.
func (b *clientBuilder) build(ctx context.Context) (svcclientv1.Factory, error) {
	credential, err := token.Require(ctx)
	if err != nil {
		return nil, err
	}
	if b.baseURL == "" {
		return nil, errors.New("the Heimdallr base URL of the store is empty")
	}

	sdkCtx := token.WithSDKContext(ctx, credential)
	client, err := clientv1.NewClientWithMiddlewaresAndContext(
		sdkCtx,
		b.httpClient,
		b.baseURL,
		map[string]mwclientv1.Middleware{
			mwauthv1.MiddlewareName: mwauthv1.AuthMiddleware("", "", 0),
		},
	)
	if err != nil {
		return nil, err
	}
	return client, nil
}

// fetch builds a client for one read-only call and maps an SDK failure onto
// the documented error codes. It keeps the per request client rule and the
// error mapping in one place instead of repeating them in every method.
func fetch[T any](
	ctx context.Context, clients *clientBuilder, call func(svcclientv1.Factory) (T, error),
) (T, error) {
	var zero T
	client, err := clients.build(ctx)
	if err != nil {
		return zero, err
	}
	value, err := call(client)
	if err != nil {
		return zero, mapSDKError(err)
	}
	return value, nil
}
