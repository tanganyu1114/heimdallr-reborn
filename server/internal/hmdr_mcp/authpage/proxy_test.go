package authpage

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authsession"
)

// upstreamCall captures one request received by the fake API server.
type upstreamCall struct {
	method string
	path   string
	header http.Header
	body   []byte
}

// fakeUpstream is an httptest API stand-in that records every call.
type fakeUpstream struct {
	server *httptest.Server

	mu    sync.Mutex
	calls []upstreamCall
}

// newFakeUpstream starts a fake API server driven by respond.
func newFakeUpstream(t *testing.T, respond func(w http.ResponseWriter, call upstreamCall)) *fakeUpstream {
	t.Helper()
	upstream := &fakeUpstream{}
	upstream.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "cannot read body", http.StatusInternalServerError)
			return
		}
		call := upstreamCall{
			method: r.Method,
			path:   r.URL.Path,
			header: r.Header.Clone(),
			body:   body,
		}
		upstream.mu.Lock()
		upstream.calls = append(upstream.calls, call)
		upstream.mu.Unlock()
		respond(w, call)
	}))
	t.Cleanup(upstream.server.Close)
	return upstream
}

// snapshot returns a copy of the recorded calls.
func (f *fakeUpstream) snapshot() []upstreamCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	calls := make([]upstreamCall, len(f.calls))
	copy(calls, f.calls)
	return calls
}

// writeUpstreamJSON writes a canned JSON response.
func writeUpstreamJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// newPendingAuth starts a manager with one pending authorization.
func newPendingAuth(t *testing.T) (*authsession.Manager, authsession.Pending) {
	t.Helper()
	manager := authsession.NewManager(authsession.Settings{})
	pending, created := manager.BeginAuthorization("session-a", "group_get")
	if !created {
		t.Fatal("BeginAuthorization() must create a pending")
	}
	return manager, pending
}

// TestProxyForwardsWhitelistedCaptchaAndPublicKey verifies the two
// pre-login proxies hit the fixed upstream paths, forward neither browser
// cookies nor custom headers and strip every field outside the documented
// envelope.
func TestProxyForwardsWhitelistedCaptchaAndPublicKey(t *testing.T) {
	upstream := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {
		switch call.path {
		case upstreamCaptchaPath:
			writeUpstreamJSON(w, http.StatusOK, `{"code":0,"msg":"验证码获取成功: 1234","data":{"captchaId":"cap-1","picPath":"data:image/png;base64,abc","answer":"1234","secret":"drop-me"},"extra":"drop-me"}`)
		case upstreamPublicKeyPath:
			writeUpstreamJSON(w, http.StatusOK, `{"code":0,"msg":"获取成功","data":{"publicKey":"PUBLIC-KEY","challenge":"CHALLENGE","secret":"drop-me"},"extra":"drop-me"}`)
		default:
			http.NotFound(w, &http.Request{})
		}
	})
	manager, pending := newPendingAuth(t)
	handler := newTestHandler(t, manager, Config{APIBaseURL: upstream.server.URL})
	router := newTestRouter(t, handler)

	browserHeaders := map[string]string{
		"Cookie":        "session=browser-cookie",
		"Authorization": "Bearer browser-token",
		"X-Custom":      "browser-header",
	}

	t.Run("captcha", func(t *testing.T) {
		response := serve(router, http.MethodPost,
			"/mcp-auth/api/captcha?eid="+pending.EID,
			[]byte(`{"unexpected":"field"}`), browserHeaders)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
		}
		if got := response.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		body := response.Body.String()
		for _, forbidden := range []string{"drop-me", "answer", "secret", "1234", "验证码获取成功"} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("the response leaked %q: %s", forbidden, body)
			}
		}
		var payload struct {
			Code int            `json:"code"`
			Msg  string         `json:"msg"`
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if payload.Code != 0 || payload.Msg != "captcha issued" {
			t.Fatalf("unexpected envelope: %+v", payload)
		}
		if len(payload.Data) != 2 || payload.Data["captchaId"] != "cap-1" ||
			payload.Data["picPath"] != "data:image/png;base64,abc" {
			t.Fatalf("unexpected data: %+v", payload.Data)
		}

		calls := upstream.snapshot()
		if len(calls) != 1 {
			t.Fatalf("got %d upstream calls, want 1", len(calls))
		}
		call := calls[0]
		if call.method != http.MethodPost || call.path != upstreamCaptchaPath {
			t.Fatalf("upstream call = %s %s, want POST %s", call.method, call.path, upstreamCaptchaPath)
		}
		if string(call.body) != "{}" {
			t.Fatalf("upstream body = %q, want an empty JSON object", call.body)
		}
		if got := call.header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
			t.Fatalf("upstream Content-Type = %q, want application/json", got)
		}
		for _, forbidden := range []string{"Cookie", "Authorization", "X-Custom"} {
			if got := call.header.Get(forbidden); got != "" {
				t.Fatalf("the proxy forwarded the browser header %s=%q", forbidden, got)
			}
		}
	})

	t.Run("public key", func(t *testing.T) {
		response := serve(router, http.MethodPost,
			"/mcp-auth/api/public-key?eid="+pending.EID,
			[]byte(`{"captchaId":"cap-1","secret":"drop-me"}`), browserHeaders)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
		}
		if got := response.Header().Get("Cache-Control"); got != "no-store" {
			t.Fatalf("Cache-Control = %q, want no-store", got)
		}
		body := response.Body.String()
		if strings.Contains(body, "drop-me") || strings.Contains(body, "secret") {
			t.Fatalf("the response leaked an upstream field: %s", body)
		}
		var payload struct {
			Code int            `json:"code"`
			Msg  string         `json:"msg"`
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		if payload.Code != 0 || len(payload.Data) != 2 ||
			payload.Data["publicKey"] != "PUBLIC-KEY" || payload.Data["challenge"] != "CHALLENGE" {
			t.Fatalf("unexpected envelope: %+v", payload)
		}

		calls := upstream.snapshot()
		if len(calls) != 2 {
			t.Fatalf("got %d upstream calls, want 2", len(calls))
		}
		call := calls[1]
		if call.method != http.MethodPost || call.path != upstreamPublicKeyPath {
			t.Fatalf("upstream call = %s %s, want POST %s", call.method, call.path, upstreamPublicKeyPath)
		}
		var forwarded map[string]any
		if err := json.Unmarshal(call.body, &forwarded); err != nil {
			t.Fatalf("unmarshal forwarded body: %v", err)
		}
		if len(forwarded) != 1 || forwarded["captchaId"] != "cap-1" {
			t.Fatalf("forwarded body = %v, want only captchaId", forwarded)
		}
		for _, forbidden := range []string{"Cookie", "Authorization", "X-Custom"} {
			if got := call.header.Get(forbidden); got != "" {
				t.Fatalf("the proxy forwarded the browser header %s=%q", forbidden, got)
			}
		}
	})
}

