package v1

import (
	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"

	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/context/local"
)

// The projections of the backend records onto the views the tools publish.
//
// They stay in the service layer instead of the contract package or the
// transport: what a caller may read is a rule of the service, and a projection
// is the one place a rule about a record is applied. Every answer of the
// service is a view, so no backend type of the HTTP contract reaches a
// response DTO.

// NewGroupView projects one group of the inventory.
func NewGroupView(group *apiv1.Group) mcpapiv1.GroupView {
	if group == nil {
		return mcpapiv1.GroupView{}
	}
	return mcpapiv1.GroupView{
		ID:          group.ID,
		CreatedAt:   group.CreatedAt,
		UpdatedAt:   group.UpdatedAt,
		Name:        group.Name,
		Description: group.Description,
		Sequence:    group.Sequence,
	}
}

// NewGroupInfosView projects the fleet of the inventory tool.
func NewGroupInfosView(groups []apiv1.GroupInfo) []mcpapiv1.GroupInfoView {
	views := make([]mcpapiv1.GroupInfoView, 0, len(groups))
	for _, group := range groups {
		views = append(views, NewGroupInfoView(group))
	}
	return views
}

// NewGroupInfoView projects one group of the fleet together with its hosts.
func NewGroupInfoView(group apiv1.GroupInfo) mcpapiv1.GroupInfoView {
	return mcpapiv1.GroupInfoView{
		Name:  group.Name,
		Hosts: NewHostInfosView(group.Hosts),
	}
}

// NewHostInfosView projects the hosts of one group of the fleet.
func NewHostInfosView(hosts []apiv1.HostInfo) []mcpapiv1.HostInfoView {
	views := make([]mcpapiv1.HostInfoView, 0, len(hosts))
	for _, host := range hosts {
		views = append(views, mcpapiv1.HostInfoView{
			Name:        host.Name,
			IPAddr:      host.Ipaddr,
			Description: host.Descrip,
			Status:      host.Status,
			Agent:       NewAgentInfoView(host.AgentInfo),
		})
	}
	return views
}

// NewAgentInfoView projects the last report of one agent.
func NewAgentInfoView(info apiv1.AgentInfo) mcpapiv1.AgentInfoView {
	webServers := make([]mcpapiv1.WebServerStatusView, 0, len(info.StatusList))
	for _, status := range info.StatusList {
		webServers = append(webServers, mcpapiv1.WebServerStatusView{
			Name:    status.Name,
			Status:  status.Status,
			Version: status.Version,
		})
	}
	return mcpapiv1.AgentInfoView{
		OS:             info.OS,
		Time:           info.Time,
		CPU:            info.Cpu,
		Mem:            info.Mem,
		Disk:           info.Disk,
		WebServers:     webServers,
		BifrostVersion: info.BifrostVersion,
	}
}

// NewGroupMetasView projects the group, host and web server tree.
func NewGroupMetasView(groups []apiv1.BifrostGroupMeta) []mcpapiv1.GroupMetaView {
	views := make([]mcpapiv1.GroupMetaView, 0, len(groups))
	for _, group := range groups {
		views = append(views, mcpapiv1.GroupMetaView{
			Label:    group.Label,
			Value:    group.Value,
			Children: newHostMetasView(group.Children),
		})
	}
	return views
}

// newHostMetasView projects the hosts of one group of the tree.
func newHostMetasView(hosts []*apiv1.BifrostMeta) []mcpapiv1.HostMetaView {
	views := make([]mcpapiv1.HostMetaView, 0, len(hosts))
	for _, host := range hosts {
		if host == nil {
			continue
		}
		views = append(views, mcpapiv1.HostMetaView{
			Label:    host.Label,
			Value:    host.Value,
			Children: newWebServerMetasView(host.Children),
		})
	}
	return views
}

// newWebServerMetasView projects the web servers of one host of the tree.
func newWebServerMetasView(webServers []*apiv1.WebSrvMeta) []mcpapiv1.WebServerMetaView {
	views := make([]mcpapiv1.WebServerMetaView, 0, len(webServers))
	for _, webServer := range webServers {
		if webServer == nil {
			continue
		}
		views = append(views, mcpapiv1.WebServerMetaView{
			Label: webServer.Label,
			Value: webServer.Value,
		})
	}
	return views
}

