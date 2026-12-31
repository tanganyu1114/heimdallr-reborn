package bifrosts

import (
	"context"
	"slices"
	"testing"

	v1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"
	"github.com/tanganyu1114/heimdallr-reborn/server/global"
	"github.com/tanganyu1114/heimdallr-reborn/server/internal/pkg/bifrosts"

	bifrostclinetv1 "github.com/ClessLi/bifrost/pkg/client/bifrost/v1"
	"github.com/ClessLi/bifrost/pkg/client/bifrost/v1/service"
	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration"
	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/context/local"
	utilsV3 "github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/utils"
	"github.com/marmotedu/errors"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
)

// tlsFixtureConfigJSON holds one configuration that covers the TLS summary
// rules: HTTPS through listen ssl and through ssl on, multiple certificates,
// the parent http fallback, a plain HTTP server with leftover certificates,
// proxy_ssl_certificate inheritance and override, an if branch, a disabled
// location, and stream servers.
const tlsFixtureConfigJSON = `{
  "main-config": "C:\\config_test\\tls\\nginx.conf",
  "configs": {
    "C:\\config_test\\tls\\nginx.conf": {
      "enabled": true,
      "context-type": "config",
      "value": "C:\\config_test\\tls\\nginx.conf",
      "params": [
        {
          "enabled": true,
          "context-type": "http",
          "params": [
            {"enabled": true, "context-type": "directive", "value": "ssl_certificate /etc/nginx/tls/http-fallback.crt"},
            {"enabled": true, "context-type": "directive", "value": "ssl_certificate_key /etc/nginx/tls/http-fallback.key"},
            {
              "enabled": true,
              "context-type": "server",
              "params": [
                {"enabled": true, "context-type": "directive", "value": "listen 443 ssl"},
                {"enabled": true, "context-type": "directive", "value": "server_name https.example.test"},
                {"enabled": true, "context-type": "directive", "value": "ssl_certificate /etc/nginx/tls/server.crt"},
                {"enabled": true, "context-type": "directive", "value": "ssl_certificate /etc/nginx/tls/server-ec.crt"},
                {"enabled": true, "context-type": "directive", "value": "ssl_certificate_key /etc/nginx/tls/server.key"},
                {"enabled": true, "context-type": "directive", "value": "ssl_certificate_key /etc/nginx/tls/server-ec.key"},
                {"enabled": true, "context-type": "directive", "value": "ssl_protocols TLSv1.2 TLSv1.3"},
                {"enabled": true, "context-type": "directive", "value": "ssl_client_certificate /etc/nginx/tls/ca.crt"},
                {"enabled": false, "context-type": "directive", "value": "ssl_certificate /etc/nginx/tls/disabled.crt"},
                {
                  "enabled": true,
                  "context-type": "location",
                  "value": "/api",
                  "params": [
                    {"enabled": true, "context-type": "directive", "value": "proxy_ssl_verify on"},
                    {"enabled": true, "context-type": "directive", "value": "proxy_ssl_protocols TLSv1.2"},
                    {
                      "enabled": true,
                      "context-type": "dir_http_proxy_pass",
                      "value": "http://127.0.0.1:8080",
                      "proxy-pass": {
                        "original-url": "http://127.0.0.1:8080",
                        "protocol": "http",
                        "addresses": [{"domain-name": "127.0.0.1", "port": 8080, "sockets": [], "resolve-err": null}],
                        "uri": ""
                      }
                    }
                  ]
                },
                {
                  "enabled": true,
                  "context-type": "location",
                  "value": "/mtls",
                  "params": [
                    {"enabled": true, "context-type": "directive", "value": "proxy_ssl_certificate \"/etc/nginx/tls/client.crt\""},
                    {"enabled": true, "context-type": "directive", "value": "proxy_ssl_certificate_key '/etc/nginx/tls/client.key'"},
                    {"enabled": true, "context-type": "directive", "value": "proxy_ssl_verify on"},
                    {
                      "enabled": true,
                      "context-type": "dir_http_proxy_pass",
                      "value": "https://127.0.0.1:8443",
                      "proxy-pass": {
                        "original-url": "https://127.0.0.1:8443",
                        "protocol": "https",
                        "addresses": [{"domain-name": "127.0.0.1", "port": 8443, "sockets": [], "resolve-err": null}],
                        "uri": ""
                      }
                    }
                  ]
                },
                {
                  "enabled": true,
                  "context-type": "location",
                  "value": "/if-branch",
                  "params": [
                    {
                      "enabled": true,
                      "context-type": "if",
                      "value": "($arg_token)",
                      "params": [
                        {"enabled": true, "context-type": "directive", "value": "proxy_ssl_certificate /etc/nginx/tls/if.crt"},
                        {"enabled": true, "context-type": "directive", "value": "proxy_ssl_certificate_key /etc/nginx/tls/if.key"},
                        {
                          "enabled": true,
                          "context-type": "dir_http_proxy_pass",
                          "value": "http://127.0.0.1:8081",
                          "proxy-pass": {
                            "original-url": "http://127.0.0.1:8081",
                            "protocol": "http",
                            "addresses": [{"domain-name": "127.0.0.1", "port": 8081, "sockets": [], "resolve-err": null}],
                            "uri": ""
                          }
                        }
                      ]
                    }
                  ]
                },
                {
                  "enabled": false,
                  "context-type": "location",
                  "value": "/disabled",
                  "params": [
                    {"enabled": true, "context-type": "directive", "value": "proxy_ssl_certificate /etc/nginx/tls/disabled-location.crt"},
                    {"enabled": true, "context-type": "directive", "value": "proxy_ssl_certificate_key /etc/nginx/tls/disabled-location.key"},
                    {
                      "enabled": true,
                      "context-type": "dir_http_proxy_pass",
                      "value": "http://127.0.0.1:8082",
                      "proxy-pass": {
                        "original-url": "http://127.0.0.1:8082",
                        "protocol": "http",
                        "addresses": [{"domain-name": "127.0.0.1", "port": 8082, "sockets": [], "resolve-err": null}],
                        "uri": ""
                      }
                    }
                  ]
                }
              ]
            },
            {
              "enabled": true,
              "context-type": "server",
              "params": [
                {"enabled": true, "context-type": "directive", "value": "listen 8443"},
                {"enabled": true, "context-type": "directive", "value": "ssl on"},
                {"enabled": true, "context-type": "directive", "value": "server_name legacy-https.example.test"},
                {"enabled": true, "context-type": "directive", "value": "ssl_certificate /etc/nginx/tls/legacy.crt"},
                {"enabled": true, "context-type": "directive", "value": "ssl_certificate_key /etc/nginx/tls/legacy.key"},
                {"enabled": true, "context-type": "directive", "value": "proxy_ssl_certificate /etc/nginx/tls/inherited.crt"},
                {"enabled": true, "context-type": "directive", "value": "proxy_ssl_certificate_key /etc/nginx/tls/inherited.key"},
                {
                  "enabled": true,
                  "context-type": "location",
                  "value": "/inherit",
                  "params": [
                    {
                      "enabled": true,
                      "context-type": "dir_http_proxy_pass",
                      "value": "https://127.0.0.1:8444",
                      "proxy-pass": {
                        "original-url": "https://127.0.0.1:8444",
                        "protocol": "https",
                        "addresses": [{"domain-name": "127.0.0.1", "port": 8444, "sockets": [], "resolve-err": null}],
                        "uri": ""
                      }
                    }
                  ]
                },
                {
                  "enabled": true,
                  "context-type": "location",
                  "value": "/override",
                  "params": [
                    {"enabled": true, "context-type": "directive", "value": "proxy_ssl_certificate /etc/nginx/tls/override.crt"},
                    {
                      "enabled": true,
                      "context-type": "dir_http_proxy_pass",
                      "value": "https://127.0.0.1:8445",
                      "proxy-pass": {
                        "original-url": "https://127.0.0.1:8445",
                        "protocol": "https",
                        "addresses": [{"domain-name": "127.0.0.1", "port": 8445, "sockets": [], "resolve-err": null}],
                        "uri": ""
                      }
                    }
                  ]
                }
              ]
            },
            {
              "enabled": true,
              "context-type": "server",
              "params": [
                {"enabled": true, "context-type": "directive", "value": "listen 9000 ssl"},
                {"enabled": true, "context-type": "directive", "value": "server_name fallback-https.example.test"},
                {
                  "enabled": true,
                  "context-type": "location",
                  "value": "/fallback",
                  "params": [
                    {
                      "enabled": true,
                      "context-type": "dir_http_proxy_pass",
                      "value": "http://127.0.0.1:9001",
                      "proxy-pass": {
                        "original-url": "http://127.0.0.1:9001",
                        "protocol": "http",
                        "addresses": [{"domain-name": "127.0.0.1", "port": 9001, "sockets": [], "resolve-err": null}],
                        "uri": ""
                      }
                    }
                  ]
                }
              ]
            },
            {
              "enabled": true,
              "context-type": "server",
              "params": [
                {"enabled": true, "context-type": "directive", "value": "listen 8080"},
                {"enabled": true, "context-type": "directive", "value": "server_name plain-http.example.test"},
                {"enabled": true, "context-type": "directive", "value": "ssl_certificate /etc/nginx/tls/unused.crt"},
                {"enabled": true, "context-type": "directive", "value": "ssl_certificate_key /etc/nginx/tls/unused.key"},
                {
                  "enabled": true,
                  "context-type": "location",
                  "value": "/plain",
                  "params": [
                    {
                      "enabled": true,
                      "context-type": "dir_http_proxy_pass",
                      "value": "http://127.0.0.1:8083",
                      "proxy-pass": {
                        "original-url": "http://127.0.0.1:8083",
                        "protocol": "http",
                        "addresses": [{"domain-name": "127.0.0.1", "port": 8083, "sockets": [], "resolve-err": null}],
                        "uri": ""
                      }
                    }
                  ]
                }
              ]
            }
          ]
        },
        {
          "enabled": true,
          "context-type": "stream",
          "params": [
            {"enabled": true, "context-type": "directive", "value": "proxy_ssl_certificate /etc/nginx/tls/stream.crt"},
            {"enabled": true, "context-type": "directive", "value": "proxy_ssl_certificate_key /etc/nginx/tls/stream.key"},
            {
              "enabled": true,
              "context-type": "server",
              "params": [
                {"enabled": true, "context-type": "directive", "value": "listen 2222"},
                {
                  "enabled": true,
                  "context-type": "dir_stream_proxy_pass",
                  "value": "tcp.example.test:22",
                  "proxy-pass": {"original-address": "tcp.example.test:22", "addresses": []}
                }
              ]
            },
            {
              "enabled": true,
              "context-type": "server",
              "params": [
                {"enabled": true, "context-type": "directive", "value": "listen 2223"},
                {"enabled": true, "context-type": "directive", "value": "ssl_certificate /etc/nginx/tls/stream-server.crt"},
                {"enabled": true, "context-type": "directive", "value": "ssl_certificate_key /etc/nginx/tls/stream-server.key"},
                {"enabled": true, "context-type": "directive", "value": "proxy_ssl_certificate /etc/nginx/tls/stream-server-client.crt"},
                {"enabled": true, "context-type": "directive", "value": "proxy_ssl_certificate_key /etc/nginx/tls/stream-server-client.key"},
                {
                  "enabled": true,
                  "context-type": "dir_stream_proxy_pass",
                  "value": "tcp2.example.test:22",
                  "proxy-pass": {"original-address": "tcp2.example.test:22", "addresses": []}
                }
              ]
            }
          ]
        }
      ]
    }
  }
}`

