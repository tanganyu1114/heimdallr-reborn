package wire

import "time"

// HostView is one host as the tools expose it.
//
// It is a projection of the inventory record, not the record itself: the
// record carries the agent token of the host, which must never leave the
// process through a tool answer. The output schema of the host tools is
// derived from this type, so the secret cannot leak through the schema either.
type HostView struct {
	ID          uint      `json:"id" jsonschema:"the identifier of the host"`
	CreatedAt   time.Time `json:"created-at" jsonschema:"the moment the host was registered"`
	UpdatedAt   time.Time `json:"updated-at" jsonschema:"the moment the host was last updated"`
	GroupID     uint      `json:"group-id" jsonschema:"the identifier of the group the host belongs to"`
	Name        string    `json:"name" jsonschema:"the name of the host"`
	Description string    `json:"description" jsonschema:"the free text description of the host"`
	Status      bool      `json:"status" jsonschema:"whether the agent of the host is online"`
	IPAddr      string    `json:"ipaddr" jsonschema:"the address the agent listens on"`
	Port        string    `json:"port" jsonschema:"the port the agent listens on"`
	Sequence    uint      `json:"sequence" jsonschema:"the position of the host in the inventory"`
}

// HostGetRequest names one host.
type HostGetRequest struct {
	ID float64 `json:"id" jsonschema:"the identifier of the host, as host_list returns it"`
}

// HostGetResponse is one host.
type HostGetResponse struct {
	Host HostView `json:"host" jsonschema:"the host with that identifier"`
}

// HostListRequest asks for one page of hosts.
type HostListRequest struct {
	Page     int `json:"page,omitempty" jsonschema:"the page to read, starting at 1, defaults to 1"`
	PageSize int `json:"page_size,omitempty" jsonschema:"the number of hosts per page, defaults to 20 and must not exceed 200"`
}

// HostListResponse is one page of hosts.
type HostListResponse struct {
	TotalCount int64      `json:"total-count" jsonschema:"the number of hosts that exist, not only the ones on this page"`
	Items      []HostView `json:"items" jsonschema:"the hosts of this page"`
}