// TestProxyStripsBusinessFailureData verifies a business failure of the API
// server is echoed back as code and a fixed whitelist message only, and that
// the message of the captcha endpoint cannot leak the answer.
func TestProxyStripsBusinessFailureData(t *testing.T) {
	upstream := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {
		writeUpstreamJSON(w, http.StatusOK, `{"code":7,"msg":"验证码错误: 9999","data":{"token":"leak-token","publicKey":"leak-key"}}`)
	})
	manager, pending := newPendingAuth(t)
	handler := newTestHandler(t, manager, Config{APIBaseURL: upstream.server.URL})
	router := newTestRouter(t, handler)

	response := serve(router, http.MethodPost, "/mcp-auth/api/captcha?eid="+pending.EID, []byte(`{}`), nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(payload) != 2 || payload["code"] != float64(7) || payload["msg"] != "captcha unavailable" {
		t.Fatalf("unexpected failure envelope: %v", payload)
	}
	for _, forbidden := range []string{"leak-token", "leak-key", "9999", "验证码错误"} {
		if strings.Contains(response.Body.String(), forbidden) {
			t.Fatalf("the failure envelope leaked %q: %s", forbidden, response.Body.String())
		}
	}
}

// TestProxyLoginBindsCredentialAndStripsToken verifies the login proxy binds
// the intercepted x-token to the session of the pending authorization and
// returns only userName and expiresAt to the browser.
func TestProxyLoginBindsCredentialAndStripsToken(t *testing.T) {
	const (
		issuedToken = "jwt-secret-token"
		apiKey      = "api-key-secret"
		expiresAt   = int64(1893456000000)
	)
	upstream := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {
		writeUpstreamJSON(w, http.StatusOK, `{
			"code": 0,
			"msg": "登录成功",
			"data": {
				"user": {
					"ID": 42,
					"userName": "alice",
					"nickName": "Alice",
					"apiKey": "`+apiKey+`",
					"uuid": "uuid-secret",
					"password": "password-secret"
				},
				"token": "`+issuedToken+`",
				"expiresAt": 1893456000000,
				"apiKey": "outer-`+apiKey+`"
			},
			"extra": "drop-me"
		}`)
	})
	manager, pending := newPendingAuth(t)
	handler := newTestHandler(t, manager, Config{APIBaseURL: upstream.server.URL})
	router := newTestRouter(t, handler)

	browserHeaders := map[string]string{
		"Cookie":        "session=browser-cookie",
		"Authorization": "Bearer browser-token",
		"X-Custom":      "browser-header",
	}
	response := serve(router, http.MethodPost,
		"/mcp-auth/api/login?eid="+pending.EID,
		[]byte(`{"encrypted_data":"cipher-text","extra":"drop-me"}`), browserHeaders)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	body := response.Body.String()
	for _, forbidden := range []string{
		issuedToken, apiKey, "uuid-secret", "password-secret", "drop-me",
		`"token"`, `"apiKey"`, `"uuid"`, `"password"`,
	} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("the login response leaked %q: %s", forbidden, body)
		}
	}
	var payload struct {
		Code int            `json:"code"`
		Msg  string         `json:"msg"`
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if payload.Code != 0 || payload.Msg != "登录成功" || len(payload.Data) != 2 ||
		payload.Data["userName"] != "alice" || payload.Data["expiresAt"] != float64(expiresAt) {
		t.Fatalf("unexpected login envelope: %+v", payload)
	}

	calls := upstream.snapshot()
	if len(calls) != 1 {
		t.Fatalf("got %d upstream calls, want 1", len(calls))
	}
	call := calls[0]
	if call.method != http.MethodPost || call.path != upstreamLoginPath {
		t.Fatalf("upstream call = %s %s, want POST %s", call.method, call.path, upstreamLoginPath)
	}
	var forwarded map[string]any
	if err := json.Unmarshal(call.body, &forwarded); err != nil {
		t.Fatalf("unmarshal forwarded body: %v", err)
	}
	if len(forwarded) != 1 || forwarded["encrypted_data"] != "cipher-text" {
		t.Fatalf("forwarded body = %v, want only encrypted_data", forwarded)
	}
	for _, forbidden := range []string{"Cookie", "Authorization", "X-Custom"} {
		if got := call.header.Get(forbidden); got != "" {
			t.Fatalf("the proxy forwarded the browser header %s=%q", forbidden, got)
		}
	}

	credential, ok := manager.Credential("session-a")
	if !ok {
		t.Fatal("the login proxy must bind a credential to the waiting session")
	}
	if credential.Token != issuedToken {
		t.Fatalf("bound token = %q, want the issued token", credential.Token)
	}
	if credential.UserID != 42 || credential.UserName != "alice" {
		t.Fatalf("unexpected bound identity: %+v", credential)
	}
	if !credential.APITokenExpiresAt.Equal(time.UnixMilli(expiresAt)) {
		t.Fatalf("APITokenExpiresAt = %v, want %v", credential.APITokenExpiresAt, time.UnixMilli(expiresAt))
	}
	if _, ok := manager.Pending(pending.EID); ok {
		t.Fatal("the pending authorization must be consumed by a successful login")
	}

	// The same elicitation id cannot be replayed.
	replay := serve(router, http.MethodPost,
		"/mcp-auth/api/login?eid="+pending.EID,
		[]byte(`{"encrypted_data":"second-cipher"}`), nil)
	if replay.Code != http.StatusGone {
		t.Fatalf("replayed login status = %d, want 410", replay.Code)
	}
	if len(upstream.snapshot()) != 1 {
		t.Fatal("a replayed login must not reach the upstream API")
	}
}

