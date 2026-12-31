package v1

import (
	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/context/local"
)

type ProxyServiceInfo struct {
	ServerName          string                 `json:"server-name"`
	ServerPort          int                    `json:"server-port"`
	Location            string                 `json:"location"`
	IfCondition         string                 `json:"if-condition"`
	ProxyOriginalURL    string                 `json:"proxy-original-url"`
	ProxyURI            string                 `json:"proxy-uri"`
	ProxyProtocol       string                 `json:"proxy-protocol"`
	ProxyAddress        []local.ProxiedAddress `json:"proxy-address"`
	ProxyServiceComment string                 `json:"proxy-service-comment"`
	TmpComments         []string               `json:"-"`

	ContextPos ConfigContextPos `json:"context-pos"`

	ProxyTLSClient *ProxyTLSClientConfig `json:"proxy-tls-client,omitempty"`
	ServerTLS      *ServerTLSConfig      `json:"server-tls,omitempty"`
}

// ProxyTLSClientConfig is the summary of the client side mutual TLS of a
// reverse proxied service: only whether it is enabled and the certificate and
// key file paths are kept, every other proxy_ssl_* directive is ignored.
type ProxyTLSClientConfig struct {
	Enabled        bool     `json:"enabled"`
	Certificate    []string `json:"certificate,omitempty"`     // proxy_ssl_certificate crt/pem paths
	CertificateKey []string `json:"certificate-key,omitempty"` // proxy_ssl_certificate_key key paths
}

// ServerTLSConfig is the summary of the HTTPS configuration of a server: only
// whether HTTPS is enabled and the certificate and key file paths are kept,
// every other ssl_* directive is ignored.
type ServerTLSConfig struct {
	Enabled        bool     `json:"enabled"`
	Certificate    []string `json:"certificate,omitempty"`     // ssl_certificate crt/pem paths
	CertificateKey []string `json:"certificate-key,omitempty"` // ssl_certificate_key key paths
}
