// Package ngesend provides the official zero-dependency Go SDK for the ngesend
// transactional email API (https://ngesend.dev).
package ngesend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultBaseURL is the production ngesend API endpoint.
	DefaultBaseURL = "https://api.ngesend.dev"
	// SDKVersion is the current semantic version of github.com/ngesend/ngesend-go.
	SDKVersion = "1.0.0"
	// DefaultTimeout is the default HTTP client timeout applied when none is configured.
	DefaultTimeout = 30 * time.Second

	maxResponseBodyBytes = 16 << 20 // 16 MiB safety cap
	maxErrorMessageBytes = 1024     // 1 KiB cap for non-JSON error bodies
)

// Client is the top-level ngesend API client. It is safe for concurrent use across goroutines.
type Client struct {
	apiKey         string
	baseURL        string
	httpClient     *http.Client
	defaultHeaders map[string]string

	Emails    *EmailsService
	Batch     *BatchService
	Domains   *DomainsService
	APIKeys   *APIKeysService
	Webhooks  *WebhooksService
	Templates *TemplatesService
}

type clientConfig struct {
	baseURL        string
	httpClient     *http.Client
	timeout        time.Duration
	hasTimeout     bool
	defaultHeaders map[string]string
}

// ClientOption customizes a Client during construction with NewClient or New.
type ClientOption func(*clientConfig)

// WithBaseURL overrides the API base URL (defaults to NGESEND_BASE_URL or DefaultBaseURL).
func WithBaseURL(baseURL string) ClientOption {
	return func(c *clientConfig) {
		c.baseURL = baseURL
	}
}

// WithHTTPClient supplies a custom *http.Client (e.g. custom transport or test client).
// To prevent leaking Bearer tokens across cross-origin redirects, automatic redirect
// following is disabled if the supplied client leaves CheckRedirect nil.
func WithHTTPClient(httpClient *http.Client) ClientOption {
	return func(c *clientConfig) {
		c.httpClient = httpClient
	}
}

// WithTimeout configures the request timeout on the underlying HTTP client.
func WithTimeout(timeout time.Duration) ClientOption {
	return func(c *clientConfig) {
		c.timeout = timeout
		c.hasTimeout = true
	}
}

// WithHeaders sets default HTTP headers sent with every request.
// Reserved security headers such as Authorization cannot be overridden here.
func WithHeaders(headers map[string]string) ClientOption {
	return func(c *clientConfig) {
		if len(headers) == 0 {
			return
		}
		if c.defaultHeaders == nil {
			c.defaultHeaders = make(map[string]string, len(headers))
		}
		for k, v := range headers {
			c.defaultHeaders[k] = v
		}
	}
}

type requestConfig struct {
	idempotencyKey string
	headers        map[string]string
}

// RequestOption customizes an individual API call.
type RequestOption func(*requestConfig)

// WithIdempotencyKey attaches an Idempotency-Key header (retained for 24h on mutating endpoints).
func WithIdempotencyKey(key string) RequestOption {
	return func(r *requestConfig) {
		r.idempotencyKey = key
	}
}

// WithRequestHeaders attaches extra HTTP headers to a single API call.
// Reserved security headers such as Authorization cannot be overridden here.
func WithRequestHeaders(headers map[string]string) RequestOption {
	return func(r *requestConfig) {
		if len(headers) == 0 {
			return
		}
		if r.headers == nil {
			r.headers = make(map[string]string, len(headers))
		}
		for k, v := range headers {
			r.headers[k] = v
		}
	}
}

// New is a shorthand alias for NewClient.
func New(apiKey string, opts ...ClientOption) (*Client, error) {
	return NewClient(apiKey, opts...)
}

// MustNewClient constructs a Client and panics if configuration is invalid.
func MustNewClient(apiKey string, opts ...ClientOption) *Client {
	c, err := NewClient(apiKey, opts...)
	if err != nil {
		panic(err)
	}
	return c
}