// TestProxyLoginBusinessFailureEchoesOnlyStatus verifies a failed login
// returns only code and msg and leaves the pending authorization usable for a
// retry.
func TestProxyLoginBusinessFailureEchoesOnlyStatus(t *testing.T) {
	upstream := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {
		writeUpstreamJSON(w, http.StatusOK, `{"code":7,"msg":"用户名不存在或者密码错误","data":{"token":"should-not-leak","user":{"ID":1,"userName":"bob"}}}`)
	})
	manager, pending := newPendingAuth(t)
	handler := newTestHandler(t, manager, Config{APIBaseURL: upstream.server.URL})
	router := newTestRouter(t, handler)

	response := serve(router, http.MethodPost,
		"/mcp-auth/api/login?eid="+pending.EID,
		[]byte(`{"encrypted_data":"cipher-text"}`), nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	body := response.Body.String()
	if strings.Contains(body, "should-not-leak") || strings.Contains(body, `"data"`) {
		t.Fatalf("the failure response leaked upstream data: %s", body)
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(payload) != 2 || payload["code"] != float64(7) || payload["msg"] != "用户名不存在或者密码错误" {
		t.Fatalf("unexpected failure envelope: %v", payload)
	}
	if _, ok := manager.Credential("session-a"); ok {
		t.Fatal("a failed login must not bind a credential")
	}
	if _, ok := manager.Pending(pending.EID); !ok {
		t.Fatal("a failed login must keep the pending authorization for a retry")
	}
}

// TestProxyUpstreamFailures verifies transport and protocol failures of the
// upstream answer surface as a minimal HTTP 502 and never bind a credential.
func TestProxyUpstreamFailures(t *testing.T) {
	tests := []struct {
		name    string
		respond func(w http.ResponseWriter, call upstreamCall)
	}{
		{
			name: "upstream answers HTTP 500",
			respond: func(w http.ResponseWriter, call upstreamCall) {
				writeUpstreamJSON(w, http.StatusInternalServerError, `{"code":0,"data":{"token":"leak"}}`)
			},
		},
		{
			name: "upstream answers malformed JSON",
			respond: func(w http.ResponseWriter, call upstreamCall) {
				writeUpstreamJSON(w, http.StatusOK, `not-json`)
			},
		},
		{
			name: "upstream answers success without a token",
			respond: func(w http.ResponseWriter, call upstreamCall) {
				writeUpstreamJSON(w, http.StatusOK, `{"code":0,"msg":"登录成功","data":{"user":{"ID":1,"userName":"alice"},"token":"  ","expiresAt":1}}`)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			upstream := newFakeUpstream(t, tc.respond)
			manager, pending := newPendingAuth(t)
			handler := newTestHandler(t, manager, Config{APIBaseURL: upstream.server.URL})
			router := newTestRouter(t, handler)

			response := serve(router, http.MethodPost,
				"/mcp-auth/api/login?eid="+pending.EID,
				[]byte(`{"encrypted_data":"cipher-text"}`), nil)
			if response.Code != http.StatusBadGateway {
				t.Fatalf("status = %d, want 502: %s", response.Code, response.Body.String())
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			body := response.Body.String()
			if strings.Contains(body, "leak") {
				t.Fatalf("the gateway error leaked upstream data: %s", body)
			}
			var payload map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
				t.Fatalf("unmarshal response: %v", err)
			}
			if payload["code"] != float64(http.StatusBadGateway) {
				t.Fatalf("unexpected gateway envelope: %v", payload)
			}
			if _, ok := manager.Credential("session-a"); ok {
				t.Fatal("an upstream failure must not bind a credential")
			}
		})
	}

	t.Run("upstream is unreachable", func(t *testing.T) {
		upstream := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {})
		serverURL := upstream.server.URL
		upstream.server.Close()

		manager, pending := newPendingAuth(t)
		handler := newTestHandler(t, manager, Config{APIBaseURL: serverURL})
		router := newTestRouter(t, handler)
		response := serve(router, http.MethodPost,
			"/mcp-auth/api/login?eid="+pending.EID,
			[]byte(`{"encrypted_data":"cipher-text"}`), nil)
		if response.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502: %s", response.Code, response.Body.String())
		}
		if _, ok := manager.Credential("session-a"); ok {
			t.Fatal("an unreachable upstream must not bind a credential")
		}
	})
}

