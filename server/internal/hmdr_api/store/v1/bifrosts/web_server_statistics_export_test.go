package bifrosts

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	v1 "github.com/tanganyu1114/heimdallr-reborn/server/api/heimdallr_api/v1"

	bifrostv1 "github.com/ClessLi/bifrost/api/bifrost/v1"
	"github.com/ClessLi/bifrost/pkg/resolv/V3/nginx/configuration/context/local"
	"github.com/xuri/excelize/v2"
)

// wantProxyServiceExcelHeaders pins the exported header of the twelve columns:
// the eight base columns first, then the four TLS summary path columns.
var wantProxyServiceExcelHeaders = []string{
	"反向代理服务描述",
	"反向代理服务名称",
	"反向代理服务侦听端口",
	"反向代理路由路径",
	"特殊判断条件",
	"被反向代理原始 URL",
	"被反向代理协议",
	"被反向代理地址集",
	"反向代理mTLS客户端证书",
	"反向代理mTLS客户端私钥",
	"服务端HTTPS证书",
	"服务端HTTPS私钥",
}

const proxyServiceExcelSheet = "代理服务信息"

func openProxyServiceWorkbook(t *testing.T, data []byte) *excelize.File {
	t.Helper()
	workbook, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("failed to open the rendered workbook: %v", err)
	}
	t.Cleanup(func() { _ = workbook.Close() })
	return workbook
}

