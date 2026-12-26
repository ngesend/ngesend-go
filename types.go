package ngesend

import (
	"encoding/json"
	"time"
)

// Environment indicates whether a key or email operates in LIVE or TEST mode.
type Environment string

const (
	EnvironmentLive Environment = "LIVE"
	EnvironmentTest Environment = "TEST"
)

// APIKeyPermission controls the scope of an API key.
type APIKeyPermission string

const (
	PermissionSendingAccess APIKeyPermission = "SENDING_ACCESS"
	PermissionFullAccess    APIKeyPermission = "FULL_ACCESS"
)

// WebhookStatus represents the delivery state of a webhook endpoint.
type WebhookStatus string

const (
	WebhookStatusActive   WebhookStatus = "ACTIVE"
	WebhookStatusDisabled WebhookStatus = "DISABLED"
)

// WebhookEventName enumerates supported webhook event types.
type WebhookEventName string

const (
	WebhookEventEmailSent       WebhookEventName = "email.sent"
	WebhookEventEmailDelivered  WebhookEventName = "email.delivered"
	WebhookEventEmailBounced    WebhookEventName = "email.bounced"
	WebhookEventEmailComplained WebhookEventName = "email.complained"
	WebhookEventEmailFailed     WebhookEventName = "email.failed"
)

// EmailStatus represents the lifecycle state of an email in ngesend.
type EmailStatus string

const (
	EmailStatusQueued     EmailStatus = "QUEUED"
	EmailStatusScheduled  EmailStatus = "SCHEDULED"
	EmailStatusSending    EmailStatus = "SENDING"
	EmailStatusSent       EmailStatus = "SENT"
	EmailStatusDelivered  EmailStatus = "DELIVERED"
	EmailStatusBounced    EmailStatus = "BOUNCED"
	EmailStatusComplained EmailStatus = "COMPLAINED"
	EmailStatusFailed     EmailStatus = "FAILED"
	EmailStatusCancelled  EmailStatus = "CANCELLED"
)

// Attachment represents a file attached to an outgoing email.
// Provide either raw bytes in Content (automatically Base64-encoded by the SDK)
// or a pre-encoded Base64 string in ContentBase64.
type Attachment struct {
	Filename      string
	Content       []byte
	ContentBase64 string
	ContentType   string
}

// EmailTemplateRef references a stored template and its placeholder variables inline.
type EmailTemplateRef struct {
	ID        string            `json:"id"`
	Variables map[string]string `json:"variables,omitempty"`
}

// SendEmailRequest describes the payload for POST /v1/emails.
type SendEmailRequest struct {
	From            string
	To              []string
	CC              []string
	BCC             []string
	ReplyTo         []string
	Subject         string
	HTML            string
	Text            string
	TemplateID      string
	Variables       map[string]string
	Template        *EmailTemplateRef
	Attachments     []Attachment
	ScheduledAt     string
	ScheduledAtTime *time.Time
}

// SendEmailResponse is returned when an email is accepted for delivery.
type SendEmailResponse struct {
	ID          string      `json:"id"`
	Status      EmailStatus `json:"status"`
	Environment Environment `json:"environment"`
	ScheduledAt string      `json:"scheduled_at,omitempty"`
	CreatedAt   string      `json:"created_at"`
}

// SendBatchEmailsResponse is returned by POST /v1/emails/batch.
type SendBatchEmailsResponse struct {
	Data []SendEmailResponse `json:"data"`
}

// EmailRecord represents a full email resource returned by GET / PATCH / cancel endpoints.
type EmailRecord struct {
	ID           string      `json:"id"`
	From         string      `json:"from"`
	To           []string    `json:"to"`
	Subject      string      `json:"subject"`
	Status       EmailStatus `json:"status"`
	Environment  Environment `json:"environment"`
	SESMessageID string      `json:"ses_message_id,omitempty"`
	HTMLBody     string      `json:"html_body,omitempty"`
	LastError    string      `json:"last_error,omitempty"`
	ScheduledAt  string      `json:"scheduled_at,omitempty"`
	SentAt       string      `json:"sent_at,omitempty"`
	DeliveredAt  string      `json:"delivered_at,omitempty"`
	CreatedAt    string      `json:"created_at"`
}

// ListEmailsResponse wraps a list of recent workspace emails.
type ListEmailsResponse struct {
	Data []EmailRecord `json:"data"`
}

// UpdateEmailRequest reschedules a pending scheduled email via PATCH /v1/emails/{id}.
// Provide either ScheduledAt (RFC3339 string) or ScheduledAtTime (*time.Time).
type UpdateEmailRequest struct {
	ScheduledAt     string
	ScheduledAtTime *time.Time
}

// DomainRecord represents a sender domain and its DNS verification state.
type DomainRecord struct {
	ID                 string   `json:"id"`
	DomainName         string   `json:"domain_name"`
	Region             string   `json:"region"`
	MailFromSubdomain  string   `json:"mail_from_subdomain"`
	DKIMSelector       string   `json:"dkim_selector"`
	DKIMPublicKey      string   `json:"dkim_public_key"`
	DKIMTokens         []string `json:"dkim_tokens"`
	DKIMStatus         string   `json:"dkim_status"`
	MailFromStatus     string   `json:"mail_from_status"`
	VerifiedForSending bool     `json:"verified_for_sending"`
	CreatedAt          string   `json:"created_at"`
}

// ListDomainsResponse wraps workspace sender domains.
type ListDomainsResponse struct {
	Data []DomainRecord `json:"data"`
}

