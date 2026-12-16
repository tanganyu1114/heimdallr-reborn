package local

import (
	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/probe"
)

// ConnectivityAnswers is the connectivity cache as the store hands it back.
//
// The cache, its single flight, the probe gate and the jitter live in the
// probe package, which knows nothing about the Heimdallr API. The store binds
// them to the answer type it serves, so the rest of the service never sees the
// generic parameter.
type ConnectivityAnswers = probe.Cache[apiv1.ProxyServiceInfo]

// NewConnectivityAnswers builds the shared cache and the probe gate it drives.
//
// A nil cache or gate configuration falls back to the documented defaults; the
// server assembly resolves the configured values and maps them onto the probe
// settings.
func NewConnectivityAnswers(
	cache *probe.CacheSettings, gate *probe.GateSettings,
) *ConnectivityAnswers {
	return probe.NewCache[apiv1.ProxyServiceInfo](cache, probe.NewGate(gate))
}
