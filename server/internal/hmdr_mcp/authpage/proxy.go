package authpage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tanganyu1114/heimdallr-reborn/server/internal/hmdr_mcp/authsession"

	"github.com/gin-gonic/gin"
)

const (
	// maxRequestBodyBytes bounds the JSON body a browser may post to the
	// proxy routes.
	maxRequestBodyBytes = 64 << 10 // 64 KiB

	// maxResponseBodyBytes bounds the upstream answer read by the proxy.
	maxResponseBodyBytes = 1 << 20 // 1 MiB

	// The upstream paths are fixed whitelist entries: the browser can never
	// steer the proxy towards another endpoint.
	upstreamCaptchaPath      = "/base/captcha"
	upstreamPublicKeyPath    = "/base/publicKey"
	upstreamLoginPath        = "/base/login"
	upstreamSDKChallengePath = "/base/sdkChallenge"
	upstreamSDKLoginPath     = "/base/sdkLogin"
)

// apiCaptchaResponse is the minimal envelope of POST /base/captcha.
type apiCaptchaResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		CaptchaID string `json:"captchaId"`
		PicPath   string `json:"picPath"`
	} `json:"data"`
}

// apiPublicKeyResponse is the minimal envelope of POST /base/publicKey and
// POST /base/sdkChallenge.
type apiPublicKeyResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		PublicKey string `json:"publicKey"`
		Challenge string `json:"challenge"`
	} `json:"data"`
}

// apiLoginResponse is the minimal envelope of POST /base/login and
// POST /base/sdkLogin.
//
// Only the fields the session needs are decoded. The token stays in memory
// and is never echoed back to the browser.
type apiLoginResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Token     string `json:"token"`
		ExpiresAt int64  `json:"expiresAt"` // Unix milliseconds
		User      struct {
			ID       uint   `json:"ID"`
			UserName string `json:"userName"`
		} `json:"user"`
	} `json:"data"`
}

// handleCaptcha proxies POST /base/captcha for a pending authorization.
//
// The upstream message of the captcha endpoint carries the answer of the
// captcha in clear text, so the proxy answers with a fixed whitelist envelope
// instead of echoing the upstream message back.
func (h *Handler) handleCaptcha(c *gin.Context) {
	// TODO(security): rate limit the proxy routes and add per-session
	// request quotas against brute force and resource exhaustion.
	setNoStore(c)
	if _, ok := h.pendingOrReject(c); !ok {
		return
	}
	if _, ok := readJSONObject(c); !ok {
		return
	}

	payload := []byte("{}")
	data, err := h.postUpstream(c.Request.Context(), upstreamCaptchaPath, payload)
	if err != nil {
		writeJSONError(c, http.StatusBadGateway, "the sign-in service is unavailable")
		return
	}
	var upstream apiCaptchaResponse
	if err := json.Unmarshal(data, &upstream); err != nil {
		writeJSONError(c, http.StatusBadGateway, "the sign-in service returned an unexpected response")
		return
	}
	if upstream.Code != 0 {
		c.JSON(http.StatusOK, gin.H{"code": upstream.Code, "msg": "captcha unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code": upstream.Code,
		"msg":  "captcha issued",
		"data": gin.H{
			"captchaId": upstream.Data.CaptchaID,
			"picPath":   upstream.Data.PicPath,
		},
	})
}

// handlePublicKey proxies POST /base/publicKey for a pending authorization.
func (h *Handler) handlePublicKey(c *gin.Context) {
	// TODO(security): rate limit the proxy routes and add per-session
	// request quotas against brute force and resource exhaustion.
	setNoStore(c)
	if _, ok := h.pendingOrReject(c); !ok {
		return
	}
	raw, ok := readJSONObject(c)
	if !ok {
		return
	}
	var request struct {
		CaptchaID string `json:"captchaId"`
	}
	if err := json.Unmarshal(raw, &request); err != nil {
		writeJSONError(c, http.StatusBadRequest, "the request body must be a JSON object")
		return
	}
	payload, err := json.Marshal(map[string]string{"captchaId": request.CaptchaID})
	if err != nil {
		writeJSONError(c, http.StatusBadRequest, "the request body must be a JSON object")
		return
	}

	data, err := h.postUpstream(c.Request.Context(), upstreamPublicKeyPath, payload)
	if err != nil {
		writeJSONError(c, http.StatusBadGateway, "the sign-in service is unavailable")
		return
	}
	var upstream apiPublicKeyResponse
	if err := json.Unmarshal(data, &upstream); err != nil {
		writeJSONError(c, http.StatusBadGateway, "the sign-in service returned an unexpected response")
		return
	}
	if upstream.Code != 0 {
		c.JSON(http.StatusOK, gin.H{"code": upstream.Code, "msg": upstream.Msg})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code": upstream.Code,
		"msg":  upstream.Msg,
		"data": gin.H{
			"publicKey": upstream.Data.PublicKey,
			"challenge": upstream.Data.Challenge,
		},
	})
}

