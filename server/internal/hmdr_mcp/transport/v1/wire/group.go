package wire

// GroupGetRequest names one group.
type GroupGetRequest struct {
	ID float64 `json:"id" jsonschema:"the identifier of the group, as group_list returns it"`
}

// GroupGetResponse is one group.
type GroupGetResponse struct {
	Group *GroupView `json:"group" jsonschema:"the group with that identifier"`
}

// GroupListRequest asks for one page of groups.
type GroupListRequest struct {
	Page     int `json:"page,omitempty" jsonschema:"the page to read, starting at 1, defaults to 1"`
	PageSize int `json:"page_size,omitempty" jsonschema:"the number of groups per page, defaults to 20 and must not exceed 200"`
}

// GroupListResponse is one page of groups.
type GroupListResponse struct {
	TotalCount int64        `json:"total-count" jsonschema:"the number of groups that exist, not only the ones on this page"`
	Items      []*GroupView `json:"items" jsonschema:"the groups of this page"`
}
