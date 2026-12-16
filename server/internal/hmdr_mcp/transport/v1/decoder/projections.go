package decoder

import (
	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"

	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/context_type"
)

// The wire types carry no projection onto the API types on purpose: they stay
// free of the API package so a change of the backend option types never
// reaches the shapes a client reads. The projection lives here, next to the
// decoders that need it.

// webServerOptions projects the wire target onto the options of the API.
func webServerOptions(target wirev1.WebServerTarget) apiv1.WebServerOptions {
	return apiv1.WebServerOptions{
		GroupID:    target.GroupID,
		HostID:     target.HostID,
		ServerName: target.ServerName,
	}
}

// configContextPos projects the wire position onto the position of the API.
func configContextPos(position wirev1.ContextPos) apiv1.ConfigContextPos {
	return apiv1.ConfigContextPos{
		Config:         position.Config,
		ContextPosPath: position.ContextPosPath,
	}
}

// newContextMeta projects the wire description onto the description of the
// API.
func newContextMeta(meta wirev1.NewContextMeta) apiv1.NewConfigContextMeta {
	children := make([]apiv1.NewConfigContextMeta, 0, len(meta.Children))
	for _, child := range meta.Children {
		children = append(children, newContextMeta(child))
	}
	return apiv1.NewConfigContextMeta{
		Enabled:             meta.Enabled,
		ContextType:         context_type.ContextType(meta.ContextType),
		ContextValue:        meta.ContextValue,
		ChildrenContextMeta: children,
	}
}