// NewClient creates a new ngesend API client.
// If apiKey is empty, NewClient reads NGESEND_API_KEY and falls back to RESEND_API_KEY.
func NewClient(apiKey string, opts ...ClientOption) (*Client, error) {
	if containsControlChars(apiKey) {
		return nil, errors.New("ngesend: API key contains invalid control characters")
	}
	resolvedKey := strings.TrimSpace(apiKey)
	if resolvedKey == "" {
		resolvedKey = readEnvTrimmed("NGESEND_API_KEY")
	}
	if resolvedKey == "" {
		resolvedKey = readEnvTrimmed("RESEND_API_KEY")
	}
	if resolvedKey == "" {
		return nil, errors.New("ngesend: missing API key; pass it to NewClient(\"ngs_live_...\") or set NGESEND_API_KEY")
	}
	if containsControlChars(resolvedKey) {
		return nil, errors.New("ngesend: API key contains invalid control characters")
	}

	var cfg clientConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	if cfg.hasTimeout && cfg.timeout <= 0 {
		return nil, errors.New("ngesend: timeout must be greater than zero")
	}

	if containsControlChars(cfg.baseURL) {
		return nil, errors.New("ngesend: invalid baseURL; contains control characters")
	}
	rawBase := strings.TrimSpace(cfg.baseURL)
	if rawBase == "" {
		rawBase = readEnvTrimmed("NGESEND_BASE_URL")
	}
	if rawBase == "" {
		rawBase = DefaultBaseURL
	}
	validatedBase, err := validateBaseURL(rawBase)
	if err != nil {
		return nil, err
	}

	sanitizedDefaults := make(map[string]string, len(cfg.defaultHeaders))
	for k, v := range cfg.defaultHeaders {
		if err := validateHeaderPair(k, v); err != nil {
			return nil, err
		}
		if strings.EqualFold(strings.TrimSpace(k), "Authorization") {
			continue
		}
		sanitizedDefaults[strings.TrimSpace(k)] = v
	}

	var hc *http.Client
	if cfg.httpClient != nil {
		cloned := *cfg.httpClient
		hc = &cloned
	} else {
		hc = &http.Client{
			Timeout: DefaultTimeout,
		}
	}
	if cfg.hasTimeout {
		hc.Timeout = cfg.timeout
	}
	if hc.CheckRedirect == nil {
		hc.CheckRedirect = noRedirectPolicy
	}

	c := &Client{
		apiKey:         resolvedKey,
		baseURL:        validatedBase,
		httpClient:     hc,
		defaultHeaders: sanitizedDefaults,
	}

	c.Emails = &EmailsService{client: c}
	c.Batch = &BatchService{client: c}
	c.Domains = &DomainsService{client: c}
	c.APIKeys = &APIKeysService{client: c}
	c.Webhooks = &WebhooksService{client: c}
	c.Templates = &TemplatesService{client: c}

	return c, nil
}

func noRedirectPolicy(_ *http.Request, _ []*http.Request) error {
	return http.ErrUseLastResponse
}

func readEnvTrimmed(name string) string {
	return strings.TrimSpace(os.Getenv(name))
}

func containsControlChars(s string) bool {
	return strings.ContainsAny(s, "\r\n\x00")
}

func validateBaseURL(rawURL string) (string, error) {
	if containsControlChars(rawURL) {
		return "", errors.New("ngesend: invalid baseURL; must be an absolute http:// or https:// URL")
	}
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || containsControlChars(trimmed) {
		return "", errors.New("ngesend: invalid baseURL; must be an absolute http:// or https:// URL")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", errors.New("ngesend: invalid baseURL; must be an absolute http:// or https:// URL")
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "http" && scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("ngesend: invalid baseURL; must be an absolute http:// or https:// URL without credentials, query, or fragment")
	}
	return strings.TrimRight(trimmed, "/"), nil
}

func validateHeaderPair(name, value string) error {
	if containsControlChars(name) || containsControlChars(value) {
		return errors.New("ngesend: invalid HTTP header name or value")
	}
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" || strings.ContainsAny(trimmedName, ": \t\r\n\x00") {
		return errors.New("ngesend: invalid HTTP header name or value")
	}
	return nil
}

