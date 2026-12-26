package ngesend_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ngesend/ngesend-go"
)

func TestNewClientEnvAndValidation(t *testing.T) {
	t.Setenv("NGESEND_API_KEY", "")
	t.Setenv("RESEND_API_KEY", "")

	if _, err := ngesend.NewClient(""); err == nil {
		t.Fatal("expected error when API key is missing")
	}

	if _, err := ngesend.NewClient("ngs_live_bad\r\nheader"); err == nil {
		t.Fatal("expected error when API key contains CRLF")
	}

	t.Setenv("RESEND_API_KEY", "re_fallback_123")
	c, err := ngesend.NewClient("")
	if err != nil || c == nil {
		t.Fatalf("expected fallback RESEND_API_KEY to succeed, got err=%v", err)
	}

	badURLs := []string{
		"ftp://api.ngesend.dev",
		"https://user:pass@api.ngesend.dev",
		"https://api.ngesend.dev?foo=bar",
		"https://api.ngesend.dev#frag",
		"https://api.ngesend.dev\r\nX-Injected: 1",
		"/relative/path",
	}
	for _, u := range badURLs {
		if _, err := ngesend.NewClient("ngs_test_123", ngesend.WithBaseURL(u)); err == nil {
			t.Fatalf("expected invalid baseURL %q to fail", u)
		}
	}

	if _, err := ngesend.NewClient("ngs_test_123", ngesend.WithHeaders(map[string]string{
		"X-Bad\r\n": "val",
	})); err == nil {
		t.Fatal("expected invalid CRLF header name to fail")
	}
}