// NewContextPositionView projects the position of one context.
func NewContextPositionView(position apiv1.ConfigContextPos) mcpapiv1.ContextPositionView {
	return mcpapiv1.ContextPositionView{
		Config:         position.Config,
		ContextPosPath: position.ContextPosPath,
	}
}

// NewContextPositionsView projects the positions of the position search.
func NewContextPositionsView(positions []apiv1.ConfigContextPos) []mcpapiv1.ContextPositionView {
	views := make([]mcpapiv1.ContextPositionView, 0, len(positions))
	for _, position := range positions {
		views = append(views, NewContextPositionView(position))
	}
	return views
}

// NewProxyServiceInfosView projects the proxied services of one web server.
func NewProxyServiceInfosView(infos []apiv1.ProxyServiceInfo) []mcpapiv1.ProxyServiceInfoView {
	views := make([]mcpapiv1.ProxyServiceInfoView, 0, len(infos))
	for _, info := range infos {
		views = append(views, NewProxyServiceInfoView(info))
	}
	return views
}

// NewProxyServiceInfoView projects one proxied service, whose addresses carry
// the connectivity state the probe observed.
func NewProxyServiceInfoView(info apiv1.ProxyServiceInfo) mcpapiv1.ProxyServiceInfoView {
	return mcpapiv1.ProxyServiceInfoView{
		ServerName:          info.ServerName,
		ServerPort:          info.ServerPort,
		Location:            info.Location,
		IfCondition:         info.IfCondition,
		ProxyOriginalURL:    info.ProxyOriginalURL,
		ProxyURI:            info.ProxyURI,
		ProxyProtocol:       info.ProxyProtocol,
		ProxyAddress:        newProxiedAddressesView(info.ProxyAddress),
		ProxyServiceComment: info.ProxyServiceComment,
		ContextPos:          NewContextPositionView(info.ContextPos),
		ProxyTLSClient:      newProxyTLSClientView(info.ProxyTLSClient),
		ServerTLS:           newServerTLSView(info.ServerTLS),
	}
}

// newProxyTLSClientView projects the client side mutual TLS summary of one
// proxied service.
func newProxyTLSClientView(cfg *apiv1.ProxyTLSClientConfig) *mcpapiv1.ProxyTLSClientView {
	if cfg == nil {
		return nil
	}
	return &mcpapiv1.ProxyTLSClientView{
		Enabled:        cfg.Enabled,
		Certificate:    cfg.Certificate,
		CertificateKey: cfg.CertificateKey,
	}
}

// newServerTLSView projects the server TLS summary of one proxied service.
func newServerTLSView(cfg *apiv1.ServerTLSConfig) *mcpapiv1.ServerTLSView {
	if cfg == nil {
		return nil
	}
	return &mcpapiv1.ServerTLSView{
		Enabled:        cfg.Enabled,
		Certificate:    cfg.Certificate,
		CertificateKey: cfg.CertificateKey,
	}
}

// newProxiedAddressesView projects the addresses of one proxied service.
func newProxiedAddressesView(addresses []local.ProxiedAddress) []mcpapiv1.ProxiedAddressView {
	views := make([]mcpapiv1.ProxiedAddressView, 0, len(addresses))
	for _, address := range addresses {
		views = append(views, mcpapiv1.ProxiedAddressView{
			DomainName: address.DomainName,
			Port:       address.Port,
			Sockets:    newSocketsView(address.Sockets),
			ResolveErr: newResolveErrorView(address.ResolveErr),
		})
	}
	return views
}

// newSocketsView projects the sockets of one address.
func newSocketsView(sockets []*local.Socket) []mcpapiv1.SocketView {
	views := make([]mcpapiv1.SocketView, 0, len(sockets))
	for _, socket := range sockets {
		if socket == nil {
			continue
		}
		views = append(views, mcpapiv1.SocketView{
			IPv4:            socket.IPv4,
			Port:            socket.Port,
			TCPConnectivity: int(socket.TCPConnectivity),
			UDPConnectivity: int(socket.UDPConnectivity),
		})
	}
	return views
}

// newResolveErrorView projects the reason an address could not be resolved.
func newResolveErrorView(resolveErr *local.JSONError) *mcpapiv1.ResolveErrorView {
	if resolveErr == nil {
		return nil
	}
	return &mcpapiv1.ResolveErrorView{
		Message: resolveErr.Message,
		Error:   resolveErr.Error,
		Code:    resolveErr.Code,
	}
}