func Test_RenderProxyServiceInfoExcel_RendersDynamicColumnsWithTLSSummaries(t *testing.T) {
	if !slices.Equal(proxyServiceExcelHeaders, wantProxyServiceExcelHeaders) {
		t.Fatalf("proxyServiceExcelHeaders = %v, want %v", proxyServiceExcelHeaders, wantProxyServiceExcelHeaders)
	}

	proxies := []v1.ProxyServiceInfo{
		{
			ProxyServiceComment: "server\t|\tlocation",
			ServerName:          "https.example.test",
			ServerPort:          443,
			Location:            "/mtls",
			IfCondition:         "($arg_token)",
			ProxyOriginalURL:    "https://backend.internal:8443",
			ProxyURI:            "/v1",
			ProxyProtocol:       "HTTPS",
			ProxyAddress: []local.ProxiedAddress{{
				DomainName: "backend.internal", Port: 8443,
				Sockets: []*local.Socket{{
					IPv4: "10.0.0.1", Port: 8443,
					TCPConnectivity: bifrostv1.NetReachable, UDPConnectivity: bifrostv1.NetUnknown,
				}},
			}},
			ProxyTLSClient: &v1.ProxyTLSClientConfig{
				Enabled:        true,
				Certificate:    []string{"/etc/nginx/tls/client.crt", "/etc/nginx/tls/client-ec.crt"},
				CertificateKey: []string{"/etc/nginx/tls/client.key"},
			},
			ServerTLS: &v1.ServerTLSConfig{
				Enabled:        true,
				Certificate:    []string{"/etc/nginx/tls/server.crt", "/etc/nginx/tls/server-ec.crt"},
				CertificateKey: []string{"/etc/nginx/tls/server.key", "/etc/nginx/tls/server-ec.key"},
			},
		},
		{
			ServerName:       "plain.example.test",
			ServerPort:       80,
			Location:         "/plain",
			ProxyOriginalURL: "http://backend.internal",
			ProxyProtocol:    "HTTP",
			ProxyAddress: []local.ProxiedAddress{{
				DomainName: "backend.internal", Port: 80,
				Sockets: []*local.Socket{},
			}},
			ProxyTLSClient: &v1.ProxyTLSClientConfig{},
			ServerTLS:      &v1.ServerTLSConfig{},
		},
	}

	data, err := RenderProxyServiceInfoExcel(proxies)
	if err != nil {
		t.Fatalf("RenderProxyServiceInfoExcel() error = %v", err)
	}
	workbook := openProxyServiceWorkbook(t, data)

	rows, err := workbook.GetRows(proxyServiceExcelSheet)
	if err != nil {
		t.Fatalf("GetRows() error = %v", err)
	}
	if len(rows) != len(proxies)+1 {
		t.Fatalf("the workbook carries %d rows, want %d", len(rows), len(proxies)+1)
	}
	if !slices.Equal(rows[0], wantProxyServiceExcelHeaders) {
		t.Fatalf("the header row = %v, want %v", rows[0], wantProxyServiceExcelHeaders)
	}

	wantRows := [][]string{
		{
			"server\t|\tlocation",
			"https.example.test",
			"443",
			"/mtls",
			"($arg_token)",
			"https://backend.internal:8443",
			"HTTPS",
			"backend.internal:8443(10.0.0.1:8443)",
			"/etc/nginx/tls/client.crt\n/etc/nginx/tls/client-ec.crt",
			"/etc/nginx/tls/client.key",
			"/etc/nginx/tls/server.crt\n/etc/nginx/tls/server-ec.crt",
			"/etc/nginx/tls/server.key\n/etc/nginx/tls/server-ec.key",
		},
		{
			"",
			"plain.example.test",
			"80",
			"/plain",
			"",
			"http://backend.internal",
			"HTTP",
			"backend.internal:80()",
			"-",
			"-",
			"-",
			"-",
		},
	}
	for rowIdx, want := range wantRows {
		got := rows[rowIdx+1]
		if len(got) != len(want) {
			t.Fatalf("row %d carries %d columns, want %d: %v", rowIdx+2, len(got), len(want), got)
		}
		if !slices.Equal(got, want) {
			t.Errorf("row %d = %q, want %q", rowIdx+2, got, want)
		}
	}

	// Every column keeps its wrap style and a positive width within the
	// documented bounds.
	for i := range wantProxyServiceExcelHeaders {
		letter, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			t.Fatalf("ColumnNumberToName(%d) error = %v", i+1, err)
		}
		width, err := workbook.GetColWidth(proxyServiceExcelSheet, letter)
		if err != nil {
			t.Fatalf("GetColWidth(%s) error = %v", letter, err)
		}
		if width < 20 || width > 50 {
			t.Errorf("the width of column %s = %v, want within [20, 50]", letter, width)
		}

		styleID, err := workbook.GetCellStyle(proxyServiceExcelSheet, letter+"2")
		if err != nil {
			t.Fatalf("GetCellStyle(%s2) error = %v", letter, err)
		}
		style, err := workbook.GetStyle(styleID)
		if err != nil {
			t.Fatalf("GetStyle(%d) error = %v", styleID, err)
		}
		if style.Alignment == nil || !style.Alignment.WrapText {
			t.Errorf("the cell %s2 does not wrap its text: %+v", letter, style.Alignment)
		}
	}

	// The short base columns are widened to the documented minimum, while the
	// TLS columns grow with their longest path.
	widths := make(map[string]float64, len(wantProxyServiceExcelHeaders))
	for i := range wantProxyServiceExcelHeaders {
		letter, _ := excelize.ColumnNumberToName(i + 1)
		width, err := workbook.GetColWidth(proxyServiceExcelSheet, letter)
		if err != nil {
			t.Fatalf("GetColWidth(%s) error = %v", letter, err)
		}
		widths[letter] = width
	}
	if widths["A"] != 20 {
		t.Errorf("the width of the short column A = %v, want the minimum 20", widths["A"])
	}
	if widths["I"] <= 20 {
		t.Errorf("the width of the TLS column I = %v, want it to grow with the path", widths["I"])
	}
}