func TestEmailsSendAndSecurityHeaders(t *testing.T) {
	var capturedAuth string
	var capturedIdem string
	var capturedCustom string
	var capturedUA string
	var rawJSON string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/emails" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		capturedAuth = r.Header.Get("Authorization")
		capturedIdem = r.Header.Get("Idempotency-Key")
		capturedCustom = r.Header.Get("X-Trace")
		capturedUA = r.Header.Get("User-Agent")

		b, _ := io.ReadAll(r.Body)
		rawJSON = string(b)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"id":"em_123","status":"QUEUED","environment":"LIVE","created_at":"2026-12-26T00:00:00Z"}`))
	}))
	defer srv.Close()

	client, err := ngesend.NewClient(
		"ngs_live_real_token",
		ngesend.WithBaseURL(srv.URL+"/"),
		ngesend.WithHeaders(map[string]string{
			"authorization": "Bearer attacker_override_default",
			"X-Trace":       "trace-001",
		}),
	)
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	sched := time.Date(2026, 12, 27, 8, 30, 0, 0, time.FixedZone("WIB", 7*3600))
	resp, err := client.Emails.Send(
		context.Background(),
		&ngesend.SendEmailRequest{
			From:            "Acme <no-reply@acme.dev>",
			To:              []string{"user@example.com"},
			ReplyTo:         []string{"support@acme.dev"},
			Subject:         "Invoice",
			HTML:            "<p>Paid</p>",
			Variables:       map[string]string{}, // empty map must serialize as {}
			ScheduledAtTime: &sched,
			Attachments: []ngesend.Attachment{
				{
					Filename:    "hello.txt",
					Content:     []byte("hello world"),
					ContentType: "text/plain",
				},
			},
		},
		ngesend.WithIdempotencyKey("idem-999"),
		ngesend.WithRequestHeaders(map[string]string{
			"Authorization": "Bearer attacker_override_req",
		}),
	)
	if err != nil {
		t.Fatalf("Emails.Send failed: %v", err)
	}

	if resp.ID != "em_123" || resp.Status != ngesend.EmailStatusQueued {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if capturedAuth != "Bearer ngs_live_real_token" {
		t.Fatalf("Authorization header was overridden or wrong: %q", capturedAuth)
	}
	if capturedIdem != "idem-999" {
		t.Fatalf("unexpected Idempotency-Key: %q", capturedIdem)
	}
	if capturedCustom != "trace-001" {
		t.Fatalf("unexpected X-Trace: %q", capturedCustom)
	}
	if !strings.HasPrefix(capturedUA, "ngesend-go/") {
		t.Fatalf("unexpected User-Agent: %q", capturedUA)
	}
	if !strings.Contains(rawJSON, `"variables":{}`) {
		t.Fatalf("expected empty variables map to serialize as {}, got %s", rawJSON)
	}
	if !strings.Contains(rawJSON, `"scheduled_at":"2026-12-27T01:30:00Z"`) {
		t.Fatalf("expected UTC RFC3339 scheduled_at, got %s", rawJSON)
	}
	if !strings.Contains(rawJSON, `"content":"aGVsbG8gd29ybGQ="`) {
		t.Fatalf("expected base64 attachment content, got %s", rawJSON)
	}
}

func TestNoRedirectPreventsTokenLeak(t *testing.T) {
	var leakedAuth string
	evilTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leakedAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer evilTarget.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evilTarget.URL+"/steal", http.StatusFound)
	}))
	defer redirector.Close()

	client := ngesend.MustNewClient("ngs_live_secret_token", ngesend.WithBaseURL(redirector.URL))
	_, err := client.Domains.List(context.Background())
	if err == nil {
		t.Fatal("expected 302 response to be treated as non-2xx error without following redirect")
	}
	if leakedAuth != "" {
		t.Fatalf("Authorization token leaked across redirect: %q", leakedAuth)
	}
}

func TestResourcesCRUDAndPathSafety(t *testing.T) {
	mux := http.NewServeMux()

	mux.HandleFunc("/v1/emails/batch", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Emails []map[string]any `json:"emails"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Emails) != 2 {
			t.Errorf("expected 2 batch emails, got %d", len(body.Emails))
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"em_1","status":"QUEUED","environment":"LIVE","created_at":"2026-12-26T00:00:00Z"},{"id":"em_2","status":"QUEUED","environment":"LIVE","created_at":"2026-12-26T00:00:00Z"}]}`))
	})

	mux.HandleFunc("/v1/emails/em_1", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"id":"em_1","from":"a@b.com","to":["c@d.com"],"subject":"Hi","status":"SENT","environment":"LIVE","created_at":"2026-12-26T00:00:00Z"}`))
		case http.MethodPatch:
			_, _ = w.Write([]byte(`{"id":"em_1","from":"a@b.com","to":["c@d.com"],"subject":"Hi","status":"SCHEDULED","scheduled_at":"2026-12-28T00:00:00Z","environment":"LIVE","created_at":"2026-12-26T00:00:00Z"}`))
		}
	})

	mux.HandleFunc("/v1/emails/em_1/cancel", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"em_1","status":"CANCELLED","environment":"LIVE","created_at":"2026-12-26T00:00:00Z"}`))
	})

	mux.HandleFunc("/v1/domains", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"id":"dom_1","domain_name":"acme.dev","verified_for_sending":false,"created_at":"2026-12-26T00:00:00Z"}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"dom_1","domain_name":"acme.dev","verified_for_sending":true,"created_at":"2026-12-26T00:00:00Z"}]}`))
	})

	mux.HandleFunc("/v1/domains/dom_1/verify", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"dom_1","domain_name":"acme.dev","verified_for_sending":true,"created_at":"2026-12-26T00:00:00Z"}`))
	})

	mux.HandleFunc("/v1/domains/dom_1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			_, _ = w.Write([]byte(`{"id":"dom_1","deleted":true}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"dom_1","domain_name":"acme.dev","verified_for_sending":true,"created_at":"2026-12-26T00:00:00Z"}`))
	})

	mux.HandleFunc("/v1/api-keys", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"id":"ak_1","token":"ngs_live_xyz","secret":"ngs_live_xyz","api_key":{"id":"ak_1","name":"worker","key_prefix":"ngs_live_","environment":"LIVE","permission":"SENDING_ACCESS","created_at":"2026-12-26T00:00:00Z","last_used_at":null}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"ak_1","name":"worker","key_prefix":"ngs_live_","environment":"LIVE","permission":"SENDING_ACCESS","created_at":"2026-12-26T00:00:00Z","last_used_at":null}]}`))
	})

	mux.HandleFunc("/v1/api-keys/ak_1", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"ak_1","deleted":true}`))
	})

	mux.HandleFunc("/v1/webhooks", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"id":"wh_1","signing_secret":"whsec_123","secret":"whsec_123","webhook":{"id":"wh_1","url":"https://acme.dev/wh","events":["email.delivered"],"status":"ACTIVE","secret_prefix":"whsec_","consecutive_failures":0,"created_at":"2026-12-26T00:00:00Z"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"wh_1","url":"https://acme.dev/wh","events":["email.delivered"],"status":"ACTIVE","secret_prefix":"whsec_","consecutive_failures":0,"created_at":"2026-12-26T00:00:00Z"}]}`))
	})

	mux.HandleFunc("/v1/webhooks/wh_1", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"id":"wh_1","url":"https://acme.dev/wh","events":["email.delivered"],"status":"ACTIVE","secret_prefix":"whsec_","consecutive_failures":0,"created_at":"2026-12-26T00:00:00Z"}`))
		case http.MethodPatch:
			_, _ = w.Write([]byte(`{"id":"wh_1","url":"https://acme.dev/wh","events":["email.delivered"],"status":"DISABLED","secret_prefix":"whsec_","consecutive_failures":0,"created_at":"2026-12-26T00:00:00Z"}`))
		case http.MethodDelete:
			_, _ = w.Write([]byte(`{"id":"wh_1","deleted":true}`))
		}
	})

	mux.HandleFunc("/v1/templates", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"id":"tpl_1","workspace_id":"ws_1","name":"otp","subject":"OTP","html_body":"<p>{{code}}</p>","text_body":"{{code}}","created_at":"2026-12-26T00:00:00Z","updated_at":"2026-12-26T00:00:00Z"}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"tpl_1","workspace_id":"ws_1","name":"otp","subject":"OTP","html_body":"<p>{{code}}</p>","text_body":"{{code}}","created_at":"2026-12-26T00:00:00Z","updated_at":"2026-12-26T00:00:00Z"}]}`))
	})

	mux.HandleFunc("/v1/templates/tpl_1", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodPatch:
			_, _ = w.Write([]byte(`{"id":"tpl_1","workspace_id":"ws_1","name":"otp","subject":"OTP","html_body":"<p>{{code}}</p>","text_body":"{{code}}","created_at":"2026-12-26T00:00:00Z","updated_at":"2026-12-26T00:00:00Z"}`))
		case http.MethodDelete:
			_, _ = w.Write([]byte(`{"id":"tpl_1","deleted":true}`))
		}
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx := context.Background()
	c := ngesend.MustNewClient("ngs_live_full", ngesend.WithBaseURL(srv.URL))

	// Path traversal checks
	for _, badID := range []string{"", " ", ".", "..", "../domains", "em_1/cancel"} {
		if _, err := c.Emails.Get(ctx, badID); err == nil {
			t.Fatalf("expected invalid path ID %q to fail", badID)
		}
	}

	batchRes, err := c.Batch.Send(ctx, []ngesend.SendEmailRequest{
		{From: "a@b.com", To: []string{"1@b.com"}, Subject: "1", Text: "Hi"},
		{From: "a@b.com", To: []string{"2@b.com"}, Subject: "2", Text: "Hi"},
	})
	if err != nil || len(batchRes.Data) != 2 {
		t.Fatalf("Batch.Send failed: %v", err)
	}

	if _, err := c.Emails.Get(ctx, "em_1"); err != nil {
		t.Fatalf("Emails.Get failed: %v", err)
	}
	if _, err := c.Emails.Update(ctx, "em_1", &ngesend.UpdateEmailRequest{ScheduledAt: "2026-12-28T00:00:00Z"}); err != nil {
		t.Fatalf("Emails.Update failed: %v", err)
	}
	if cancelled, err := c.Emails.Cancel(ctx, "em_1"); err != nil || cancelled.Status != ngesend.EmailStatusCancelled {
		t.Fatalf("Emails.Cancel failed: %v", err)
	}

	if _, err := c.Domains.Create(ctx, &ngesend.CreateDomainRequest{DomainName: "acme.dev"}); err != nil {
		t.Fatalf("Domains.Create failed: %v", err)
	}
	if _, err := c.Domains.Verify(ctx, "dom_1"); err != nil {
		t.Fatalf("Domains.Verify failed: %v", err)
	}
	if del, err := c.Domains.Delete(ctx, "dom_1"); err != nil || !del.Deleted {
		t.Fatalf("Domains.Delete failed: %v", err)
	}

	if _, err := c.APIKeys.Create(ctx, &ngesend.CreateAPIKeyRequest{Name: "worker", Permission: ngesend.PermissionSendingAccess}); err != nil {
		t.Fatalf("APIKeys.Create failed: %v", err)
	}
	if _, err := c.APIKeys.List(ctx); err != nil {
		t.Fatalf("APIKeys.List failed: %v", err)
	}
	if _, err := c.APIKeys.Delete(ctx, "ak_1"); err != nil {
		t.Fatalf("APIKeys.Delete failed: %v", err)
	}

	if _, err := c.Webhooks.Create(ctx, &ngesend.CreateWebhookRequest{
		URL:    "https://acme.dev/wh",
		Events: []ngesend.WebhookEventName{ngesend.WebhookEventEmailDelivered},
	}); err != nil {
		t.Fatalf("Webhooks.Create failed: %v", err)
	}
	if wh, err := c.Webhooks.Update(ctx, "wh_1", &ngesend.UpdateWebhookRequest{Status: ngesend.WebhookStatusDisabled}); err != nil || wh.Status != ngesend.WebhookStatusDisabled {
		t.Fatalf("Webhooks.Update failed: %v", err)
	}
	if _, err := c.Webhooks.Delete(ctx, "wh_1"); err != nil {
		t.Fatalf("Webhooks.Delete failed: %v", err)
	}

	if _, err := c.Templates.Create(ctx, &ngesend.UpsertTemplateRequest{Name: "otp", Subject: "OTP", HTML: "<p>{{code}}</p>"}); err != nil {
		t.Fatalf("Templates.Create failed: %v", err)
	}
	if _, err := c.Templates.Update(ctx, "tpl_1", &ngesend.UpsertTemplateRequest{Name: "otp", Subject: "OTP", HTMLBody: "<p>{{code}}</p>"}); err != nil {
		t.Fatalf("Templates.Update failed: %v", err)
	}
	if _, err := c.Templates.Delete(ctx, "tpl_1"); err != nil {
		t.Fatalf("Templates.Delete failed: %v", err)
	}
}

func TestRateLimitAndTimeoutErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/domains" {
			time.Sleep(120 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Retry-After", "12")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"message":"Rate limit exceeded for workspace"}`))
	}))
	defer srv.Close()

	c := ngesend.MustNewClient(
		"ngs_live_test",
		ngesend.WithBaseURL(srv.URL),
		ngesend.WithTimeout(40*time.Millisecond),
	)

	_, err := c.Emails.List(context.Background())
	if !ngesend.IsRateLimit(err) {
		t.Fatalf("expected IsRateLimit=true, got err=%v", err)
	}
	var apiErr *ngesend.Error
	if !errors.As(err, &apiErr) || !apiErr.HasRetryAfter || apiErr.RetryAfter != 12 {
		t.Fatalf("expected RetryAfter=12, got %+v", apiErr)
	}

	_, err = c.Domains.List(context.Background())
	if !ngesend.IsTimeout(err) {
		t.Fatalf("expected IsTimeout=true, got err=%v", err)
	}
}

func TestNonJSONErrorBodyTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(strings.Repeat("E", 2048)))
	}))
	defer srv.Close()

	c := ngesend.MustNewClient("ngs_live_test", ngesend.WithBaseURL(srv.URL))
	_, err := c.Domains.List(context.Background())
	if err == nil {
		t.Fatal("expected error on 502 response")
	}
	var apiErr *ngesend.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *ngesend.Error, got %T", err)
	}
	if !strings.HasSuffix(apiErr.Message, "... (truncated)") {
		t.Fatalf("expected truncated suffix, got len=%d", len(apiErr.Message))
	}
	if len(apiErr.Message) >= 1100 {
		t.Fatalf("expected compact truncated message, got len=%d", len(apiErr.Message))
	}
}