// tlsTestServiceClient serves the TLS fixture through the bifrost client
// factory of the store.
type tlsTestServiceClient struct {
	config service.WebServerConfigService
}

func (c tlsTestServiceClient) WebServerConfig() service.WebServerConfigService { return c.config }

func (c tlsTestServiceClient) WebServerStatistics() service.WebServerStatisticsService {
	panic("not implemented")
}

func (c tlsTestServiceClient) WebServerStatus() service.WebServerStatusService {
	panic("not implemented")
}

func (c tlsTestServiceClient) WebServerLogWatcher() service.WebServerLogWatcherService {
	panic("not implemented")
}

func (c tlsTestServiceClient) WebServerBinCMD() service.WebServerBinCMDService {
	panic("not implemented")
}

// tlsTestConfigService hands the TLS fixture configuration to the store and
// runs the connectivity check of bifrost on it.
type tlsTestConfigService struct {
	config configuration.NginxConfig
}

func (s *tlsTestConfigService) GetServerNames() ([]string, error) {
	return []string{"web-a"}, nil
}

func (s *tlsTestConfigService) Get(string) (configuration.NginxConfig, utilsV3.ConfigFingerprinter, error) {
	return s.config, utilsV3.NewConfigFingerprinter(s.config.Dump()), nil
}