func Test_RenderProxyServiceInfoExcel_ClampsColumnWidths(t *testing.T) {
	longComment := strings.Repeat("x", 100)
	proxies := []v1.ProxyServiceInfo{
		{
			ProxyServiceComment: longComment,
			ServerName:          "web-a",
			ServerPort:          80,
			ProxyProtocol:       "HTTP",
			ProxyTLSClient:      &v1.ProxyTLSClientConfig{},
			ServerTLS:           &v1.ServerTLSConfig{},
		},
	}

	data, err := RenderProxyServiceInfoExcel(proxies)
	if err != nil {
		t.Fatalf("RenderProxyServiceInfoExcel() error = %v", err)
	}
	workbook := openProxyServiceWorkbook(t, data)

	longWidth, err := workbook.GetColWidth(proxyServiceExcelSheet, "A")
	if err != nil {
		t.Fatalf("GetColWidth(A) error = %v", err)
	}
	if longWidth != 50 {
		t.Errorf("the width of the long column A = %v, want the maximum 50", longWidth)
	}
	shortWidth, err := workbook.GetColWidth(proxyServiceExcelSheet, "D")
	if err != nil {
		t.Fatalf("GetColWidth(D) error = %v", err)
	}
	if shortWidth != 20 {
		t.Errorf("the width of the short column D = %v, want the minimum 20", shortWidth)
	}
}

func Test_webServerStatisticsStore_ExportProxyServiceInfoToExcel_RendersTLSColumns(t *testing.T) {
	store := newTLSTestStore(t)
	opts := v1.WebServerOptions{GroupID: 1, HostID: 2, ServerName: "web-a"}

	infos, err := store.GetProxyServiceInfo(context.Background(), opts)
	if err != nil {
		t.Fatalf("GetProxyServiceInfo() error = %v", err)
	}
	data, err := store.ExportProxyServiceInfoToExcel(context.Background(), opts)
	if err != nil {
		t.Fatalf("ExportProxyServiceInfoToExcel() error = %v", err)
	}
	workbook := openProxyServiceWorkbook(t, data)
	rows, err := workbook.GetRows(proxyServiceExcelSheet)
	if err != nil {
		t.Fatalf("GetRows() error = %v", err)
	}
	if len(rows) != len(infos)+1 {
		t.Fatalf("the workbook carries %d rows, want %d proxied services plus the header", len(rows), len(infos))
	}
	if !slices.Equal(rows[0], wantProxyServiceExcelHeaders) {
		t.Fatalf("the header row = %v, want %v", rows[0], wantProxyServiceExcelHeaders)
	}

	findRow := func(serverName, location string) []string {
		t.Helper()
		for _, row := range rows[1:] {
			if len(row) != len(wantProxyServiceExcelHeaders) {
				t.Fatalf("the row %v carries %d columns, want %d", row, len(row), len(wantProxyServiceExcelHeaders))
			}
			if row[1] == serverName && row[3] == location {
				return row
			}
		}
		t.Fatalf("the workbook misses the row %s %s", serverName, location)
		return nil
	}

	serverCerts := "/etc/nginx/tls/server.crt\n/etc/nginx/tls/server-ec.crt"
	serverKeys := "/etc/nginx/tls/server.key\n/etc/nginx/tls/server-ec.key"

	apiRow := findRow("https.example.test", "/api")
	if apiRow[8] != "-" || apiRow[9] != "-" {
		t.Errorf("the /api row client TLS columns = (%q, %q), want (\"-\", \"-\")", apiRow[8], apiRow[9])
	}
	if apiRow[10] != serverCerts || apiRow[11] != serverKeys {
		t.Errorf("the /api row server TLS columns = (%q, %q), want (%q, %q)", apiRow[10], apiRow[11], serverCerts, serverKeys)
	}

	mtlsRow := findRow("https.example.test", "/mtls")
	if mtlsRow[8] != "/etc/nginx/tls/client.crt" || mtlsRow[9] != "/etc/nginx/tls/client.key" {
		t.Errorf("the /mtls row client TLS columns = (%q, %q), want the client certificate paths", mtlsRow[8], mtlsRow[9])
	}

	plainRow := findRow("plain-http.example.test", "/plain")
	for i, header := range wantProxyServiceExcelHeaders[8:] {
		if plainRow[8+i] != "-" {
			t.Errorf("the plain HTTP row column %q = %q, want \"-\"", header, plainRow[8+i])
		}
	}
}
