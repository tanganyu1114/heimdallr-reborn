package wire

import "time"

// HostView is one host as the tools expose it.
//
// It is a projection of the inventory record, not the record itself: the
// record carries the agent token of the host, which must never leave the
// process through a tool answer. The output schema of the host tools is
// derived from this type, so the secret cannot leak through the schema either.
type HostView struct {
	ID          uint      `json:"id" jsonschema:"the identifier of the host\n\n中文：主机标识符"`
	CreatedAt   time.Time `json:"created-at" jsonschema:"the moment the host was registered\n\n中文：主机注册时间"`
	UpdatedAt   time.Time `json:"updated-at" jsonschema:"the moment the host was last updated\n\n中文：主机最后一次更新的时间"`
	GroupID     uint      `json:"group-id" jsonschema:"the identifier of the group the host belongs to\n\n中文：主机所属分组的标识符"`
	Name        string    `json:"name" jsonschema:"the name of the host\n\n中文：主机名称"`
	Description string    `json:"description" jsonschema:"the free text description of the host\n\n中文：主机的自由文本描述"`
	Status      bool      `json:"status" jsonschema:"whether the agent of the host is online\n\n中文：主机上的 agent 是否在线"`
	IPAddr      string    `json:"ipaddr" jsonschema:"the address the agent listens on\n\n中文：agent 监听的地址"`
	Port        string    `json:"port" jsonschema:"the port the agent listens on\n\n中文：agent 监听的端口"`
	Sequence    uint      `json:"sequence" jsonschema:"the position of the host in the inventory\n\n中文：主机在清单中的顺序位置"`
}

// HostGetRequest names one host.
type HostGetRequest struct {
	ID float64 `json:"id" jsonschema:"the identifier of the host, as host_list returns it\n\n中文：主机标识符，与 host_list 返回的值一致"`
}

// HostGetResponse is one host.
type HostGetResponse struct {
	Host HostView `json:"host" jsonschema:"the host with that identifier\n\n中文：具有该标识符的主机"`
}

// HostListRequest asks for one page of hosts.
type HostListRequest struct {
	Page     int `json:"page,omitempty" jsonschema:"the page to read, starting at 1, defaults to 1\n\n中文：要读取的页码，从 1 开始，默认为 1"`
	PageSize int `json:"page_size,omitempty" jsonschema:"the number of hosts per page, defaults to 20 and must not exceed 200\n\n中文：每页主机数量，默认为 20，且不得超过 200"`
}

// HostListResponse is one page of hosts.
type HostListResponse struct {
	TotalCount int64      `json:"total-count" jsonschema:"the number of hosts that exist, not only the ones on this page\n\n中文：主机总数，不仅限于本页返回的数量"`
	Items      []HostView `json:"items" jsonschema:"the hosts of this page\n\n中文：当前页的主机"`
}
