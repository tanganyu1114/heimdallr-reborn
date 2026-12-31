package encoder

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	mcpapiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_mcp/v1"
	wirev1 "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/transport/v1/wire"
)

// sampleProxyServiceInfoView builds one proxied service carrying every field
// the encoder copies, TLS summaries included.
func sampleProxyServiceInfoView() mcpapiv1.ProxyServiceInfoView {
	return mcpapiv1.ProxyServiceInfoView{
		ServerName:          "https.example.test",
		ServerPort:          443,
		Location:            "/mtls",
		IfCondition:         "($arg_token)",
		ProxyOriginalURL:    "https://backend.internal:8443",
		ProxyURI:            "/v1",
		ProxyProtocol:       "HTTPS",
		ProxyServiceComment: "server\t|\tlocation",
		ProxyAddress: []mcpapiv1.ProxiedAddressView{{
			DomainName: "backend.internal", Port: 8443,
			Sockets: []mcpapiv1.SocketView{{
				IPv4: "10.0.0.1", Port: 8443, TCPConnectivity: 1, UDPConnectivity: 0,
			}},
			ResolveErr: &mcpapiv1.ResolveErrorView{Message: "lookup failed", Error: "no such host", Code: 2},
		}},
		ContextPos: mcpapiv1.ContextPositionView{Config: "C:\\config_test\\nginx.conf", ContextPosPath: []int{3, 1}},
		ProxyTLSClient: &mcpapiv1.ProxyTLSClientView{
			Enabled:        true,
			Certificate:    []string{"/etc/nginx/tls/client.crt", "/etc/nginx/tls/client-ec.crt"},
			CertificateKey: []string{"/etc/nginx/tls/client.key"},
		},
		ServerTLS: &mcpapiv1.ServerTLSView{
			Enabled:        true,
			Certificate:    []string{"/etc/nginx/tls/server.crt"},
			CertificateKey: []string{"/etc/nginx/tls/server.key", "/etc/nginx/tls/server-ec.key"},
		},
	}
}

// wantWireProxyServiceInfoView is the wire shape of sampleProxyServiceInfoView.
func wantWireProxyServiceInfoView() wirev1.ProxyServiceInfoView {
	return wirev1.ProxyServiceInfoView{
		ServerName:          "https.example.test",
		ServerPort:          443,
		Location:            "/mtls",
		IfCondition:         "($arg_token)",
		ProxyOriginalURL:    "https://backend.internal:8443",
		ProxyURI:            "/v1",
		ProxyProtocol:       "HTTPS",
		ProxyServiceComment: "server\t|\tlocation",
		ProxyAddress: []wirev1.ProxiedAddressView{{
			DomainName: "backend.internal", Port: 8443,
			Sockets: []*wirev1.SocketView{{
				IPv4: "10.0.0.1", Port: 8443, TCPConnectivity: 1, UDPConnectivity: 0,
			}},
			ResolveErr: &wirev1.ResolveErrorView{Message: "lookup failed", Error: "no such host", Code: 2},
		}},
		ContextPos: wirev1.ContextPositionView{Config: "C:\\config_test\\nginx.conf", ContextPosPath: []int{3, 1}},
		ProxyTLSClient: &wirev1.ProxyTLSClientView{
			Enabled:        true,
			Certificate:    []string{"/etc/nginx/tls/client.crt", "/etc/nginx/tls/client-ec.crt"},
			CertificateKey: []string{"/etc/nginx/tls/client.key"},
		},
		ServerTLS: &wirev1.ServerTLSView{
			Enabled:        true,
			Certificate:    []string{"/etc/nginx/tls/server.crt"},
			CertificateKey: []string{"/etc/nginx/tls/server.key", "/etc/nginx/tls/server-ec.key"},
		},
	}
}

func TestNewGetProxyServiceInfoEncoder_CopiesTLSSummaries(t *testing.T) {
	encoded, err := NewGetProxyServiceInfoEncoder()(context.Background(), mcpapiv1.ProxyServiceInfoResp{
		Items: []mcpapiv1.ProxyServiceInfoView{sampleProxyServiceInfoView()},
	})
	if err != nil {
		t.Fatalf("the encoder error = %v", err)
	}
	want := wirev1.ProxyServiceInfoResponse{Items: []wirev1.ProxyServiceInfoView{wantWireProxyServiceInfoView()}}
	if !reflect.DeepEqual(encoded, want) {
		t.Fatalf("the encoded answer = %+v, want %+v", encoded, want)
	}
}

func TestNewGetProxyServiceInfoEncoder_LeavesAbsentTLSSummariesNil(t *testing.T) {
	view := sampleProxyServiceInfoView()
	view.ProxyTLSClient = nil
	view.ServerTLS = nil

	encoded, err := NewGetProxyServiceInfoEncoder()(context.Background(), mcpapiv1.ProxyServiceInfoResp{
		Items: []mcpapiv1.ProxyServiceInfoView{view},
	})
	if err != nil {
		t.Fatalf("the encoder error = %v", err)
	}
	if len(encoded.Items) != 1 {
		t.Fatalf("the encoded answer carries %d items, want 1", len(encoded.Items))
	}
	if encoded.Items[0].ProxyTLSClient != nil || encoded.Items[0].ServerTLS != nil {
		t.Fatalf("absent TLS summaries encoded to (%+v, %+v), want (nil, nil)",
			encoded.Items[0].ProxyTLSClient, encoded.Items[0].ServerTLS)
	}

	raw, err := json.Marshal(encoded)
	if err != nil {
		t.Fatalf("marshal the wire answer: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal the wire answer: %v", err)
	}
	items, ok := fields["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("the wire items = %T, want one object: %s", fields["items"], raw)
	}
	item, ok := items[0].(map[string]any)
	if !ok {
		t.Fatalf("the wire item = %T, want an object", items[0])
	}
	for _, absent := range []string{"proxy-tls-client", "server-tls"} {
		if _, found := item[absent]; found {
			t.Errorf("the wire item carries the %q key although the summary is absent: %s", absent, raw)
		}
	}
}

func TestNewConnectivityCheckEncoder_CopiesTLSSummaries(t *testing.T) {
	encoded, err := NewConnectivityCheckEncoder()(context.Background(), mcpapiv1.ConnectivityCheckResp{
		Info: sampleProxyServiceInfoView(),
	})
	if err != nil {
		t.Fatalf("the encoder error = %v", err)
	}
	want := wirev1.ConnectivityCheckResponse{Info: wantWireProxyServiceInfoView()}
	if !reflect.DeepEqual(encoded, want) {
		t.Fatalf("the encoded answer = %+v, want %+v", encoded, want)
	}

	// The probe answer publishes the TLS summaries under their kebab-case
	// keys next to the sockets the probe filled.
	raw, err := json.Marshal(encoded)
	if err != nil {
		t.Fatalf("marshal the wire answer: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatalf("unmarshal the wire answer: %v", err)
	}
	info, ok := fields["info"].(map[string]any)
	if !ok {
		t.Fatalf("the wire info = %T, want an object", fields["info"])
	}
	for _, key := range []string{"proxy-tls-client", "server-tls"} {
		summary, ok := info[key].(map[string]any)
		if !ok {
			t.Fatalf("the wire info misses the %q object: %s", key, raw)
		}
		for _, wantKey := range []string{"enabled", "certificate", "certificate-key"} {
			if _, found := summary[wantKey]; !found {
				t.Errorf("the %q summary misses the %q key: %v", key, wantKey, summary)
			}
		}
	}
}