// TestProxyRejectsInvalidAndOversizedRequests verifies the proxy routes
// refuse an unknown or expired elicitation id, a malformed JSON body and an
// oversized body before reaching the upstream API.
func TestProxyRejectsInvalidAndOversizedRequests(t *testing.T) {
	upstream := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {
		writeUpstreamJSON(w, http.StatusOK, `{"code":0,"msg":"unexpected","data":{}}`)
	})
	manager, pending := newPendingAuth(t)
	handler := newTestHandler(t, manager, Config{APIBaseURL: upstream.server.URL})
	router := newTestRouter(t, handler)

	routes := []struct {
		path string
		body []byte
	}{
		{path: "api/captcha", body: []byte(`{}`)},
		{path: "api/public-key", body: []byte(`{"captchaId":"cap-1"}`)},
		{path: "api/login", body: []byte(`{"encrypted_data":"cipher"}`)},
		{path: "api/sdk-challenge", body: []byte(`{"apiKey":"k"}`)},
		{path: "api/sdk-login", body: []byte(`{"encrypted_data":"cipher"}`)},
	}

	for _, route := range routes {
		target := "/mcp-auth/" + route.path

		t.Run("unknown eid on "+route.path, func(t *testing.T) {
			response := serve(router, http.MethodPost, target+"?eid=unknown", route.body, nil)
			if response.Code != http.StatusGone {
				t.Fatalf("status = %d, want 410", response.Code)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
		})

		t.Run("oversized body on "+route.path, func(t *testing.T) {
			oversized := make([]byte, maxRequestBodyBytes+1)
			for i := range oversized {
				oversized[i] = 'a'
			}
			response := serve(router, http.MethodPost, target+"?eid="+pending.EID, oversized, nil)
			if response.Code != http.StatusRequestEntityTooLarge {
				t.Fatalf("status = %d, want 413", response.Code)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
		})
	}
	if calls := upstream.snapshot(); len(calls) != 0 {
		t.Fatalf("got %d upstream calls, want none for rejected requests", len(calls))
	}

	t.Run("malformed JSON body", func(t *testing.T) {
		for _, body := range []string{`{"captchaId":`, `[]`, `"text"`, `null`} {
			response := serve(router, http.MethodPost,
				"/mcp-auth/api/login?eid="+pending.EID, []byte(body), nil)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("body %q: status = %d, want 400", body, response.Code)
			}
		}
	})
	if calls := upstream.snapshot(); len(calls) != 0 {
		t.Fatalf("got %d upstream calls, want none for malformed bodies", len(calls))
	}

	t.Run("expired eid", func(t *testing.T) {
		current := time.Now()
		expiring := authsession.NewManager(authsession.Settings{
			PendingTTL: time.Minute,
			Now:        func() time.Time { return current },
		})
		expiredPending, created := expiring.BeginAuthorization("session-a", "group_get")
		if !created {
			t.Fatal("BeginAuthorization() must create a pending")
		}
		expiringHandler := newTestHandler(t, expiring, Config{APIBaseURL: upstream.server.URL})
		expiringRouter := newTestRouter(t, expiringHandler)
		current = current.Add(2 * time.Minute)

		response := serve(expiringRouter, http.MethodPost,
			"/mcp-auth/api/login?eid="+expiredPending.EID,
			[]byte(`{"encrypted_data":"cipher-text"}`), nil)
		if response.Code != http.StatusGone {
			t.Fatalf("status = %d, want 410", response.Code)
		}
		if calls := upstream.snapshot(); len(calls) != 0 {
			t.Fatalf("got %d upstream calls, want none for an expired eid", len(calls))
		}
	})
}

