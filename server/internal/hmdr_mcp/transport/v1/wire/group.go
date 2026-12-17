package wire

// GroupGetRequest names one group.
type GroupGetRequest struct {
	ID float64 `json:"id" jsonschema:"the identifier of the group, as group_list returns it\n\n中文：分组标识符，与 group_list 返回的值一致"`
}

// GroupGetResponse is one group.
type GroupGetResponse struct {
	Group *GroupView `json:"group" jsonschema:"the group with that identifier\n\n中文：具有该标识符的分组"`
}

// GroupListRequest asks for one page of groups.
type GroupListRequest struct {
	Page     int `json:"page,omitempty" jsonschema:"the page to read, starting at 1, defaults to 1\n\n中文：要读取的页码，从 1 开始，默认为 1"`
	PageSize int `json:"page_size,omitempty" jsonschema:"the number of groups per page, defaults to 20 and must not exceed 200\n\n中文：每页分组数量，默认为 20，且不得超过 200"`
}

// GroupListResponse is one page of groups.
type GroupListResponse struct {
	TotalCount int64        `json:"total-count" jsonschema:"the number of groups that exist, not only the ones on this page\n\n中文：分组总数，不仅限于本页返回的数量"`
	Items      []*GroupView `json:"items" jsonschema:"the groups of this page\n\n中文：当前页的分组"`
}
