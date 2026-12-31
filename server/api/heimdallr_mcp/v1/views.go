package v1

import "time"

// The views the tools publish.
//
// A view is a projection of a backend record, not the record itself. The
// record follows the HTTP contract of the backend and carries whatever the
// database stores, including the agent token of a host and the bookkeeping
// columns of the table; a view carries only what the caller has business
// reading, under a name the contract controls.
//
// The projections are built in the service layer (see service/v1/views.go), so
// a change of the backend record reaches the caller only when the view is
// changed on purpose. The transport converts a view into the wire type of the
// tool, which declares the JSON shape a client sees.

// GroupView is one group of the inventory.
//
// The field names mirror the inventory record, including the capitalization of
// the columns it inherits: they are part of the published schema, so changing
// them changes the contract.
type GroupView struct {
	ID          uint      `json:"ID"`
	CreatedAt   time.Time `json:"CreatedAt"`
	UpdatedAt   time.Time `json:"UpdatedAt"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Sequence    uint      `json:"sequence"`
}

// GroupInfoView is one group of the fleet, with its hosts.
type GroupInfoView struct {
	Name  string         `json:"name"`
	Hosts []HostInfoView `json:"hosts"`
}

// HostInfoView is one host of the fleet with the facts its agent reported.
type HostInfoView struct {
	Name        string        `json:"name"`
	IPAddr      string        `json:"ipaddr"`
	Description string        `json:"descrip"`
	Status      bool          `json:"status"`
	Agent       AgentInfoView `json:"agent"`
}

// AgentInfoView is the last report of one agent.
type AgentInfoView struct {
	OS             string                `json:"system"`
	Time           string                `json:"time"`
	CPU            string                `json:"cpu"`
	Mem            string                `json:"mem"`
	Disk           string                `json:"disk"`
	WebServers     []WebServerStatusView `json:"status_list"`
	BifrostVersion string                `json:"bifrost_version"`
}

// WebServerStatusView is the state of one web server of a host.
type WebServerStatusView struct {
	Name    string `json:"name"`
	Status  int    `json:"status"`
	Version string `json:"version"`
}

// GroupMetaView is one group of the tree the targeted tools point at.
type GroupMetaView struct {
	Label    string         `json:"label"`
	Value    uint           `json:"value"`
	Children []HostMetaView `json:"children"`
}

// HostMetaView is one host of the tree the targeted tools point at.
type HostMetaView struct {
	Label    string              `json:"label"`
	Value    uint                `json:"value"`
	Children []WebServerMetaView `json:"children"`
}

// WebServerMetaView is one web server of the tree the targeted tools point at.
type WebServerMetaView struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// ContextPositionView points at one context of one configuration file.
type ContextPositionView struct {
	Config         string `json:"config"`
	ContextPosPath []int  `json:"context-pos-path"`
}

// ProxyServiceInfoView is one proxied service of a web server.
type ProxyServiceInfoView struct {
	ServerName          string               `json:"server-name"`
	ServerPort          int                  `json:"server-port"`
	Location            string               `json:"location"`
	IfCondition         string               `json:"if-condition"`
	ProxyOriginalURL    string               `json:"proxy-original-url"`
	ProxyURI            string               `json:"proxy-uri"`
	ProxyProtocol       string               `json:"proxy-protocol"`
	ProxyAddress        []ProxiedAddressView `json:"proxy-address"`
	ProxyServiceComment string               `json:"proxy-service-comment"`
	ContextPos          ContextPositionView  `json:"context-pos"`
	ProxyTLSClient      *ProxyTLSClientView  `json:"proxy-tls-client,omitempty"`
	ServerTLS           *ServerTLSView       `json:"server-tls,omitempty"`
}

// ProxyTLSClientView is the summary of the client side mutual TLS of one
// proxied service: only whether it is enabled and the certificate and key file
// paths, every other proxy_ssl_* directive is ignored.
type ProxyTLSClientView struct {
	Enabled        bool     `json:"enabled"`
	Certificate    []string `json:"certificate,omitempty"`
	CertificateKey []string `json:"certificate-key,omitempty"`
}

// ServerTLSView is the summary of the HTTPS configuration of one server: only
// whether HTTPS is enabled and the certificate and key file paths, every other
// ssl_* directive is ignored.
type ServerTLSView struct {
	Enabled        bool     `json:"enabled"`
	Certificate    []string `json:"certificate,omitempty"`
	CertificateKey []string `json:"certificate-key,omitempty"`
}

// ProxiedAddressView is one address a proxy_pass resolves to.
type ProxiedAddressView struct {
	DomainName string            `json:"domain-name"`
	Port       uint16            `json:"port"`
	Sockets    []SocketView      `json:"sockets"`
	ResolveErr *ResolveErrorView `json:"resolve-err"`
}

// SocketView is one socket a proxy address resolved to, with the connectivity
// state the probe observed.
type SocketView struct {
	IPv4            string `json:"ipv4"`
	Port            uint16 `json:"port"`
	TCPConnectivity int    `json:"tcp-connectivity"`
	UDPConnectivity int    `json:"udp-connectivity"`
}

// ResolveErrorView is the reason an address could not be resolved.
type ResolveErrorView struct {
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
	Code    int    `json:"code,omitempty"`
}
