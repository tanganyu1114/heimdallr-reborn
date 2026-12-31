package wire

import "time"

// The views the tools answer with.
//
// They stand on their own: a wire type is what a client sees, so it may not
// follow a backend record. The transport converts the views the service
// projects (see api/heimdallr_mcp/v1/views.go) into these shapes, and the SDK
// derives the output schema of a tool from them.
//
// The pointer fields and the slice element types are part of the published
// schema: a pointer publishes a nullable object, a value a required one. They
// are declared to keep the contract the tools had before the views existed.

// GroupView is one group of the inventory.
//
// The field names mirror the inventory record it is projected from, including
// the capitalization of the bookkeeping columns: they are part of the schema a
// client reads.
type GroupView struct {
	ID          uint      `json:"ID" jsonschema:"the identifier of the group\n\n中文：分组标识符"`
	CreatedAt   time.Time `json:"CreatedAt" jsonschema:"the moment the group was created\n\n中文：分组创建时间"`
	UpdatedAt   time.Time `json:"UpdatedAt" jsonschema:"the moment the group was last updated\n\n中文：分组最后一次更新的时间"`
	Name        string    `json:"name" jsonschema:"the name of the group\n\n中文：分组名称"`
	Description string    `json:"description" jsonschema:"the free text description of the group\n\n中文：分组的自由文本描述"`
	Sequence    uint      `json:"sequence" jsonschema:"the position of the group in the inventory\n\n中文：分组在清单中的顺序位置"`
}

// GroupInfoView is one group of the fleet, with its hosts.
type GroupInfoView struct {
	Name  string         `json:"name" jsonschema:"the name of the group\n\n中文：分组名称"`
	Hosts []HostInfoView `json:"hosts" jsonschema:"the hosts of the group with the runtime facts their agents reported\n\n中文：该分组的主机及其 agent 上报的运行信息"`
}

// HostInfoView is one host of the fleet with the facts its agent reported.
type HostInfoView struct {
	Name        string        `json:"name" jsonschema:"the name of the host\n\n中文：主机名称"`
	IPAddr      string        `json:"ipaddr" jsonschema:"the address the agent listens on\n\n中文：agent 监听的地址"`
	Description string        `json:"descrip" jsonschema:"the free text description of the host\n\n中文：主机的自由文本描述"`
	Status      bool          `json:"status" jsonschema:"whether the agent of the host is online\n\n中文：主机上的 agent 是否在线"`
	Agent       AgentInfoView `json:"agent" jsonschema:"the last report of the agent of the host\n\n中文：该主机的 agent 最近一次上报的信息"`
}

// AgentInfoView is the last report of one agent.
type AgentInfoView struct {
	OS             string                `json:"system" jsonschema:"the operating system of the host the agent runs on\n\n中文：agent 所在主机的操作系统"`
	Time           string                `json:"time" jsonschema:"the moment this report was produced\n\n中文：本次上报的时间"`
	CPU            string                `json:"cpu" jsonschema:"the cpu usage the agent reported\n\n中文：agent 上报的 CPU 使用情况"`
	Mem            string                `json:"mem" jsonschema:"the memory usage the agent reported\n\n中文：agent 上报的内存使用情况"`
	Disk           string                `json:"disk" jsonschema:"the disk usage the agent reported\n\n中文：agent 上报的磁盘使用情况"`
	WebServers     []WebServerStatusView `json:"status_list" jsonschema:"the web servers of the host and their state\n\n中文：主机上的 Web 服务器及其状态"`
	BifrostVersion string                `json:"bifrost_version" jsonschema:"the version of the agent software\n\n中文：agent 软件版本"`
}

// WebServerStatusView is the state of one web server of a host.
type WebServerStatusView struct {
	Name    string `json:"name" jsonschema:"the name of the web server\n\n中文：Web 服务器名称"`
	Status  int    `json:"status" jsonschema:"the running state of the web server\n\n中文：Web 服务器的运行状态"`
	Version string `json:"version" jsonschema:"the version of the web server\n\n中文：Web 服务器版本"`
}

