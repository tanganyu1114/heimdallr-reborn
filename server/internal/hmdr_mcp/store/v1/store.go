// Package v1 is the store layer of the Heimdallr MCP service.
//
// It is the only layer allowed to reach the Heimdallr backend, and it does so
// exclusively through the client SDK of the project: no database access and no
// hand written HTTP request.
//
// The SDK services capture the context they are built with, so every method
// builds one SDK client bound to the context of the caller. A client instance
// is never shared between callers: a cached client would send the credential of
// one caller with the request of another.
package v1

//go:generate mockgen -self_package=github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1 -destination=mock_store.go -package=v1 github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/store/v1 Factory,AgentInfoStore,GroupStore,HostStore,WebServerConfigStore,WebServerStatisticsStore,WebServerBinCMDStore

import (
	"context"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"

	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration"
	utilsV3 "github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/utils"
)

// Factory grants access to the store of every domain of the service.
//
// The factory owns no resource: the shared HTTP client and the connectivity
// cache are injected by the assembly, which also releases them. A Close here
// would make the store a second owner of a client it only borrows.
type Factory interface {
	AgentInfos() AgentInfoStore
	Groups() GroupStore
	Hosts() HostStore
	WebServerConfigs() WebServerConfigStore
	WebServerStatistics() WebServerStatisticsStore
	WebServerBinCMDs() WebServerBinCMDStore
}

// AgentInfoStore reads the whole agent inventory in one call.
type AgentInfoStore interface {
	Get(ctx context.Context) ([]apiv1.GroupInfo, error)
}

// GroupStore reads the groups of the inventory.
type GroupStore interface {
	Get(ctx context.Context, opts *apiv1.IDOptions) (*apiv1.Group, error)
	List(ctx context.Context, opts *apiv1.ListOptions) (*apiv1.GroupList, error)
}

// HostStore reads the hosts of the inventory.
//
// The records it answers carry the agent token of the host; a layer above has
// to drop it before the record reaches a caller.
type HostStore interface {
	Get(ctx context.Context, opts *apiv1.IDOptions) (*apiv1.Host, error)
	List(ctx context.Context, opts *apiv1.ListOptions) (*apiv1.HostList, error)
}

// WebServerConfigStore reads and writes the nginx configuration of a web
// server.
//
// A successful write drops the cached connectivity answers of the server: the
// proxied services of a configuration that changed are no longer the ones that
// were probed.
type WebServerConfigStore interface {
	GetOptions(ctx context.Context) ([]apiv1.BifrostGroupMeta, error)
	GetConfigTextLines(ctx context.Context, opts *apiv1.WebServerOptions) (string, error)
	GetContextTextLines(ctx context.Context, opts *apiv1.WebServerConfigTargetContextOptions) (string, error)
	GetConfig(ctx context.Context, opts *apiv1.WebServerOptions) (configuration.NginxConfig, utilsV3.ConfigFingerprints, error)
	GetIncludedConfigs(ctx context.Context, opts *apiv1.WebServerConfigTargetContextOptions) ([]string, error)
	SearchContextPositions(ctx context.Context, opts *apiv1.WebServerConfigContextPosSearchOptions) ([]apiv1.ConfigContextPos, error)

	InsertWithClone(ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta]) error
	InsertWithNew(ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta]) error
	Remove(ctx context.Context, opts *apiv1.WebServerConfigTargetContextOptions) error
	UpdateConfig(ctx context.Context, opts *apiv1.WebServerConfigUpdateOptions) error
	ModifyContextValue(ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta]) error
	ModifyWithClone(ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta]) error
	ChangeContextEnabledState(ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.ConfigContextEnabledStateMeta]) error
	ModifyWithNew(ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta]) error
	Move(ctx context.Context, opts *apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta]) error
}

// WebServerStatisticsStore reads the proxied services of a web server and
// probes them.
type WebServerStatisticsStore interface {
	GetProxyServiceInfo(ctx context.Context, opts *apiv1.WebServerOptions) ([]apiv1.ProxyServiceInfo, error)

	// ConnectivityCheckOfProxyService probes one proxied service. The answer
	// may be served from the connectivity cache and the probe guard bounds the
	// real probes, so the provenance of the answer travels through the
	// MetaHolder of the context instead of the return value.
	ConnectivityCheckOfProxyService(
		ctx context.Context, opts *apiv1.ConnectivityCheckOfProxiedServersRequestOptions,
	) (apiv1.ProxyServiceInfo, error)

	ExportProxyServiceInfoToExcel(ctx context.Context, opts *apiv1.WebServerOptions) ([]byte, error)
}

// WebServerBinCMDStore runs one binary command on one web server.
type WebServerBinCMDStore interface {
	Exec(ctx context.Context, req *apiv1.WebServerBinCMDExecRequest) (*apiv1.WebServerBinCMDExecResponse, error)
}