func (s *tlsTestConfigService) ConnectivityCheckOfProxiedServers(
	_ string, proxyPass local.ProxyPass, _ utilsV3.ConfigFingerprints,
) (local.ProxyPass, error) {
	ctxPos, err := local.PosBasedOnConfig(proxyPass)
	if err != nil {
		return nil, err
	}
	config, err := s.config.Main().GetConfig(ctxPos.ConfigPath)
	if err != nil {
		return nil, err
	}
	target := config.Child(int(ctxPos.PosIndex[0]))
	for _, index := range ctxPos.PosIndex[1:] {
		target = target.Child(int(index))
	}
	if err := target.Error(); err != nil {
		return nil, err
	}
	pass, ok := target.(local.ProxyPass)
	if !ok {
		return nil, errors.Errorf("the context at %v is not a proxy_pass context", ctxPos.PosIndex)
	}
	pass = pass.ConnectivityCheck()
	return pass, pass.Error()
}

func (s *tlsTestConfigService) Update(string, configuration.NginxConfig, utilsV3.ConfigFingerprints) error {
	return nil
}

// newTLSTestStore builds a statistics store over the TLS fixture.
func newTLSTestStore(t *testing.T) *webServerStatisticsStore {
	t.Helper()
	global.GVA_LOG = zap.NewNop()
	config, err := configuration.NewNginxConfigFromJsonBytes([]byte(tlsFixtureConfigJSON))
	if err != nil {
		t.Fatalf("failed to load the TLS fixture: %v", err)
	}
	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)
	manager := bifrosts.NewMockManager(ctrl)
	manager.EXPECT().GetBifrostClient(gomock.Any()).AnyTimes().Return(
		&bifrostclinetv1.Client{Factory: tlsTestServiceClient{config: &tlsTestConfigService{config: config}}},
		nil,
	)
	return &webServerStatisticsStore{bm: manager}
}