// GroupMetaView is one group of the tree the targeted tools point at.
type GroupMetaView struct {
	Label    string          `json:"label" jsonschema:"the display label of the group\n\n中文：分组的显示名称"`
	Value    uint            `json:"value" jsonschema:"the identifier of the group\n\n中文：分组标识符"`
	Children []*HostMetaView `json:"children" jsonschema:"the hosts of the group\n\n中文：该分组下的主机"`
}

// HostMetaView is one host of the tree the targeted tools point at.
type HostMetaView struct {
	Label    string               `json:"label" jsonschema:"the display label of the host\n\n中文：主机的显示名称"`
	Value    uint                 `json:"value" jsonschema:"the identifier of the host\n\n中文：主机标识符"`
	Children []*WebServerMetaView `json:"children" jsonschema:"the web servers of the host\n\n中文：该主机下的 Web 服务器"`
}

// WebServerMetaView is one web server of the tree the targeted tools point at.
type WebServerMetaView struct {
	Label string `json:"label" jsonschema:"the display label of the web server\n\n中文：Web 服务器的显示名称"`
	Value string `json:"value" jsonschema:"the server name to pass to the targeted tools\n\n中文：传给定向工具的 Web 服务器 server 名称"`
}

// ContextPositionView points at one context of one configuration file.
type ContextPositionView struct {
	Config         string `json:"config" jsonschema:"the configuration file the context is in\n\n中文：上下文所在的配置文件"`
	ContextPosPath []int  `json:"context-pos-path" jsonschema:"the index path of the proxy_pass context through the levels of the file; it is non-empty and identifies the proxy_pass context, pass it as context_pos_path to web_server_statistics_connectivity_check\n\n中文：proxy_pass 上下文在文件各层级中的索引路径；不会为空，标识该 proxy_pass 上下文，可作为 context_pos_path 传给 web_server_statistics_connectivity_check"`
}

// ProxyServiceInfoView is one proxied service of a web server.
type ProxyServiceInfoView struct {
	ServerName          string               `json:"server-name" jsonschema:"the server name the proxied service belongs to\n\n中文：该反向代理服务所属的 server 名称"`
	ServerPort          int                  `json:"server-port" jsonschema:"the port the server listens on\n\n中文：server 侦听的端口"`
	Location            string               `json:"location" jsonschema:"the location route of the proxied service\n\n中文：反向代理服务的 location 路由路径"`
	IfCondition         string               `json:"if-condition" jsonschema:"the condition of the if block the proxied service is in\n\n中文：该反向代理服务所在 if 判断的条件"`
	ProxyOriginalURL    string               `json:"proxy-original-url" jsonschema:"the proxy_pass target as it is written in the configuration\n\n中文：配置中原始书写的 proxy_pass 目标"`
	ProxyURI            string               `json:"proxy-uri" jsonschema:"the proxy target of the service\n\n中文：该服务的代理目标"`
	ProxyProtocol       string               `json:"proxy-protocol" jsonschema:"the network protocol of the proxy target, for example TCP, UDP or TCP/UDP\n\n中文：代理目标的网络协议，例如 TCP、UDP 或 TCP/UDP"`
	ProxyAddress        []ProxiedAddressView `json:"proxy-address" jsonschema:"the addresses the proxy target resolves to, with their connectivity state\n\n中文：代理目标解析出的地址及其连通性状态"`
	ProxyServiceComment string               `json:"proxy-service-comment" jsonschema:"the comment describing the proxied service\n\n中文：描述该反向代理服务的注释"`
	ContextPos          ContextPositionView  `json:"context-pos" jsonschema:"the position of the proxy_pass in the configuration\n\n中文：proxy_pass 在配置中的位置"`
	ProxyTLSClient      *ProxyTLSClientView  `json:"proxy-tls-client,omitempty" jsonschema:"the summary of the client side mutual TLS of the proxied service, requesting a client certificate from the upstream\n\n中文：该反向代理服务的客户端双向 TLS 摘要，即向上游出示客户端证书的配置"`
	ServerTLS           *ServerTLSView       `json:"server-tls,omitempty" jsonschema:"the summary of the HTTPS configuration of the server the proxied service belongs to\n\n中文：该反向代理服务所属 server 的 HTTPS 配置摘要"`
}

