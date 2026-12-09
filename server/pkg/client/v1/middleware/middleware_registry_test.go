package middleware

import (
	"sync"
	"testing"

	txpclientv1 "github.com/tanganyu1114/heimdallr-reborn/server/pkg/client/v1/transport"

	"github.com/stretchr/testify/assert"
)

func noopMiddleware(factory txpclientv1.Factory) txpclientv1.Factory {
	return factory
}

func TestRegisterAndUnregister(t *testing.T) {
	t.Cleanup(func() {
		Unregister("test-middleware")
	})

	Register("test-middleware", noopMiddleware)

	assert.Contains(t, GetMiddlewares(), "test-middleware")

	Unregister("test-middleware")

	assert.NotContains(t, GetMiddlewares(), "test-middleware")
}

func TestGetMiddlewaresReturnsSnapshot(t *testing.T) {
	t.Cleanup(func() {
		Unregister("snapshot-middleware")
	})

	Register("snapshot-middleware", noopMiddleware)

	snapshot := GetMiddlewares()
	assert.Contains(t, snapshot, "snapshot-middleware")

	// The returned map is a snapshot, later changes of the registry must not
	// leak into an already returned map.
	Unregister("snapshot-middleware")

	assert.Contains(t, snapshot, "snapshot-middleware")
	assert.NotContains(t, GetMiddlewares(), "snapshot-middleware")
}

func TestRegistryIsConcurrencySafe(t *testing.T) {
	const goroutines = 20

	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()

			Register("concurrent-middleware", noopMiddleware)
			_ = GetMiddlewares()
			Unregister("concurrent-middleware")
		}(i)
	}
	wg.Wait()

	assert.NotContains(t, GetMiddlewares(), "concurrent-middleware")
}