// handleSDKChallenge proxies POST /base/sdkChallenge for a pending
// authorization. It forwards only the API key identifier the API server uses
// to look up the personal key and answers with the public key and challenge
// the browser encrypts the sign-in payload with.
func (h *Handler) handleSDKChallenge(c *gin.Context) {
	// TODO(security): rate limit the proxy routes and add per-session
	// request quotas against brute force and resource exhaustion.
	setNoStore(c)
	if _, ok := h.pendingOrReject(c); !ok {
		return
	}
	raw, ok := readJSONObject(c)
	if !ok {
		return
	}
	var request struct {
		APIKey string `json:"apiKey"`
	}
	if err := json.Unmarshal(raw, &request); err != nil {
		writeJSONError(c, http.StatusBadRequest, "the request body must be a JSON object")
		return
	}
	payload, err := json.Marshal(map[string]string{"apiKey": request.APIKey})
	if err != nil {
		writeJSONError(c, http.StatusBadRequest, "the request body must be a JSON object")
		return
	}

	data, err := h.postUpstream(c.Request.Context(), upstreamSDKChallengePath, payload)
	if err != nil {
		writeJSONError(c, http.StatusBadGateway, "the sign-in service is unavailable")
		return
	}
	var upstream apiPublicKeyResponse
	if err := json.Unmarshal(data, &upstream); err != nil {
		writeJSONError(c, http.StatusBadGateway, "the sign-in service returned an unexpected response")
		return
	}
	if upstream.Code != 0 {
		c.JSON(http.StatusOK, gin.H{"code": upstream.Code, "msg": upstream.Msg})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code": upstream.Code,
		"msg":  upstream.Msg,
		"data": gin.H{
			"publicKey": upstream.Data.PublicKey,
			"challenge": upstream.Data.Challenge,
		},
	})
}

// handleLogin proxies POST /base/login (account, password and captcha) for a
// pending authorization.
func (h *Handler) handleLogin(c *gin.Context) {
	h.handleEncryptedLogin(c, upstreamLoginPath)
}

// handleSDKLogin proxies POST /base/sdkLogin (personal API key and secret)
// for a pending authorization.
func (h *Handler) handleSDKLogin(c *gin.Context) {
	h.handleEncryptedLogin(c, upstreamSDKLoginPath)
}