type proxyServiceRowKey struct {
	serverName  string
	serverPort  int
	location    string
	ifCondition string
}

func proxyServiceRowKeys(infos []v1.ProxyServiceInfo) map[proxyServiceRowKey]v1.ProxyServiceInfo {
	rows := make(map[proxyServiceRowKey]v1.ProxyServiceInfo, len(infos))
	for _, info := range infos {
		key := proxyServiceRowKey{
			serverName:  info.ServerName,
			serverPort:  info.ServerPort,
			location:    info.Location,
			ifCondition: info.IfCondition,
		}
		if info.ServerName != "" {
			// The port statistician reads only plain listen <port> directives,
			// so a listen carrying the ssl flag reports no port; the rows of a
			// named server are addressed by name and location here.
			key.serverPort = 0
		}
		rows[key] = info
	}
	return rows
}

func Test_webServerStatisticsStore_GetProxyServiceInfo_TLS(t *testing.T) {
	store := newTLSTestStore(t)
	infos, err := store.GetProxyServiceInfo(context.Background(), v1.WebServerOptions{
		GroupID: 1, HostID: 2, ServerName: "web-a",
	})
	if err != nil {
		t.Fatalf("GetProxyServiceInfo() error = %v", err)
	}
	rows := proxyServiceRowKeys(infos)

	serverCerts := []string{"/etc/nginx/tls/server.crt", "/etc/nginx/tls/server-ec.crt"}
	serverKeys := []string{"/etc/nginx/tls/server.key", "/etc/nginx/tls/server-ec.key"}
	legacyProxyTLS := &v1.ProxyTLSClientConfig{
		Enabled:        true,
		Certificate:    []string{"/etc/nginx/tls/inherited.crt"},
		CertificateKey: []string{"/etc/nginx/tls/inherited.key"},
	}
	legacyServerTLS := &v1.ServerTLSConfig{
		Enabled:        true,
		Certificate:    []string{"/etc/nginx/tls/legacy.crt"},
		CertificateKey: []string{"/etc/nginx/tls/legacy.key"},
	}

	tests := []struct {
		name       string
		key        proxyServiceRowKey
		wantProxy  *v1.ProxyTLSClientConfig
		wantServer *v1.ServerTLSConfig
	}{
		{
			name:       "https server keeps only the certificate and key paths",
			key:        proxyServiceRowKey{serverName: "https.example.test", location: "/api"},
			wantProxy:  &v1.ProxyTLSClientConfig{},
			wantServer: &v1.ServerTLSConfig{Enabled: true, Certificate: serverCerts, CertificateKey: serverKeys},
		},
		{
			name: "location client certificates are reported without their quotes",
			key:  proxyServiceRowKey{serverName: "https.example.test", location: "/mtls"},
			wantProxy: &v1.ProxyTLSClientConfig{
				Enabled:        true,
				Certificate:    []string{"/etc/nginx/tls/client.crt"},
				CertificateKey: []string{"/etc/nginx/tls/client.key"},
			},
			wantServer: &v1.ServerTLSConfig{Enabled: true, Certificate: serverCerts, CertificateKey: serverKeys},
		},
		{
			name: "if branch declares its own client certificates",
			key: proxyServiceRowKey{
				serverName: "https.example.test",
				location:   "/if-branch", ifCondition: "($arg_token)",
			},
			wantProxy: &v1.ProxyTLSClientConfig{
				Enabled:        true,
				Certificate:    []string{"/etc/nginx/tls/if.crt"},
				CertificateKey: []string{"/etc/nginx/tls/if.key"},
			},
			wantServer: &v1.ServerTLSConfig{Enabled: true, Certificate: serverCerts, CertificateKey: serverKeys},
		},
		{
			name:       "ssl on marks the server as https and client certificates are inherited",
			key:        proxyServiceRowKey{serverName: "legacy-https.example.test", location: "/inherit"},
			wantProxy:  legacyProxyTLS,
			wantServer: legacyServerTLS,
		},
		{
			name:       "location declaring a client certificate overrides the inherited one",
			key:        proxyServiceRowKey{serverName: "legacy-https.example.test", location: "/override"},
			wantProxy:  &v1.ProxyTLSClientConfig{Enabled: true, Certificate: []string{"/etc/nginx/tls/override.crt"}},
			wantServer: legacyServerTLS,
		},
		{
			name:      "server without certificates falls back to the http context",
			key:       proxyServiceRowKey{serverName: "fallback-https.example.test", location: "/fallback"},
			wantProxy: &v1.ProxyTLSClientConfig{},
			wantServer: &v1.ServerTLSConfig{
				Enabled:        true,
				Certificate:    []string{"/etc/nginx/tls/http-fallback.crt"},
				CertificateKey: []string{"/etc/nginx/tls/http-fallback.key"},
			},
		},
		{
			name:       "server not serving https reports empty summaries despite leftover certificates",
			key:        proxyServiceRowKey{serverName: "plain-http.example.test", location: "/plain"},
			wantProxy:  &v1.ProxyTLSClientConfig{},
			wantServer: &v1.ServerTLSConfig{},
		},
		{
			name: "stream server never reports server tls and inherits client certificates from stream",
			key:  proxyServiceRowKey{serverPort: 2222},
			wantProxy: &v1.ProxyTLSClientConfig{
				Enabled:        true,
				Certificate:    []string{"/etc/nginx/tls/stream.crt"},
				CertificateKey: []string{"/etc/nginx/tls/stream.key"},
			},
			wantServer: &v1.ServerTLSConfig{},
		},
		{
			name: "stream server client certificates override the stream ones and keep server tls empty",
			key:  proxyServiceRowKey{serverPort: 2223},
			wantProxy: &v1.ProxyTLSClientConfig{
				Enabled:        true,
				Certificate:    []string{"/etc/nginx/tls/stream-server-client.crt"},
				CertificateKey: []string{"/etc/nginx/tls/stream-server-client.key"},
			},
			wantServer: &v1.ServerTLSConfig{},
		},
	}

	if len(rows) != len(tests) {
		t.Errorf("GetProxyServiceInfo() returned %d rows, want %d", len(rows), len(tests))
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, ok := rows[tt.key]
			if !ok {
				t.Fatalf("no proxy service row for %+v", tt.key)
			}
			assertProxyTLSClientConfig(t, info.ProxyTLSClient, tt.wantProxy)
			assertServerTLSConfig(t, info.ServerTLS, tt.wantServer)
			assertProxyServiceInfoJSONKeys(t, info)
		})
	}
}