// TestProxyDoesNotFollowUpstreamRedirects verifies the proxy never follows an
// upstream redirect, even when the injected HTTP client would, so an
// encrypted login payload can never be replayed against another location.
func TestProxyDoesNotFollowUpstreamRedirects(t *testing.T) {
	var redirectHits int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&redirectHits, 1)
		writeUpstreamJSON(w, http.StatusOK, `{"code":0,"msg":"ok","data":{"token":"redirect-leak","expiresAt":1893456000000}}`)
	}))
	t.Cleanup(target.Close)

	for _, status := range []int{http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(fmt.Sprintf("HTTP %d", status), func(t *testing.T) {
			upstream := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {
				w.Header().Set("Location", target.URL+"/steal")
				w.WriteHeader(status)
			})
			manager, pending := newPendingAuth(t)
			permissive := &http.Client{
				Timeout: 5 * time.Second,
				CheckRedirect: func(*http.Request, []*http.Request) error {
					return nil
				},
			}
			handler := newTestHandler(t, manager, Config{
				APIBaseURL: upstream.server.URL,
				HTTPClient: permissive,
			})
			router := newTestRouter(t, handler)

			response := serve(router, http.MethodPost,
				"/mcp-auth/api/login?eid="+pending.EID,
				[]byte(`{"encrypted_data":"cipher-text"}`), nil)
			if response.Code != http.StatusBadGateway {
				t.Fatalf("status = %d, want 502: %s", response.Code, response.Body.String())
			}
			if strings.Contains(response.Body.String(), "redirect-leak") {
				t.Fatalf("the gateway error leaked the redirected answer: %s", response.Body.String())
			}
			if got := atomic.LoadInt32(&redirectHits); got != 0 {
				t.Fatalf("the second hop was reached %d times, want 0", got)
			}
			if calls := upstream.snapshot(); len(calls) != 1 {
				t.Fatalf("got %d upstream calls, want 1", len(calls))
			}
			if _, ok := manager.Credential("session-a"); ok {
				t.Fatal("a redirected login must not bind a credential")
			}
		})
	}
}

