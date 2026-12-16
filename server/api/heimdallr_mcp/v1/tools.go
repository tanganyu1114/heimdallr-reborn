package v1

import (
	"time"

	apiv1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"

	utilsV3 "github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/utils"
)

// The request and answer types of the MCP tools.
//
// They are the domain types the layers pass between them: the service fills
// them, the endpoint forwards them and the transport decodes into them and
// encodes out of them. They are not the wire contract: the JSON shape and the
// schema of a tool are fixed by the types of the transport/v1/wire package,
// which is what a client sees, so a change here is internal unless it also
// reaches the wire types. They live here, with the rest of the MCP contract,
// instead of the service package that fills them, so every layer can name them
// without importing another layer.

// Default pagination of the list tools.
const (
	DefaultPage     = 1
	DefaultPageSize = 20
	MaxPageSize     = 200
)

// AgentInfoGetReq is empty, the inventory tool takes no argument.
type AgentInfoGetReq struct{}

// AgentInventory is the answer of the inventory tool: every group with its
// hosts and the agent facts they reported.
type AgentInventory struct {
	Groups []GroupInfoView `json:"groups"`
}

// GroupGetReq asks for one group.
type GroupGetReq struct {
	ID float64
}

// GroupGetResp is the answer of one group.
type GroupGetResp struct {
	Group GroupView
}

// GroupListReq asks for one page of groups.
type GroupListReq struct {
	Page     int
	PageSize int
}

// GroupListResp is one page of groups.
type GroupListResp struct {
	TotalCount int64
	Items      []GroupView
}

// HostView is one host as the tools expose it.
//
// It is not the inventory record: that record carries the agent token of the
// host, which must never leave the process through a tool answer.
type HostView struct {
	ID          uint      `json:"id"`
	CreatedAt   time.Time `json:"created-at"`
	UpdatedAt   time.Time `json:"updated-at"`
	GroupID     uint      `json:"group-id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Status      bool      `json:"status"`
	IPAddr      string    `json:"ipaddr"`
	Port        string    `json:"port"`
	Sequence    uint      `json:"sequence"`
}

// HostGetReq asks for one host.
type HostGetReq struct {
	ID float64
}

// HostGetResp is the answer of one host.
type HostGetResp struct {
	Host HostView `json:"host"`
}

// HostListReq asks for one page of hosts.
type HostListReq struct {
	Page     int
	PageSize int
}

// HostListResp is one page of hosts.
type HostListResp struct {
	TotalCount int64      `json:"total-count"`
	Items      []HostView `json:"items"`
}

// GetOptionsReq asks for the group, host and web server tree.
type GetOptionsReq struct{}

// GetOptionsResp is the tree the targeted tools point at.
type GetOptionsResp struct {
	Options []GroupMetaView `json:"options"`
}

// GetConfigTextLinesReq asks for the text lines of one configuration.
type GetConfigTextLinesReq struct {
	Options apiv1.WebServerOptions
}

// TextLinesResp is the text of one configuration or of one of its contexts.
type TextLinesResp struct {
	Lines string `json:"lines"`
}

// GetContextTextLinesReq asks for the text lines of one context.
type GetContextTextLinesReq struct {
	Options apiv1.WebServerConfigTargetContextOptions
}

// GetConfigReq asks for the parsed configuration of one web server.
type GetConfigReq struct {
	Options apiv1.WebServerOptions
}

// GetConfigResp is the parsed configuration together with the fingerprints a
// write has to send back.
//
// Config carries a decoded JSON document, so it is an empty interface: the
// value the service stores is the json.RawMessage the backend answered, which
// reaches the client as a JSON document instead of an array of bytes. The wire
// type declares the same shape.
type GetConfigResp struct {
	Config       any                        `json:"config"`
	Fingerprints utilsV3.ConfigFingerprints `json:"original-fingerprints"`
}

// GetIncludedConfigsReq asks for the include paths of one context.
type GetIncludedConfigsReq struct {
	Options apiv1.WebServerConfigTargetContextOptions
}

// IncludedConfigsResp is the answer of the include lookup.
type IncludedConfigsResp struct {
	Paths []string `json:"paths"`
}

// SearchContextPositionsReq asks where a keyword appears in a configuration.
type SearchContextPositionsReq struct {
	Options apiv1.WebServerConfigContextPosSearchOptions
}

// SearchContextPositionsResp is the answer of the position search.
type SearchContextPositionsResp struct {
	Positions []ContextPositionView `json:"positions"`
}

// WriteResp is the answer of every configuration write.
type WriteResp struct {
	ServerName string `json:"server-name"`
	Operation  string `json:"operation"`
	Succeeded  bool   `json:"succeeded"`
}

// InsertWithCloneReq copies an existing context to a new position.
type InsertWithCloneReq struct {
	Options apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta]
	Confirm bool
}

// InsertWithNewReq inserts a newly described context.
type InsertWithNewReq struct {
	Options apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta]
	Confirm bool
}

// RemoveReq deletes one context.
type RemoveReq struct {
	Options apiv1.WebServerConfigTargetContextOptions
	Confirm bool
}

// UpdateConfigReq replaces the whole configuration of one web server.
type UpdateConfigReq struct {
	Options apiv1.WebServerConfigUpdateOptions
	Confirm bool
}

// ModifyContextValueReq rewrites the value of one context.
type ModifyContextValueReq struct {
	Options apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta]
	Confirm bool
}

// ModifyWithCloneReq overwrites one context with a copy of another.
type ModifyWithCloneReq struct {
	Options apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta]
	Confirm bool
}

// ChangeContextEnabledStateReq enables or disables one context.
type ChangeContextEnabledStateReq struct {
	Options apiv1.WebServerConfigContextUpdateOptions[apiv1.ConfigContextEnabledStateMeta]
	Confirm bool
}

// ModifyWithNewReq overwrites one context with a newly described one.
type ModifyWithNewReq struct {
	Options apiv1.WebServerConfigContextUpdateOptions[apiv1.NewConfigContextMeta]
	Confirm bool
}

// MoveReq relocates one context.
type MoveReq struct {
	Options apiv1.WebServerConfigContextUpdateOptions[apiv1.CloneConfigContextMeta]
	Confirm bool
}

// GetProxyServiceInfoReq asks for the proxied services of one web server.
type GetProxyServiceInfoReq struct {
	Options apiv1.WebServerOptions
}

// ProxyServiceInfoResp is the list of the proxied services of one web server.
type ProxyServiceInfoResp struct {
	Items []ProxyServiceInfoView `json:"items"`
}

// ConnectivityCheckReq asks for the connectivity of one proxied service.
type ConnectivityCheckReq struct {
	Options apiv1.ConnectivityCheckOfProxiedServersRequestOptions
}

// ConnectivityCheckResp is the probed service with its connectivity state.
type ConnectivityCheckResp struct {
	Info ProxyServiceInfoView `json:"info"`
}

// ExportProxyServiceInfoReq asks for the Excel workbook of one web server.
type ExportProxyServiceInfoReq struct {
	Options apiv1.WebServerOptions
}

// ExportProxyServiceInfoResp is the workbook, ready to be written to disk.
type ExportProxyServiceInfoResp struct {
	FileName string `json:"file-name"`
	Workbook []byte `json:"workbook,omitempty"`
}

// BinCMDExecReq runs one binary command on one web server.
type BinCMDExecReq struct {
	Options apiv1.WebServerBinCMDExecRequest
	Confirm bool
}

// BinCMDExecResp is the output of one binary command.
type BinCMDExecResp struct {
	Successful bool   `json:"successful"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
}
