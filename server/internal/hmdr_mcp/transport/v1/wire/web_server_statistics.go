package wire

// GetProxyServiceInfoRequest asks for the proxied services of one web server.
type GetProxyServiceInfoRequest struct {
	WebServerTarget
}

// ProxyServiceInfoResponse is the list of the proxied services of one web
// server.
type ProxyServiceInfoResponse struct {
	Items []ProxyServiceInfoView `json:"items" jsonschema:"every proxied service the configuration of the web server declares\n\n中文：该 Web 服务器配置中声明的全部反向代理服务"`
}

// ConnectivityCheckRequest asks for the connectivity of one proxied service.
type ConnectivityCheckRequest struct {
	WebServerTarget
	ContextPos
}

// ConnectivityCheckResponse is the probed service with its connectivity state.
type ConnectivityCheckResponse struct {
	Info ProxyServiceInfoView `json:"info" jsonschema:"the probed service, its proxy address carries the connectivity state\n\n中文：被探测的服务，其代理地址中携带连通性状态"`
}

// ExportProxyServiceInfoRequest asks for the Excel workbook of one web server.
type ExportProxyServiceInfoRequest struct {
	WebServerTarget
}

// ExportProxyServiceInfoResponse is the workbook, ready to be written to disk.
type ExportProxyServiceInfoResponse struct {
	FileName string `json:"file-name" jsonschema:"the name to write the workbook under\n\n中文：工作簿保存时使用的文件名"`
	Workbook string `json:"workbook" jsonschema:"the workbook encoded in standard base64\n\n中文：以标准 base64 编码的工作簿"`
}