// TestProxyLoginTrimsTokenAndRejectsExpiredCredential verifies the proxy
// stores only a trimmed token and refuses a credential that is already expired
// without consuming the pending authorization.
func TestProxyLoginTrimsTokenAndRejectsExpiredCredential(t *testing.T) {
	t.Run("the issued token is trimmed before it is stored", func(t *testing.T) {
		expiresAt := time.Now().Add(time.Hour).UnixMilli()
		upstream := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {
			writeUpstreamJSON(w, http.StatusOK, fmt.Sprintf(
				`{"code":0,"msg":"登录成功","data":{"user":{"ID":7,"userName":"alice"},"token":"  spaced-token  ","expiresAt":%d}}`,
				expiresAt))
		})
		manager, pending := newPendingAuth(t)
		handler := newTestHandler(t, manager, Config{APIBaseURL: upstream.server.URL})
		router := newTestRouter(t, handler)

		response := serve(router, http.MethodPost,
			"/mcp-auth/api/login?eid="+pending.EID,
			[]byte(`{"encrypted_data":"cipher-text"}`), nil)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
		}
		credential, ok := manager.Credential("session-a")
		if !ok {
			t.Fatal("the login proxy must bind a credential")
		}
		if credential.Token != "spaced-token" {
			t.Fatalf("bound token = %q, want the trimmed token", credential.Token)
		}
	})

	t.Run("an already expired credential answers bad gateway", func(t *testing.T) {
		expiresAt := time.Now().Add(-time.Minute).UnixMilli()
		upstream := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {
			writeUpstreamJSON(w, http.StatusOK, fmt.Sprintf(
				`{"code":0,"msg":"登录成功","data":{"user":{"ID":7,"userName":"alice"},"token":"expired-token","expiresAt":%d}}`,
				expiresAt))
		})
		manager, pending := newPendingAuth(t)
		handler := newTestHandler(t, manager, Config{APIBaseURL: upstream.server.URL})
		router := newTestRouter(t, handler)

		response := serve(router, http.MethodPost,
			"/mcp-auth/api/login?eid="+pending.EID,
			[]byte(`{"encrypted_data":"cipher-text"}`), nil)
		if response.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502: %s", response.Code, response.Body.String())
		}
		if strings.Contains(response.Body.String(), "expired-token") {
			t.Fatalf("the gateway error leaked the rejected token: %s", response.Body.String())
		}
		if _, ok := manager.Credential("session-a"); ok {
			t.Fatal("an expired credential must not be bound")
		}
		if _, ok := manager.Pending(pending.EID); !ok {
			t.Fatal("an expired credential must keep the pending authorization for a retry")
		}
	})
}

// TestProxySDKChallengeForwardsWhitelistedAPIKey verifies the personal API
// key challenge proxy hits /base/sdkChallenge, forwards only the API key
// identifier, drops every other browser field and strips the upstream answer
// down to the documented envelope.
func TestProxySDKChallengeForwardsWhitelistedAPIKey(t *testing.T) {
	upstream := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {
		if call.path != upstreamSDKChallengePath {
			http.NotFound(w, &http.Request{})
			return
		}
		writeUpstreamJSON(w, http.StatusOK, `{"code":0,"msg":"获取成功","data":{"publicKey":"SDK-PUBLIC-KEY","challenge":"SDK-CHALLENGE","secret":"drop-me"},"extra":"drop-me"}`)
	})
	manager, pending := newPendingAuth(t)
	handler := newTestHandler(t, manager, Config{APIBaseURL: upstream.server.URL})
	router := newTestRouter(t, handler)

	browserHeaders := map[string]string{
		"Cookie":        "session=browser-cookie",
		"Authorization": "Bearer browser-token",
		"X-Custom":      "browser-header",
	}
	response := serve(router, http.MethodPost,
		"/mcp-auth/api/sdk-challenge?eid="+pending.EID,
		[]byte(`{"apiKey":"key-id","apiSecret":"drop-me","extra":"drop-me"}`), browserHeaders)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	body := response.Body.String()
	if strings.Contains(body, "drop-me") || strings.Contains(body, "secret") {
		t.Fatalf("the response leaked an upstream field: %s", body)
	}
	var payload struct {
		Code int            `json:"code"`
		Msg  string         `json:"msg"`
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if payload.Code != 0 || len(payload.Data) != 2 ||
		payload.Data["publicKey"] != "SDK-PUBLIC-KEY" || payload.Data["challenge"] != "SDK-CHALLENGE" {
		t.Fatalf("unexpected envelope: %+v", payload)
	}

	calls := upstream.snapshot()
	if len(calls) != 1 {
		t.Fatalf("got %d upstream calls, want 1", len(calls))
	}
	call := calls[0]
	if call.method != http.MethodPost || call.path != upstreamSDKChallengePath {
		t.Fatalf("upstream call = %s %s, want POST %s", call.method, call.path, upstreamSDKChallengePath)
	}
	var forwarded map[string]any
	if err := json.Unmarshal(call.body, &forwarded); err != nil {
		t.Fatalf("unmarshal forwarded body: %v", err)
	}
	if len(forwarded) != 1 || forwarded["apiKey"] != "key-id" {
		t.Fatalf("forwarded body = %v, want only apiKey", forwarded)
	}
	for _, forbidden := range []string{"Cookie", "Authorization", "X-Custom"} {
		if got := call.header.Get(forbidden); got != "" {
			t.Fatalf("the proxy forwarded the browser header %s=%q", forbidden, got)
		}
	}
}