func encodePathSegment(id, label string) (string, error) {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return "", fmt.Errorf("ngesend: %s is required", label)
	}
	if trimmed == "." || trimmed == ".." || strings.ContainsAny(trimmed, "/\\\r\n\x00") {
		return "", fmt.Errorf("ngesend: invalid %s", label)
	}
	return url.PathEscape(trimmed), nil
}

func (c *Client) doRequest(
	ctx context.Context,
	method string,
	path string,
	body any,
	out any,
	opts []RequestOption,
) error {
	if ctx == nil {
		ctx = context.Background()
	}

	var reqCfg requestConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&reqCfg)
		}
	}

	fullURL := c.baseURL
	if strings.HasPrefix(path, "/") {
		fullURL += path
	} else {
		fullURL += "/" + path
	}

	var bodyReader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("ngesend: failed to encode request JSON: %w", err)
		}
		bodyReader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return fmt.Errorf("ngesend: failed to build request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "ngesend-go/"+SDKVersion)

	for k, v := range c.defaultHeaders {
		req.Header.Set(k, v)
	}

	for k, v := range reqCfg.headers {
		if err := validateHeaderPair(k, v); err != nil {
			return err
		}
		if strings.EqualFold(strings.TrimSpace(k), "Authorization") {
			continue
		}
		req.Header.Set(strings.TrimSpace(k), v)
	}

	if idem := strings.TrimSpace(reqCfg.idempotencyKey); idem != "" {
		if err := validateHeaderPair("Idempotency-Key", idem); err != nil {
			return err
		}
		req.Header.Set("Idempotency-Key", idem)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	// Always enforce Bearer token last so it cannot be overridden.
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if isTimeoutErr(err) {
			return &Error{
				Name:       ErrorNameTimeout,
				Message:    err.Error(),
				StatusCode: 0,
			}
		}
		return &Error{
			Name:       ErrorNameNetwork,
			Message:    err.Error(),
			StatusCode: 0,
		}
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
	}()

	rawBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes+1))
	if readErr != nil {
		if isTimeoutErr(readErr) {
			return &Error{
				Name:       ErrorNameTimeout,
				Message:    readErr.Error(),
				StatusCode: 0,
			}
		}
		return &Error{
			Name:       ErrorNameNetwork,
			Message:    readErr.Error(),
			StatusCode: 0,
		}
	}
	if len(rawBytes) > maxResponseBodyBytes {
		return &Error{
			Name:       ErrorNameAPI,
			Message:    "response body exceeded 16 MiB safety limit",
			StatusCode: resp.StatusCode,
		}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &Error{
			Name:       statusToErrorName(resp.StatusCode),
			Message:    fmt.Sprintf("Request failed with status %d", resp.StatusCode),
			StatusCode: resp.StatusCode,
		}

		if retryRaw := strings.TrimSpace(resp.Header.Get("Retry-After")); retryRaw != "" {
			if secs, convErr := strconv.Atoi(retryRaw); convErr == nil && secs >= 0 {
				apiErr.RetryAfter = secs
				apiErr.HasRetryAfter = true
			}
		}

		if len(rawBytes) > 0 {
			var parsed struct {
				Message string `json:"message"`
				Error   string `json:"error"`
			}
			if jsonErr := json.Unmarshal(rawBytes, &parsed); jsonErr == nil && strings.TrimSpace(parsed.Message) != "" {
				apiErr.Message = parsed.Message
			} else if jsonErr == nil && strings.TrimSpace(parsed.Error) != "" {
				apiErr.Message = parsed.Error
			} else if trimmedText := strings.TrimSpace(string(rawBytes)); trimmedText != "" {
				if len(trimmedText) > maxErrorMessageBytes {
					apiErr.Message = trimmedText[:maxErrorMessageBytes] + "... (truncated)"
				} else {
					apiErr.Message = trimmedText
				}
			}
		}

		return apiErr
	}

	if out == nil || len(bytes.TrimSpace(rawBytes)) == 0 {
		return nil
	}

	if err := json.Unmarshal(rawBytes, out); err != nil {
		return &Error{
			Name:       ErrorNameAPI,
			Message:    fmt.Sprintf("failed to decode JSON response: %v", err),
			StatusCode: resp.StatusCode,
		}
	}

	return nil
}

func isTimeoutErr(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}
