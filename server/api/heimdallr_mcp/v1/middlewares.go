package v1

// The names of the middlewares of the Heimdallr MCP service.
//
// A name is the contract between the middleware layer that publishes the
// middleware, the run options that enable it by name and the assembly that
// looks it up, so it lives with the rest of the contract: a rename is a
// compile error in every layer instead of a silently missing middleware.
const (
	// MiddlewareLogging is the name of the method log middleware.
	MiddlewareLogging = "logging"
)