// TestProxySDKChallengeBusinessFailureEchoesOnlyStatus verifies a business
// failure of the challenge endpoint echoes only code and msg and keeps the
// pending authorization usable for a retry.
func TestProxySDKChallengeBusinessFailureEchoesOnlyStatus(t *testing.T) {
	upstream := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {
		writeUpstreamJSON(w, http.StatusOK, `{"code":7,"msg":"API Key 不存在","data":{"token":"leak-token","publicKey":"leak-key"}}`)
	})
	manager, pending := newPendingAuth(t)
	handler := newTestHandler(t, manager, Config{APIBaseURL: upstream.server.URL})
	router := newTestRouter(t, handler)

	response := serve(router, http.MethodPost,
		"/mcp-auth/api/sdk-challenge?eid="+pending.EID,
		[]byte(`{"apiKey":"unknown-key"}`), nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	body := response.Body.String()
	for _, forbidden := range []string{"leak-token", "leak-key", `"data"`} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("the failure response leaked %q: %s", forbidden, body)
		}
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(payload) != 2 || payload["code"] != float64(7) || payload["msg"] != "API Key 不存在" {
		t.Fatalf("unexpected failure envelope: %v", payload)
	}
	if _, ok := manager.Pending(pending.EID); !ok {
		t.Fatal("a failed challenge must keep the pending authorization for a retry")
	}
}

// TestProxySDKLoginBindsCredentialAndStripsToken verifies the personal API
// key login proxy binds the intercepted x-token to the session of the pending
// authorization and returns only userName and expiresAt to the browser.
func TestProxySDKLoginBindsCredentialAndStripsToken(t *testing.T) {
	const (
		issuedToken = "sdk-jwt-secret-token"
		apiKey      = "sdk-api-key-secret"
		expiresAt   = int64(1893456000000)
	)
	upstream := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {
		if call.path != upstreamSDKLoginPath {
			http.NotFound(w, &http.Request{})
			return
		}
		writeUpstreamJSON(w, http.StatusOK, `{
			"code": 0,
			"msg": "登录成功",
			"data": {
				"user": {
					"ID": 42,
					"userName": "alice",
					"apiKey": "`+apiKey+`",
					"uuid": "uuid-secret",
					"password": "password-secret"
				},
				"token": "`+issuedToken+`",
				"expiresAt": 1893456000000,
				"apiKey": "outer-`+apiKey+`"
			},
			"extra": "drop-me"
		}`)
	})
	manager, pending := newPendingAuth(t)
	handler := newTestHandler(t, manager, Config{APIBaseURL: upstream.server.URL})
	router := newTestRouter(t, handler)

	browserHeaders := map[string]string{
		"Cookie":        "session=browser-cookie",
		"Authorization": "Bearer browser-token",
		"X-Custom":      "browser-header",
	}
	response := serve(router, http.MethodPost,
		"/mcp-auth/api/sdk-login?eid="+pending.EID,
		[]byte(`{"encrypted_data":"cipher-text","extra":"drop-me"}`), browserHeaders)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	body := response.Body.String()
	for _, forbidden := range []string{
		issuedToken, apiKey, "uuid-secret", "password-secret", "drop-me",
		`"token"`, `"apiKey"`, `"uuid"`, `"password"`,
	} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("the login response leaked %q: %s", forbidden, body)
		}
	}
	var payload struct {
		Code int            `json:"code"`
		Msg  string         `json:"msg"`
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if payload.Code != 0 || payload.Msg != "登录成功" || len(payload.Data) != 2 ||
		payload.Data["userName"] != "alice" || payload.Data["expiresAt"] != float64(expiresAt) {
		t.Fatalf("unexpected login envelope: %+v", payload)
	}

	calls := upstream.snapshot()
	if len(calls) != 1 {
		t.Fatalf("got %d upstream calls, want 1", len(calls))
	}
	call := calls[0]
	if call.method != http.MethodPost || call.path != upstreamSDKLoginPath {
		t.Fatalf("upstream call = %s %s, want POST %s", call.method, call.path, upstreamSDKLoginPath)
	}
	var forwarded map[string]any
	if err := json.Unmarshal(call.body, &forwarded); err != nil {
		t.Fatalf("unmarshal forwarded body: %v", err)
	}
	if len(forwarded) != 1 || forwarded["encrypted_data"] != "cipher-text" {
		t.Fatalf("forwarded body = %v, want only encrypted_data", forwarded)
	}
	for _, forbidden := range []string{"Cookie", "Authorization", "X-Custom"} {
		if got := call.header.Get(forbidden); got != "" {
			t.Fatalf("the proxy forwarded the browser header %s=%q", forbidden, got)
		}
	}

	credential, ok := manager.Credential("session-a")
	if !ok {
		t.Fatal("the login proxy must bind a credential to the waiting session")
	}
	if credential.Token != issuedToken {
		t.Fatalf("bound token = %q, want the issued token", credential.Token)
	}
	if credential.UserID != 42 || credential.UserName != "alice" {
		t.Fatalf("unexpected bound identity: %+v", credential)
	}
	if !credential.APITokenExpiresAt.Equal(time.UnixMilli(expiresAt)) {
		t.Fatalf("APITokenExpiresAt = %v, want %v", credential.APITokenExpiresAt, time.UnixMilli(expiresAt))
	}
	if _, ok := manager.Pending(pending.EID); ok {
		t.Fatal("the pending authorization must be consumed by a successful login")
	}

	// The same elicitation id cannot be replayed.
	replay := serve(router, http.MethodPost,
		"/mcp-auth/api/sdk-login?eid="+pending.EID,
		[]byte(`{"encrypted_data":"second-cipher"}`), nil)
	if replay.Code != http.StatusGone {
		t.Fatalf("replayed login status = %d, want 410", replay.Code)
	}
	if len(upstream.snapshot()) != 1 {
		t.Fatal("a replayed login must not reach the upstream API")
	}
}

