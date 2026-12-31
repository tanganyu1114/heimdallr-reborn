package v1

import (
	"encoding/json"
	"reflect"
	"testing"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"

	bifrostv1 "github.com/ClessLi/bifrost/api/bifrost/v1"
	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/context/local"
)

// sampleProxyServiceInfo builds a proxied service that carries every field the
// view publishes, TLS summaries included.
func sampleProxyServiceInfo() apiv1.ProxyServiceInfo {
	return apiv1.ProxyServiceInfo{
		ServerName:          "https.example.test",
		ServerPort:          443,
		Location:            "/mtls",
		IfCondition:         "($arg_token)",
		ProxyOriginalURL:    "https://backend.internal:8443",
		ProxyURI:            "/v1",
		ProxyProtocol:       "HTTPS",
		ProxyServiceComment: "server\t|\tlocation",
		ProxyAddress: []local.ProxiedAddress{{
			DomainName: "backend.internal", Port: 8443,
			Sockets: []*local.Socket{{
				IPv4: "10.0.0.1", Port: 8443,
				TCPConnectivity: bifrostv1.NetReachable, UDPConnectivity: bifrostv1.NetUnknown,
			}},
		}},
		ContextPos: apiv1.ConfigContextPos{Config: "C:\\config_test\\nginx.conf", ContextPosPath: []int{3, 1}},
		ProxyTLSClient: &apiv1.ProxyTLSClientConfig{
			Enabled:        true,
			Certificate:    []string{"/etc/nginx/tls/client.crt", "/etc/nginx/tls/client-ec.crt"},
			CertificateKey: []string{"/etc/nginx/tls/client.key"},
		},
		ServerTLS: &apiv1.ServerTLSConfig{
			Enabled:        true,
			Certificate:    []string{"/etc/nginx/tls/server.crt", "/etc/nginx/tls/server-ec.crt"},
			CertificateKey: []string{"/etc/nginx/tls/server.key", "/etc/nginx/tls/server-ec.key"},
		},
	}
}

