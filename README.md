# ngesend-go

Official zero-dependency Go SDK for the [ngesend](https://ngesend.dev) transactional email API.

- **Zero external dependencies**: built strictly on the Go standard library (`net/http`, `context`, `crypto/hmac`, `encoding/json`)
- **Idiomatic Go**: `context.Context` support, functional options, strongly-typed requests/responses, and `errors.As` inspection
- **Complete API coverage**: Emails, Batch, Domains, API Keys, Webhooks, Templates, and constant-time HMAC-SHA256 webhook verification
- **Go 1.21+** compatible

## Installation

```bash
go get github.com/ngesend/ngesend-go
```

## Quick Start

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/ngesend/ngesend-go"
)

func main() {
	// Reads NGESEND_API_KEY (or RESEND_API_KEY) automatically when apiKey is ""
	client, err := ngesend.NewClient("")
	if err != nil {
		log.Fatal(err)
	}

	email, err := client.Emails.Send(
		context.Background(),
		&ngesend.SendEmailRequest{
			From:    "Acme <no-reply@acme.dev>",
			To:      []string{"customer@example.com"},
			Subject: "Your login verification code",
			HTML:    "<p>Your verification code: <strong>482910</strong></p>",
		},
		ngesend.WithIdempotencyKey("otp-user-8841-1733880000"),
	)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Queued email %s (%s)\n", email.ID, email.Status)
}
```

## Configuration Options

```go
client, err := ngesend.NewClient(
	"ngs_live_xxxxxxxx",
	ngesend.WithBaseURL("https://api.ngesend.dev"),
	ngesend.WithTimeout(15*time.Second),
	ngesend.WithHeaders(map[string]string{
		"X-Source-Service": "checkout-api",
	}),
)
```

## Sending with Templates, Attachments & Scheduling

```go
sendAt := time.Now().Add(2 * time.Hour)
pdfBytes, _ := os.ReadFile("invoice-412.pdf")

resp, err := client.Emails.Send(ctx, &ngesend.SendEmailRequest{
	From:       "Billing <billing@acme.dev>",
	To:         []string{"buyer@example.com"},
	ReplyTo:    []string{"support@acme.dev"},
	TemplateID: "0195f3c0-1234-7000-8000-abcdef123456",
	Variables: map[string]string{
		"customer_name":  "Budi",
		"invoice_number": "INV-412",
	},
	Attachments: []ngesend.Attachment{
		{
			Filename:    "invoice-412.pdf",
			Content:     pdfBytes, // raw []byte is automatically Base64-encoded
			ContentType: "application/pdf",
		},
	},
	ScheduledAtTime: &sendAt,
})
```

## Atomic Batch Sending (Up to 100 Emails)

```go
batchResp, err := client.Batch.Send(ctx, []ngesend.SendEmailRequest{
	{
		From:    "Acme <no-reply@acme.dev>",
		To:      []string{"alice@example.com"},
		Subject: "Receipt #101",
		HTML:    "<p>Thank you, Alice!</p>",
	},
	{
		From:    "Acme <no-reply@acme.dev>",
		To:      []string{"bob@example.com"},
		Subject: "Receipt #102",
		HTML:    "<p>Thank you, Bob!</p>",
	},
})
```

## Managing Domains, Templates, Webhooks & API Keys

Requires an API key with `FULL_ACCESS` permission:

```go
// Domains
domain, err := client.Domains.Create(ctx, &ngesend.CreateDomainRequest{
	DomainName: "mail.acme.dev",
})
verified, err := client.Domains.Verify(ctx, domain.ID)

// Templates
tpl, err := client.Templates.Create(ctx, &ngesend.UpsertTemplateRequest{
	Name:    "otp-login",
	Subject: "Code: {{otp}}",
	HTML:    "<p>Hello {{name}}, your code is <strong>{{otp}}</strong>.</p>",
})

// Webhooks
wh, err := client.Webhooks.Create(ctx, &ngesend.CreateWebhookRequest{
	URL: "https://acme.dev/webhooks/ngesend",
	Events: []ngesend.WebhookEventName{
		ngesend.WebhookEventEmailDelivered,
		ngesend.WebhookEventEmailBounced,
	},
})

// API Keys
key, err := client.APIKeys.Create(ctx, &ngesend.CreateAPIKeyRequest{
	Name:        "billing-worker",
	Permission:  ngesend.PermissionSendingAccess,
	Environment: ngesend.EnvironmentLive,
})
```

## Verifying Webhook Signatures (`net/http`, Gin, Chi, Echo, Lambda)

`ConstructWebhookEvent` and `VerifyWebhookSignature` verify `webhook-id`, `webhook-timestamp` (5-minute replay tolerance by default), and `webhook-signature` (`v1,<base64>` including rotated secrets) in constant time.

```go
func webhookHandler(w http.ResponseWriter, r *http.Request) {
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}

	event, err := ngesend.ConstructWebhookEvent(
		rawBody,
		r.Header,
		os.Getenv("NGESEND_WEBHOOK_SECRET"),
		nil,
	)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}

	log.Printf("Webhook %s for email %s (%s)", event.Type, event.Data.EmailID, event.Data.Status)
	w.WriteHeader(http.StatusOK)
}
```

## Structured Error Handling

```go
resp, err := client.Emails.Send(ctx, req)
if err != nil {
	var apiErr *ngesend.Error
	if errors.As(err, &apiErr) {
		log.Printf("API error %s (HTTP %d): %s", apiErr.Name, apiErr.StatusCode, apiErr.Message)
		if ngesend.IsRateLimit(err) && apiErr.HasRetryAfter {
			log.Printf("Retry after %d seconds", apiErr.RetryAfter)
		}
	}
	return err
}
```

## License

MIT
