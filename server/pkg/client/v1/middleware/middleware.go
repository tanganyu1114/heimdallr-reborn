package middleware

import (
	"sync"

	txpclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/transport"
)

// Middleware defines the middleware function type.
type Middleware func(factory txpclientv1.Factory) txpclientv1.Factory

var (
	middlewaresMu sync.RWMutex
	middlewares   = make(map[string]Middleware)
)

// Register registers a middleware with the given name.
//
// The registry is process wide, every client created afterwards through
// v1.NewClient loads it, and registering the same name again replaces the
// previous entry. CompletedConfig.NewClient does not use this registry, it
// binds the authentication middleware to the client instance instead, so a
// registration here must not be used to carry more than one set of credentials.
func Register(name string, m Middleware) {
	middlewaresMu.Lock()
	defer middlewaresMu.Unlock()

	middlewares[name] = m
}

// Unregister removes the middleware registered with the given name.
func Unregister(name string) {
	middlewaresMu.Lock()
	defer middlewaresMu.Unlock()

	delete(middlewares, name)
}

// GetMiddlewares returns a snapshot of all registered middlewares.
//
// The returned map is a copy, later changes of the registry do not affect it.
// It is empty unless Register was called explicitly, in particular
// CompletedConfig.NewClient never writes to the registry.
func GetMiddlewares() map[string]Middleware {
	middlewaresMu.RLock()
	defer middlewaresMu.RUnlock()

	snapshot := make(map[string]Middleware, len(middlewares))
	for name, m := range middlewares {
		snapshot[name] = m
	}
	return snapshot
}
