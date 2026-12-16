package wire

// GetProxyServiceInfoRequest asks for the proxied services of one web server.
type GetProxyServiceInfoRequest struct {
	WebServerTarget
}

// ProxyServiceInfoResponse is the list of the proxied services of one web
// server.
type ProxyServiceInfoResponse struct {
	Items []ProxyServiceInfoView `json:"items" jsonschema:"every proxied service the configuration of the web server declares"`
}

// ConnectivityCheckRequest asks for the connectivity of one proxied service.
type ConnectivityCheckRequest struct {
	WebServerTarget
	ContextPos
}

// ConnectivityCheckResponse is the probed service with its connectivity state.
type ConnectivityCheckResponse struct {
	Info ProxyServiceInfoView `json:"info" jsonschema:"the probed service, its proxy address carries the connectivity state"`
}

// ExportProxyServiceInfoRequest asks for the Excel workbook of one web server.
type ExportProxyServiceInfoRequest struct {
	WebServerTarget
}

// ExportProxyServiceInfoResponse is the workbook, ready to be written to disk.
type ExportProxyServiceInfoResponse struct {
	FileName string `json:"file-name" jsonschema:"the name to write the workbook under"`
	Workbook string `json:"workbook" jsonschema:"the workbook encoded in standard base64"`
}
