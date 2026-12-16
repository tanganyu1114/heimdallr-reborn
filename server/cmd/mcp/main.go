// Package main runs the Heimdallr MCP service as an independent process.
//
// The process is the third entry point of the repository next to the API server
// and the gva CLI: it loads one YAML file and serves the MCP endpoint over
// Streamable HTTP. It loads neither the database nor the cache of the API
// server; every fact it answers comes from the Heimdallr API through the SDK,
// with the credential of the MCP caller.
//
// The application is assembled by hmdrmcp.NewApp, the way the gjallarhorn
// process keeps its own app.go next to its entry point: main only starts it.
package main

import (
	hmdrmcp "github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp"
)

func main() {
	hmdrmcp.NewApp("mcp").Run()
}
