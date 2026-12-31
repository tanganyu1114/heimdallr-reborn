package cache

import (
	"context"
	"strings"

	metav1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	storev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_api/store/v1"

	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/context/local"
)

// webServerStatisticsStore decorates the statistics store with the
// connectivity answer cache.
//
// The business logic of the connectivity check stays in the decorated store,
// which follows proxy_pass.go of bifrost: an HTTP proxy pass only checks TCP,
// a stream proxy pass checks TCP and UDP. The decorator only decides whether a
// real check is needed and fills the socket states of the service list from
// the remembered answers.
type webServerStatisticsStore struct {
	cacheStore *cacheStore
}

// GetProxyServiceInfo lists the proxied services of one web server and fills
// the socket connectivity the cache already knows about. It never probes.
func (w *webServerStatisticsStore) GetProxyServiceInfo(
	ctx context.Context, opts metav1.WebServerOptions,
) ([]metav1.ProxyServiceInfo, error) {
	proxies, err := w.cacheStore.next.WebServerStatistics().GetProxyServiceInfo(ctx, opts)
	if err != nil {
		return nil, err
	}
	conn := w.cacheStore.connectivity()
	if conn == nil {
		return proxies, nil
	}
	for i := range proxies {
		snapshot, ok := conn.Peek(connectivityKeyOf(opts, proxies[i].ContextPos))
		if !ok {
			continue
		}
		proxies[i].ProxyAddress = mergeProxyAddressConnectivity(
			proxies[i].ProxyProtocol, proxies[i].ProxyAddress, snapshot.ProxyAddress)
	}
	return proxies, nil
}

// ConnectivityCheckOfProxyService runs the connectivity check of one proxied
// service behind the cache and the probe gate.
func (w *webServerStatisticsStore) ConnectivityCheckOfProxyService(
	ctx context.Context, opts metav1.WebServerOptions, proxyPassPos metav1.ConfigContextPos,
) (metav1.ProxyServiceInfo, error) {
	key := connectivityKeyOf(opts, proxyPassPos)
	serverKey := ConnectivityServerKey(opts.GroupID, opts.HostID, opts.ServerName)
	probe := func(ctx context.Context) (metav1.ProxyServiceInfo, error) {
		return w.cacheStore.next.WebServerStatistics().ConnectivityCheckOfProxyService(ctx, opts, proxyPassPos)
	}
	info, _, err := w.cacheStore.connectivity().GetOrProbe(ctx, key, serverKey, probe)
	if err != nil {
		return info, err
	}
	return info, nil
}

// ExportProxyServiceInfoToExcel renders the proxied services of one web
// server as a workbook. Exporting reads the configuration only, so it neither
// needs nor touches the connectivity cache.
func (w *webServerStatisticsStore) ExportProxyServiceInfoToExcel(
	ctx context.Context, opts metav1.WebServerOptions,
) ([]byte, error) {
	return w.cacheStore.next.WebServerStatistics().ExportProxyServiceInfoToExcel(ctx, opts)
}

func newWebServerStatisticsStore(c *cacheStore) storev1.WebServerStatisticsStore {
	return &webServerStatisticsStore{cacheStore: c}
}

// connectivityKeyOf builds the cache key of one proxy pass of one web server.
func connectivityKeyOf(opts metav1.WebServerOptions, pos metav1.ConfigContextPos) string {
	return ConnectivityKey(opts.GroupID, opts.HostID, opts.ServerName, pos.Config, pos.ContextPosPath)
}

// connectivityChecksUDP reports whether the connectivity check of the given
// proxied protocol covers UDP as well.
//
// It mirrors proxy_pass.go of bifrost, which is the authority of the check: an
// HTTP proxy pass runs the TCP check only, a stream proxy pass runs the TCP
// and UDP check. The store reports "TCP/UDP" for a stream proxy pass and
// "HTTP" or "HTTPS" for an HTTP one.
func connectivityChecksUDP(protocol string) bool {
	switch strings.ToUpper(strings.TrimSpace(protocol)) {
	case "HTTP", "HTTPS":
		return false
	default:
		return true
	}
}

// mergeProxyAddressConnectivity hands back a copy of the addresses of a
// service list row whose sockets carry the connectivity of a remembered
// answer.
//
// The result owns its sockets: the addresses of a service list row point into
// the parsed configuration, which the answer must not be written into.
func mergeProxyAddressConnectivity(
	protocol string, targets, snapshot []local.ProxiedAddress,
) []local.ProxiedAddress {
	if len(targets) == 0 || len(snapshot) == 0 {
		return targets
	}
	checkUDP := connectivityChecksUDP(protocol)
	merged := make([]local.ProxiedAddress, len(targets))
	copy(merged, targets)
	for i := range merged {
		address := merged[i]
		source, ok := matchProxiedAddress(address, snapshot, i)
		if !ok {
			continue
		}
		sockets := make([]*local.Socket, len(address.Sockets))
		copy(sockets, address.Sockets)
		for j, socket := range sockets {
			if socket == nil {
				continue
			}
			sourceSocket := matchSocket(socket, source.Sockets, j)
			if sourceSocket == nil {
				continue
			}
			connected := *socket
			connected.TCPConnectivity = sourceSocket.TCPConnectivity
			if checkUDP {
				connected.UDPConnectivity = sourceSocket.UDPConnectivity
			}
			sockets[j] = &connected
		}
		address.Sockets = sockets
		merged[i] = address
	}
	return merged
}

// matchProxiedAddress finds the address of the remembered answer that
// belongs to the given address of a service list row, falling back to the
// same position in the list.
func matchProxiedAddress(
	target local.ProxiedAddress, snapshot []local.ProxiedAddress, fallback int,
) (local.ProxiedAddress, bool) {
	for _, candidate := range snapshot {
		if candidate.DomainName == target.DomainName && candidate.Port == target.Port {
			return candidate, true
		}
	}
	if fallback >= 0 && fallback < len(snapshot) {
		return snapshot[fallback], true
	}
	return local.ProxiedAddress{}, false
}

// matchSocket finds the socket of the remembered address that belongs to the
// given socket, falling back to the same position in the list.
func matchSocket(target *local.Socket, snapshot []*local.Socket, fallback int) *local.Socket {
	if target == nil {
		return nil
	}
	for _, candidate := range snapshot {
		if candidate == nil {
			continue
		}
		if candidate.IPv4 == target.IPv4 && candidate.Port == target.Port {
			return candidate
		}
	}
	if fallback >= 0 && fallback < len(snapshot) && snapshot[fallback] != nil {
		return snapshot[fallback]
	}
	return nil
}