// handleEncryptedLogin proxies an encrypted sign-in payload to a fixed
// upstream login path for a pending authorization, binds the returned x-token
// to the MCP session that created the pending transaction and answers the
// browser with a stripped payload.
func (h *Handler) handleEncryptedLogin(c *gin.Context, upstreamPath string) {
	// TODO(security): rate limit login attempts, add a backoff after failed
	// sign-ins and bind the browser to the authorization transaction with a
	// one-time state cookie against CSRF.
	setNoStore(c)
	pending, ok := h.pendingOrReject(c)
	if !ok {
		return
	}
	raw, ok := readJSONObject(c)
	if !ok {
		return
	}
	var request struct {
		EncryptedData string `json:"encrypted_data"`
	}
	if err := json.Unmarshal(raw, &request); err != nil {
		writeJSONError(c, http.StatusBadRequest, "the request body must be a JSON object")
		return
	}
	payload, err := json.Marshal(map[string]string{"encrypted_data": request.EncryptedData})
	if err != nil {
		writeJSONError(c, http.StatusBadRequest, "the request body must be a JSON object")
		return
	}

	data, err := h.postUpstream(c.Request.Context(), upstreamPath, payload)
	if err != nil {
		writeJSONError(c, http.StatusBadGateway, "the sign-in service is unavailable")
		return
	}
	var upstream apiLoginResponse
	if err := json.Unmarshal(data, &upstream); err != nil {
		writeJSONError(c, http.StatusBadGateway, "the sign-in service returned an unexpected response")
		return
	}
	if upstream.Code != 0 {
		// Only the whitelisted failure envelope is echoed back; data is
		// dropped so nothing else of the upstream answer reaches the browser.
		c.JSON(http.StatusOK, gin.H{"code": upstream.Code, "msg": upstream.Msg})
		return
	}
	if strings.TrimSpace(upstream.Data.Token) == "" {
		writeJSONError(c, http.StatusBadGateway, "the sign-in service returned an unexpected response")
		return
	}

	credential := authsession.Credential{
		Token:    upstream.Data.Token,
		UserID:   upstream.Data.User.ID,
		UserName: upstream.Data.User.UserName,
	}
	if upstream.Data.ExpiresAt > 0 {
		credential.APITokenExpiresAt = time.UnixMilli(upstream.Data.ExpiresAt)
	}
	if _, err := h.manager.Bind(pending.EID, credential); err != nil {
		// The token just received is discarded on every failure. An expired
		// credential keeps the pending authorization for a retry; an unknown
		// or consumed pending transaction answers gone.
		if errors.Is(err, authsession.ErrCredentialExpired) {
			writeJSONError(c, http.StatusBadGateway, "the sign-in service returned an expired credential")
			return
		}
		writeJSONError(c, http.StatusGone, "the authorization link is invalid or expired")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0,
		"msg":  upstream.Msg,
		"data": gin.H{
			"userName":  credential.UserName,
			"expiresAt": upstream.Data.ExpiresAt,
		},
	})
}

// pendingOrReject checks the elicitation id of the request against the
// manager and answers 410 when it is unknown or expired.
func (h *Handler) pendingOrReject(c *gin.Context) (authsession.Pending, bool) {
	pending, ok := h.manager.Pending(c.Query("eid"))
	if !ok {
		writeJSONError(c, http.StatusGone, "the authorization link is invalid or expired")
		return authsession.Pending{}, false
	}
	return pending, true
}

// readJSONObject reads the bounded request body and checks that it is a
// JSON object. An empty body is treated as an empty object.
func readJSONObject(c *gin.Context) ([]byte, bool) {
	if c.Request == nil || c.Request.Body == nil {
		return []byte("{}"), true
	}
	limited := http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBodyBytes)
	raw, err := io.ReadAll(limited)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeJSONError(c, http.StatusRequestEntityTooLarge, "the request body is too large")
			return nil, false
		}
		writeJSONError(c, http.StatusBadRequest, "the request body could not be read")
		return nil, false
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []byte("{}"), true
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &object); err != nil || object == nil {
		writeJSONError(c, http.StatusBadRequest, "the request body must be a JSON object")
		return nil, false
	}
	return trimmed, true
}

// postUpstream posts a JSON body to a fixed whitelisted path of the API
// server.
//
// The request only carries Content-Type and Accept; cookies, authorization
// and any other browser header are never forwarded. The response body is
// bounded so a misbehaving upstream cannot exhaust the process memory.
func (h *Handler) postUpstream(ctx context.Context, path string, body []byte) ([]byte, error) {
	endpoint := h.apiBaseURL + path
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")

	response, err := h.httpClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("authpage: upstream %s answered HTTP %d", path, response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxResponseBodyBytes {
		return nil, errors.New("authpage: upstream response is too large")
	}
	return data, nil
}

// setNoStore marks a response as non-cacheable.
func setNoStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
}

// writeJSONError writes a minimal JSON failure and marks it non-cacheable.
func writeJSONError(c *gin.Context, status int, message string) {
	setNoStore(c)
	c.JSON(status, gin.H{"code": status, "msg": message})
}