// TestProxySDKLoginBusinessFailureKeepsPending verifies a rejected personal API
// key login binds nothing, keeps the pending authorization usable for a retry
// and echoes only code and msg.
func TestProxySDKLoginBusinessFailureKeepsPending(t *testing.T) {
	upstream := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {
		writeUpstreamJSON(w, http.StatusOK, `{"code":7,"msg":"API Key 或 API Secret 错误","data":{"token":"should-not-leak","user":{"ID":1,"userName":"bob"}}}`)
	})
	manager, pending := newPendingAuth(t)
	handler := newTestHandler(t, manager, Config{APIBaseURL: upstream.server.URL})
	router := newTestRouter(t, handler)

	response := serve(router, http.MethodPost,
		"/mcp-auth/api/sdk-login?eid="+pending.EID,
		[]byte(`{"encrypted_data":"cipher-text"}`), nil)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	body := response.Body.String()
	if strings.Contains(body, "should-not-leak") || strings.Contains(body, `"data"`) {
		t.Fatalf("the failure response leaked upstream data: %s", body)
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(payload) != 2 || payload["code"] != float64(7) || payload["msg"] != "API Key 或 API Secret 错误" {
		t.Fatalf("unexpected failure envelope: %v", payload)
	}
	if _, ok := manager.Credential("session-a"); ok {
		t.Fatal("a failed login must not bind a credential")
	}
	if _, ok := manager.Pending(pending.EID); !ok {
		t.Fatal("a failed login must keep the pending authorization for a retry")
	}

	t.Run("upstream failure answers bad gateway without binding", func(t *testing.T) {
		failing := newFakeUpstream(t, func(w http.ResponseWriter, call upstreamCall) {
			writeUpstreamJSON(w, http.StatusOK, `{"code":0,"msg":"登录成功","data":{"user":{"ID":1,"userName":"alice"},"token":"  ","expiresAt":1}}`)
		})
		failingHandler := newTestHandler(t, manager, Config{APIBaseURL: failing.server.URL})
		failingRouter := newTestRouter(t, failingHandler)

		gateway := serve(failingRouter, http.MethodPost,
			"/mcp-auth/api/sdk-login?eid="+pending.EID,
			[]byte(`{"encrypted_data":"cipher-text"}`), nil)
		if gateway.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502: %s", gateway.Code, gateway.Body.String())
		}
		if _, ok := manager.Credential("session-a"); ok {
			t.Fatal("an upstream failure must not bind a credential")
		}
		if _, ok := manager.Pending(pending.EID); !ok {
			t.Fatal("an upstream failure must keep the pending authorization for a retry")
		}
	})
}