func TestNewProxyServiceInfoView_ProjectsTLSSummaries(t *testing.T) {
	info := sampleProxyServiceInfo()

	got := NewProxyServiceInfoView(info)
	want := mcpapiv1.ProxyServiceInfoView{
		ServerName:          "https.example.test",
		ServerPort:          443,
		Location:            "/mtls",
		IfCondition:         "($arg_token)",
		ProxyOriginalURL:    "https://backend.internal:8443",
		ProxyURI:            "/v1",
		ProxyProtocol:       "HTTPS",
		ProxyServiceComment: "server\t|\tlocation",
		ProxyAddress: []mcpapiv1.ProxiedAddressView{{
			DomainName: "backend.internal",
			Port:       8443,
			Sockets: []mcpapiv1.SocketView{{
				IPv4: "10.0.0.1", Port: 8443,
				TCPConnectivity: int(bifrostv1.NetReachable), UDPConnectivity: int(bifrostv1.NetUnknown),
			}},
		}},
		ContextPos: mcpapiv1.ContextPositionView{Config: "C:\\config_test\\nginx.conf", ContextPosPath: []int{3, 1}},
		ProxyTLSClient: &mcpapiv1.ProxyTLSClientView{
			Enabled:        true,
			Certificate:    []string{"/etc/nginx/tls/client.crt", "/etc/nginx/tls/client-ec.crt"},
			CertificateKey: []string{"/etc/nginx/tls/client.key"},
		},
		ServerTLS: &mcpapiv1.ServerTLSView{
			Enabled:        true,
			Certificate:    []string{"/etc/nginx/tls/server.crt", "/etc/nginx/tls/server-ec.crt"},
			CertificateKey: []string{"/etc/nginx/tls/server.key", "/etc/nginx/tls/server-ec.key"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("NewProxyServiceInfoView() = %+v, want %+v", got, want)
	}
}

func TestNewProxyServiceInfoView_MatchesBackendJSON(t *testing.T) {
	info := sampleProxyServiceInfo()

	backendJSON, err := json.Marshal(info)
	if err != nil {
		t.Fatalf("marshal the backend record: %v", err)
	}
	viewJSON, err := json.Marshal(NewProxyServiceInfoView(info))
	if err != nil {
		t.Fatalf("marshal the view: %v", err)
	}

	var backendFields, viewFields map[string]any
	if err := json.Unmarshal(backendJSON, &backendFields); err != nil {
		t.Fatalf("unmarshal the backend record: %v", err)
	}
	if err := json.Unmarshal(viewJSON, &viewFields); err != nil {
		t.Fatalf("unmarshal the view: %v", err)
	}
	if !reflect.DeepEqual(viewFields, backendFields) {
		t.Fatalf("the view JSON = %v, want the backend JSON %v", viewFields, backendFields)
	}

	// The TLS summaries travel under their kebab-case keys, nested paths
	// included.
	key, present := viewFields["proxy-tls-client"]
	if !present {
		t.Fatalf("the view JSON misses the proxy-tls-client key: %s", viewJSON)
	}
	clientTLS, ok := key.(map[string]any)
	if !ok {
		t.Fatalf("proxy-tls-client = %T, want an object", key)
	}
	for _, wantKey := range []string{"enabled", "certificate", "certificate-key"} {
		if _, found := clientTLS[wantKey]; !found {
			t.Errorf("proxy-tls-client misses the %q key: %v", wantKey, clientTLS)
		}
	}
	serverTLS, ok := viewFields["server-tls"].(map[string]any)
	if !ok {
		t.Fatalf("server-tls = %T, want an object", viewFields["server-tls"])
	}
	for _, wantKey := range []string{"enabled", "certificate", "certificate-key"} {
		if _, found := serverTLS[wantKey]; !found {
			t.Errorf("server-tls misses the %q key: %v", wantKey, serverTLS)
		}
	}
}

func TestNewProxyServiceInfoView_LeavesAbsentTLSSummariesNil(t *testing.T) {
	info := sampleProxyServiceInfo()
	info.ProxyTLSClient = nil
	info.ServerTLS = nil

	view := NewProxyServiceInfoView(info)
	if view.ProxyTLSClient != nil || view.ServerTLS != nil {
		t.Fatalf("absent TLS summaries projected to (%+v, %+v), want (nil, nil)", view.ProxyTLSClient, view.ServerTLS)
	}
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("marshal the view: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal the view: %v", err)
	}
	for _, absent := range []string{"proxy-tls-client", "server-tls"} {
		if _, found := fields[absent]; found {
			t.Errorf("the view JSON carries the %q key although the summary is absent: %s", absent, raw)
		}
	}
}

func TestNewProxyServiceInfoView_ProjectsDisabledTLSSummariesWithoutPaths(t *testing.T) {
	info := sampleProxyServiceInfo()
	info.ProxyTLSClient = &apiv1.ProxyTLSClientConfig{}
	info.ServerTLS = &apiv1.ServerTLSConfig{}

	view := NewProxyServiceInfoView(info)
	if view.ProxyTLSClient == nil || view.ProxyTLSClient.Enabled ||
		len(view.ProxyTLSClient.Certificate) != 0 || len(view.ProxyTLSClient.CertificateKey) != 0 {
		t.Errorf("the disabled client TLS summary = %+v, want enabled=false without paths", view.ProxyTLSClient)
	}
	if view.ServerTLS == nil || view.ServerTLS.Enabled ||
		len(view.ServerTLS.Certificate) != 0 || len(view.ServerTLS.CertificateKey) != 0 {
		t.Errorf("the disabled server TLS summary = %+v, want enabled=false without paths", view.ServerTLS)
	}
	raw, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("marshal the view: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal the view: %v", err)
	}
	serverTLS, ok := fields["server-tls"].(map[string]any)
	if !ok {
		t.Fatalf("server-tls = %T, want an object", fields["server-tls"])
	}
	if _, found := serverTLS["certificate"]; found {
		t.Errorf("the disabled server TLS summary carries certificate paths: %v", serverTLS)
	}
	if _, found := serverTLS["certificate-key"]; found {
		t.Errorf("the disabled server TLS summary carries certificate-key paths: %v", serverTLS)
	}
}

func TestNewProxyServiceInfosView_ProjectsEveryRow(t *testing.T) {
	info := sampleProxyServiceInfo()
	plain := apiv1.ProxyServiceInfo{
		ServerName: "plain.example.test", ServerPort: 80, Location: "/plain",
		ProxyProtocol: "HTTP", ProxyOriginalURL: "http://backend.internal",
		ProxyTLSClient: &apiv1.ProxyTLSClientConfig{},
		ServerTLS:      &apiv1.ServerTLSConfig{},
	}

	views := NewProxyServiceInfosView([]apiv1.ProxyServiceInfo{info, plain})
	if len(views) != 2 {
		t.Fatalf("NewProxyServiceInfosView() returned %d views, want 2", len(views))
	}
	if !reflect.DeepEqual(views[0], NewProxyServiceInfoView(info)) {
		t.Errorf("the first view = %+v, want the projection of the first row", views[0])
	}
	if views[1].ServerName != "plain.example.test" || views[1].ProxyTLSClient == nil || views[1].ServerTLS == nil {
		t.Errorf("the second view = %+v, want the plain row with empty TLS summaries", views[1])
	}
}