// ProxyTLSClientView is the summary of the client side mutual TLS of one
// proxied service: only whether it is enabled and the certificate and key file
// paths, every other proxy_ssl_* directive is ignored.
type ProxyTLSClientView struct {
	Enabled        bool     `json:"enabled" jsonschema:"whether the client side mutual TLS is enabled\n\n中文：是否启用客户端双向 TLS"`
	Certificate    []string `json:"certificate,omitempty" jsonschema:"the client certificate file paths of the proxy_ssl_certificate directives, in declaration order\n\n中文：proxy_ssl_certificate 指令声明的客户端证书文件路径列表，按声明顺序排列"`
	CertificateKey []string `json:"certificate-key,omitempty" jsonschema:"the client key file paths of the proxy_ssl_certificate_key directives, in declaration order\n\n中文：proxy_ssl_certificate_key 指令声明的客户端私钥文件路径列表，按声明顺序排列"`
}

// ServerTLSView is the summary of the HTTPS configuration of one server: only
// whether HTTPS is enabled and the certificate and key file paths, every other
// ssl_* directive is ignored.
type ServerTLSView struct {
	Enabled        bool     `json:"enabled" jsonschema:"whether the server serves HTTPS\n\n中文：该 server 是否启用 HTTPS"`
	Certificate    []string `json:"certificate,omitempty" jsonschema:"the server certificate file paths of the ssl_certificate directives, in declaration order\n\n中文：ssl_certificate 指令声明的服务端证书文件路径列表，按声明顺序排列"`
	CertificateKey []string `json:"certificate-key,omitempty" jsonschema:"the server key file paths of the ssl_certificate_key directives, in declaration order\n\n中文：ssl_certificate_key 指令声明的服务端私钥文件路径列表，按声明顺序排列"`
}

// ProxiedAddressView is one address a proxy_pass resolves to.
type ProxiedAddressView struct {
	DomainName string            `json:"domain-name" jsonschema:"the domain name of the proxy address\n\n中文：代理地址的域名"`
	Port       uint16            `json:"port" jsonschema:"the port of the proxy address\n\n中文：代理地址的端口"`
	Sockets    []*SocketView     `json:"sockets" jsonschema:"the sockets the domain name resolves to\n\n中文：域名解析得到的套接字列表"`
	ResolveErr *ResolveErrorView `json:"resolve-err" jsonschema:"the reason the domain name failed to resolve, empty when the resolution succeeded\n\n中文：域名解析失败的原因，解析成功时为空"`
}

// SocketView is one socket a proxy address resolved to, with the connectivity
// state the probe observed.
type SocketView struct {
	IPv4            string `json:"ipv4" jsonschema:"the ipv4 address the domain name resolved to\n\n中文：域名解析得到的 IPv4 地址"`
	Port            uint16 `json:"port" jsonschema:"the port of the socket\n\n中文：套接字的端口"`
	TCPConnectivity int    `json:"tcp-connectivity" jsonschema:"the tcp connectivity state: 0 unknown, 1 reachable, 2 unreachable\n\n中文：TCP 连通性状态：0 表示未知，1 表示可达，2 表示不可达"`
	UDPConnectivity int    `json:"udp-connectivity" jsonschema:"the udp connectivity state: 0 unknown, 1 reachable, 2 unreachable\n\n中文：UDP 连通性状态：0 表示未知，1 表示可达，2 表示不可达"`
}

// ResolveErrorView is the reason an address could not be resolved.
type ResolveErrorView struct {
	Message string `json:"message,omitempty" jsonschema:"the message of the resolution error\n\n中文：解析错误的提示信息"`
	Error   string `json:"error,omitempty" jsonschema:"the text of the resolution error\n\n中文：解析错误的错误文本"`
	Code    int    `json:"code,omitempty" jsonschema:"the numeric code of the resolution error\n\n中文：解析错误的数字错误码"`
}
