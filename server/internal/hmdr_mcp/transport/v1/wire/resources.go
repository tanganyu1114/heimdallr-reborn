package wire

// The addresses the inventory is published under.
const (
	AgentsResourceURI     = "heimdallr://agents"
	GroupsResourceURI     = "heimdallr://groups"
	HostsResourceURI      = "heimdallr://hosts"
	WebServersResourceURI = "heimdallr://web-servers"
)

// ResourcePageSize is the page size of the resources that read a list.
//
// A resource takes no argument, so it cannot page: it reads a page large
// enough for the inventory of a normal fleet and reports the total count, so a
// client can tell when it needs the list tool for the rest.
const ResourcePageSize = 100