// CreateDomainRequest registers a new sender domain via POST /v1/domains.
type CreateDomainRequest struct {
	DomainName string `json:"domain_name"`
	Region     string `json:"region,omitempty"`
}

// DeleteResourceResponse confirms deletion of a domain, API key, webhook, or template.
type DeleteResourceResponse struct {
	ID      string `json:"id"`
	Deleted bool   `json:"deleted"`
}

// APIKeySummary describes an active workspace API key (without its raw secret).
type APIKeySummary struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	KeyPrefix   string           `json:"key_prefix"`
	Environment Environment      `json:"environment"`
	Permission  APIKeyPermission `json:"permission"`
	DomainID    *string          `json:"domain_id,omitempty"`
	DomainName  *string          `json:"domain_name,omitempty"`
	QuotaID     *string          `json:"quota_id,omitempty"`
	QuotaName   *string          `json:"quota_name,omitempty"`
	CreatedAt   string           `json:"created_at"`
	LastUsedAt  *string          `json:"last_used_at"`
}

// ListAPIKeysResponse wraps active workspace API keys.
type ListAPIKeysResponse struct {
	Data []APIKeySummary `json:"data"`
}

// CreateAPIKeyRequest creates a new API key via POST /v1/api-keys.
type CreateAPIKeyRequest struct {
	Name        string           `json:"name"`
	Permission  APIKeyPermission `json:"permission,omitempty"`
	Environment Environment      `json:"environment,omitempty"`
	DomainID    string           `json:"domain_id,omitempty"`
	QuotaID     string           `json:"quota_id,omitempty"`
}

// CreateAPIKeyResponse returns the newly minted API key token alongside its summary.
type CreateAPIKeyResponse struct {
	ID     string        `json:"id"`
	Token  string        `json:"token"`
	Secret string        `json:"secret"`
	APIKey APIKeySummary `json:"api_key"`
}

// WebhookRecord represents a registered webhook endpoint.
type WebhookRecord struct {
	ID                  string             `json:"id"`
	URL                 string             `json:"url"`
	Events              []WebhookEventName `json:"events"`
	Status              WebhookStatus      `json:"status"`
	SecretPrefix        string             `json:"secret_prefix"`
	ConsecutiveFailures int                `json:"consecutive_failures"`
	CreatedAt           string             `json:"created_at"`
}

// ListWebhooksResponse wraps registered workspace webhooks.
type ListWebhooksResponse struct {
	Data []WebhookRecord `json:"data"`
}

// CreateWebhookRequest registers a webhook endpoint via POST /v1/webhooks.
type CreateWebhookRequest struct {
	URL    string             `json:"url"`
	Events []WebhookEventName `json:"events"`
}

// CreateWebhookResponse includes the one-time signing secret and webhook record.
type CreateWebhookResponse struct {
	ID            string        `json:"id"`
	SigningSecret string        `json:"signing_secret"`
	Secret        string        `json:"secret"`
	Webhook       WebhookRecord `json:"webhook"`
}

// UpdateWebhookRequest enables or disables a webhook via PATCH /v1/webhooks/{id}.
type UpdateWebhookRequest struct {
	Status WebhookStatus `json:"status"`
}

// TemplateRecord represents a reusable email template stored in the workspace.
type TemplateRecord struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	Name        string `json:"name"`
	Subject     string `json:"subject"`
	HTMLBody    string `json:"html_body"`
	TextBody    string `json:"text_body"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// ListTemplatesResponse wraps workspace email templates.
type ListTemplatesResponse struct {
	Data []TemplateRecord `json:"data"`
}

// UpsertTemplateRequest creates or updates a reusable email template.
// You may populate either HTMLBody/TextBody or their shorthand aliases HTML/Text.
type UpsertTemplateRequest struct {
	Name     string
	Subject  string
	HTMLBody string
	TextBody string
	HTML     string
	Text     string
}

// WebhookEventData holds the event data payload delivered inside a webhook notification.
// Extra fields sent by newer API versions are preserved in Raw.
type WebhookEventData struct {
	EmailID     string         `json:"email_id"`
	From        string         `json:"from"`
	To          []string       `json:"to"`
	Subject     string         `json:"subject"`
	Status      EmailStatus    `json:"status"`
	HealthScore *float64       `json:"health_score,omitempty"`
	Reason      string         `json:"reason,omitempty"`
	Raw         map[string]any `json:"-"`
}

// UnmarshalJSON populates both strongly-typed fields and Raw for forward compatibility.
func (d *WebhookEventData) UnmarshalJSON(b []byte) error {
	type alias WebhookEventData
	var typed alias
	if err := json.Unmarshal(b, &typed); err != nil {
		return err
	}
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*d = WebhookEventData(typed)
	d.Raw = raw
	return nil
}

// WebhookEventPayload represents a verified incoming ngesend webhook event.
type WebhookEventPayload struct {
	Type      WebhookEventName `json:"type"`
	CreatedAt string           `json:"created_at"`
	Data      WebhookEventData `json:"data"`
}

// VerifyWebhookOptions configures timestamp tolerance when verifying webhook signatures.
type VerifyWebhookOptions struct {
	// ToleranceSeconds is the maximum allowed clock skew in seconds between
	// webhook-timestamp and the current time.
	// If nil, defaults to 300 seconds (5 minutes). Set to a pointer to 0 (e.g. IntPtr(0))
	// or DisableTimestampCheck: true to skip timestamp age checking.
	ToleranceSeconds *int
	// DisableTimestampCheck disables replay-window age validation when true.
	DisableTimestampCheck bool
	// NowSeconds overrides the current Unix timestamp in seconds (primarily for unit tests).
	NowSeconds *int64
}