func Test_webServerStatisticsStore_ConnectivityCheckOfProxyService_TLS(t *testing.T) {
	store := newTLSTestStore(t)
	opts := v1.WebServerOptions{GroupID: 1, HostID: 2, ServerName: "web-a"}
	infos, err := store.GetProxyServiceInfo(context.Background(), opts)
	if err != nil {
		t.Fatalf("GetProxyServiceInfo() error = %v", err)
	}
	row, ok := proxyServiceRowKeys(infos)[proxyServiceRowKey{
		serverName: "https.example.test", location: "/mtls",
	}]
	if !ok {
		t.Fatal("the https /mtls proxy service is missing from the fixture")
	}

	info, err := store.ConnectivityCheckOfProxyService(context.Background(), opts, row.ContextPos)
	if err != nil {
		t.Fatalf("ConnectivityCheckOfProxyService() error = %v", err)
	}
	assertProxyTLSClientConfig(t, info.ProxyTLSClient, &v1.ProxyTLSClientConfig{
		Enabled:        true,
		Certificate:    []string{"/etc/nginx/tls/client.crt"},
		CertificateKey: []string{"/etc/nginx/tls/client.key"},
	})
	assertServerTLSConfig(t, info.ServerTLS, &v1.ServerTLSConfig{
		Enabled:        true,
		Certificate:    []string{"/etc/nginx/tls/server.crt", "/etc/nginx/tls/server-ec.crt"},
		CertificateKey: []string{"/etc/nginx/tls/server.key", "/etc/nginx/tls/server-ec.key"},
	})
}

func assertProxyTLSClientConfig(t *testing.T, got, want *v1.ProxyTLSClientConfig) {
	t.Helper()
	if got == nil {
		t.Fatalf("proxy-tls-client = nil, want %+v", want)
	}
	if got.Enabled != want.Enabled ||
		!slices.Equal(got.Certificate, want.Certificate) ||
		!slices.Equal(got.CertificateKey, want.CertificateKey) {
		t.Errorf("proxy-tls-client = %+v, want %+v", *got, *want)
	}
}

func assertServerTLSConfig(t *testing.T, got, want *v1.ServerTLSConfig) {
	t.Helper()
	if got == nil {
		t.Fatalf("server-tls = nil, want %+v", want)
	}
	if got.Enabled != want.Enabled ||
		!slices.Equal(got.Certificate, want.Certificate) ||
		!slices.Equal(got.CertificateKey, want.CertificateKey) {
		t.Errorf("server-tls = %+v, want %+v", *got, *want)
	}
}
