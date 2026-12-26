package ngesend

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// DefaultWebhookToleranceSeconds is the default 5-minute replay tolerance window.
const DefaultWebhookToleranceSeconds = 300

// RawBody constrains webhook request payloads to either string or []byte.
type RawBody interface {
	~string | ~[]byte
}

// WebhookHeaders constrains supported webhook header maps (http.Header,
// map[string][]string, or map[string]string).
type WebhookHeaders interface {
	http.Header | map[string][]string | map[string]string
}

// WebhooksService manages webhook endpoints (/v1/webhooks) and verifies incoming signatures.
type WebhooksService struct {
	client *Client
}

// Create registers a webhook endpoint (POST /v1/webhooks). Requires FULL_ACCESS.
func (s *WebhooksService) Create(
	ctx context.Context,
	req *CreateWebhookRequest,
	opts ...RequestOption,
) (*CreateWebhookResponse, error) {
	if req == nil || strings.TrimSpace(req.URL) == "" {
		return nil, errors.New("ngesend: webhook URL is required")
	}
	if len(req.Events) == 0 {
		return nil, errors.New("ngesend: at least one webhook event is required")
	}

	body := map[string]any{
		"url":    strings.TrimSpace(req.URL),
		"events": req.Events,
	}
	var out CreateWebhookResponse
	if err := s.client.doRequest(ctx, "POST", "/v1/webhooks", body, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// List returns registered webhooks in the workspace (GET /v1/webhooks). Requires FULL_ACCESS.
func (s *WebhooksService) List(
	ctx context.Context,
	opts ...RequestOption,
) (*ListWebhooksResponse, error) {
	var out ListWebhooksResponse
	if err := s.client.doRequest(ctx, "GET", "/v1/webhooks", nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get retrieves a webhook by ID (GET /v1/webhooks/{id}). Requires FULL_ACCESS.
func (s *WebhooksService) Get(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*WebhookRecord, error) {
	safeID, err := encodePathSegment(id, "webhook ID")
	if err != nil {
		return nil, err
	}
	var out WebhookRecord
	if err := s.client.doRequest(ctx, "GET", "/v1/webhooks/"+safeID, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update enables or disables a webhook endpoint (PATCH /v1/webhooks/{id}). Requires FULL_ACCESS.
func (s *WebhooksService) Update(
	ctx context.Context,
	id string,
	req *UpdateWebhookRequest,
	opts ...RequestOption,
) (*WebhookRecord, error) {
	safeID, err := encodePathSegment(id, "webhook ID")
	if err != nil {
		return nil, err
	}
	if req == nil || strings.TrimSpace(string(req.Status)) == "" {
		return nil, errors.New("ngesend: webhook Status is required")
	}

	body := map[string]WebhookStatus{
		"status": req.Status,
	}
	var out WebhookRecord
	if err := s.client.doRequest(ctx, "PATCH", "/v1/webhooks/"+safeID, body, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Remove deletes a webhook endpoint (DELETE /v1/webhooks/{id}). Requires FULL_ACCESS.
func (s *WebhooksService) Remove(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*DeleteResourceResponse, error) {
	safeID, err := encodePathSegment(id, "webhook ID")
	if err != nil {
		return nil, err
	}
	var out DeleteResourceResponse
	if err := s.client.doRequest(ctx, "DELETE", "/v1/webhooks/"+safeID, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete is an alias for Remove.
func (s *WebhooksService) Delete(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*DeleteResourceResponse, error) {
	return s.Remove(ctx, id, opts...)
}

// Verify checks an incoming ngesend webhook HMAC-SHA256 signature from an http.Header.
func (s *WebhooksService) Verify(
	rawBody []byte,
	headers http.Header,
	secret string,
	opts *VerifyWebhookOptions,
) bool {
	return VerifyWebhookSignature(rawBody, headers, secret, opts)
}

// ConstructEvent verifies the webhook signature from an http.Header and parses the JSON payload.
func (s *WebhooksService) ConstructEvent(
	rawBody []byte,
	headers http.Header,
	secret string,
	opts *VerifyWebhookOptions,
) (*WebhookEventPayload, error) {
	return ConstructWebhookEvent(rawBody, headers, secret, opts)
}

// VerifyWebhookSignature verifies an incoming ngesend webhook request using constant-time
// HMAC-SHA256 across "{webhook-id}.{webhook-timestamp}.{rawBody}" and enforces a 5-minute
// replay tolerance by default.
func VerifyWebhookSignature[B RawBody, H WebhookHeaders](
	rawBody B,
	headers H,
	secret string,
	opts *VerifyWebhookOptions,
) bool {
	trimmedSecret := strings.TrimSpace(secret)
	if trimmedSecret == "" {
		return false
	}

	msgID := strings.TrimSpace(readWebhookHeader(headers, "webhook-id"))
	tsRaw := strings.TrimSpace(readWebhookHeader(headers, "webhook-timestamp"))
	sigHeader := strings.TrimSpace(readWebhookHeader(headers, "webhook-signature"))

	if msgID == "" || tsRaw == "" || sigHeader == "" {
		return false
	}

	if !isStrictASCIIDigits(tsRaw) {
		return false
	}
	ts, err := strconv.ParseInt(tsRaw, 10, 64)
	if err != nil || ts <= 0 {
		return false
	}

	checkAge := true
	tolerance := int64(DefaultWebhookToleranceSeconds)
	if opts != nil {
		if opts.DisableTimestampCheck {
			checkAge = false
		} else if opts.ToleranceSeconds != nil {
			if *opts.ToleranceSeconds < 0 {
				return false
			}
			if *opts.ToleranceSeconds == 0 {
				checkAge = false
			} else {
				tolerance = int64(*opts.ToleranceSeconds)
			}
		}
	}

	if checkAge {
		nowSeconds := time.Now().Unix()
		if opts != nil && opts.NowSeconds != nil {
			nowSeconds = *opts.NowSeconds
		}
		diff := nowSeconds - ts
		if diff < 0 {
			diff = -diff
		}
		if diff > tolerance {
			return false
		}
	}

	bodyBytes := []byte(rawBody)
	mac := hmac.New(sha256.New, []byte(trimmedSecret))
	_, _ = mac.Write([]byte(msgID))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write([]byte(tsRaw))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(bodyBytes)
	expectedB64 := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	tokens := strings.Fields(sigHeader)
	matched := false
	for _, token := range tokens {
		if !strings.HasPrefix(token, "v1,") {
			continue
		}
		candidate := token[3:]
		if candidate != "" && subtle.ConstantTimeCompare([]byte(expectedB64), []byte(candidate)) == 1 {
			matched = true
		}
	}

	return matched
}

// ConstructWebhookEvent verifies the webhook signature and decodes the raw JSON payload
// into a typed *WebhookEventPayload. Returns *WebhookSignatureError on failure.
func ConstructWebhookEvent[B RawBody, H WebhookHeaders](
	rawBody B,
	headers H,
	secret string,
	opts *VerifyWebhookOptions,
) (*WebhookEventPayload, error) {
	if !VerifyWebhookSignature(rawBody, headers, secret, opts) {
		return nil, &WebhookSignatureError{
			Message: "invalid or expired ngesend webhook signature",
		}
	}

	var event WebhookEventPayload
	if err := json.Unmarshal([]byte(rawBody), &event); err != nil {
		return nil, &WebhookSignatureError{
			Message: "invalid JSON body in verified ngesend webhook payload",
		}
	}
	if strings.TrimSpace(string(event.Type)) == "" {
		return nil, &WebhookSignatureError{
			Message: "missing event type in verified ngesend webhook payload",
		}
	}

	return &event, nil
}

func isStrictASCIIDigits(s string) bool {
	if len(s) == 0 || len(s) > 18 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func readWebhookHeader[H WebhookHeaders](headers H, target string) string {
	switch h := any(headers).(type) {
	case http.Header:
		if v := h.Get(target); v != "" {
			return v
		}
		for k, vals := range h {
			if strings.EqualFold(k, target) && len(vals) > 0 {
				return vals[0]
			}
		}
	case map[string][]string:
		for k, vals := range h {
			if strings.EqualFold(k, target) && len(vals) > 0 {
				return vals[0]
			}
		}
	case map[string]string:
		for k, val := range h {
			if strings.EqualFold(k, target) {
				return val
			}
		}
	}
	return ""
}
