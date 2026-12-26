package ngesend

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
)

// EmailsService handles transactional email operations (/v1/emails).
type EmailsService struct {
	client *Client
}

// Send queues a transactional email for immediate or scheduled delivery (POST /v1/emails).
func (s *EmailsService) Send(
	ctx context.Context,
	req *SendEmailRequest,
	opts ...RequestOption,
) (*SendEmailResponse, error) {
	payload, err := serializeSendEmailRequest(req)
	if err != nil {
		return nil, err
	}
	var out SendEmailResponse
	if err := s.client.doRequest(ctx, "POST", "/v1/emails", payload, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get retrieves a single email by ID (GET /v1/emails/{id}). Requires FULL_ACCESS.
func (s *EmailsService) Get(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*EmailRecord, error) {
	safeID, err := encodePathSegment(id, "email ID")
	if err != nil {
		return nil, err
	}
	var out EmailRecord
	if err := s.client.doRequest(ctx, "GET", "/v1/emails/"+safeID, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// List retrieves recent emails in the workspace (GET /v1/emails). Requires FULL_ACCESS.
func (s *EmailsService) List(
	ctx context.Context,
	opts ...RequestOption,
) (*ListEmailsResponse, error) {
	var out ListEmailsResponse
	if err := s.client.doRequest(ctx, "GET", "/v1/emails", nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update reschedules a pending scheduled email (PATCH /v1/emails/{id}). Requires FULL_ACCESS.
func (s *EmailsService) Update(
	ctx context.Context,
	id string,
	req *UpdateEmailRequest,
	opts ...RequestOption,
) (*EmailRecord, error) {
	safeID, err := encodePathSegment(id, "email ID")
	if err != nil {
		return nil, err
	}
	if req == nil {
		return nil, errors.New("ngesend: UpdateEmailRequest is required")
	}

	scheduledAt := resolveScheduledAt(req.ScheduledAt, req.ScheduledAtTime)
	if scheduledAt == "" {
		return nil, errors.New("ngesend: ScheduledAt or ScheduledAtTime is required when updating an email")
	}

	body := map[string]string{
		"scheduled_at": scheduledAt,
	}
	var out EmailRecord
	if err := s.client.doRequest(ctx, "PATCH", "/v1/emails/"+safeID, body, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Cancel cancels a scheduled email before it is sent (POST /v1/emails/{id}/cancel). Requires FULL_ACCESS.
func (s *EmailsService) Cancel(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*EmailRecord, error) {
	safeID, err := encodePathSegment(id, "email ID")
	if err != nil {
		return nil, err
	}
	var out EmailRecord
	if err := s.client.doRequest(ctx, "POST", "/v1/emails/"+safeID+"/cancel", nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

func resolveScheduledAt(raw string, ts *time.Time) string {
	if ts != nil {
		return ts.UTC().Format(time.RFC3339)
	}
	return strings.TrimSpace(raw)
}

func serializeSendEmailRequest(req *SendEmailRequest) (map[string]any, error) {
	if req == nil {
		return nil, errors.New("ngesend: SendEmailRequest is required")
	}
	from := strings.TrimSpace(req.From)
	if from == "" {
		return nil, errors.New("ngesend: From is required when sending an email")
	}
	if len(req.To) == 0 {
		return nil, errors.New("ngesend: To must contain at least one recipient")
	}

	toList := make([]string, len(req.To))
	for i, addr := range req.To {
		if strings.TrimSpace(addr) == "" {
			return nil, fmt.Errorf("ngesend: To[%d] must be a non-empty string", i)
		}
		toList[i] = addr
	}

	out := map[string]any{
		"from": req.From,
		"to":   toList,
	}

	if len(req.CC) > 0 {
		out["cc"] = append([]string(nil), req.CC...)
	}
	if len(req.BCC) > 0 {
		out["bcc"] = append([]string(nil), req.BCC...)
	}
	if len(req.ReplyTo) > 0 {
		out["reply_to"] = append([]string(nil), req.ReplyTo...)
	}
	if req.Subject != "" {
		out["subject"] = req.Subject
	}
	if req.HTML != "" {
		out["html"] = req.HTML
	}
	if req.Text != "" {
		out["text"] = req.Text
	}
	if tplID := strings.TrimSpace(req.TemplateID); tplID != "" {
		out["template_id"] = tplID
	}
	if req.Variables != nil {
		vars := make(map[string]string, len(req.Variables))
		for k, v := range req.Variables {
			vars[k] = v
		}
		out["variables"] = vars
	}
	if req.Template != nil {
		tplID := strings.TrimSpace(req.Template.ID)
		if tplID == "" {
			return nil, errors.New("ngesend: Template.ID is required when Template is provided")
		}
		tplMap := map[string]any{
			"id": tplID,
		}
		if req.Template.Variables != nil {
			vars := make(map[string]string, len(req.Template.Variables))
			for k, v := range req.Template.Variables {
				vars[k] = v
			}
			tplMap["variables"] = vars
		}
		out["template"] = tplMap
	}
	if len(req.Attachments) > 0 {
		atts, err := normalizeAttachments(req.Attachments)
		if err != nil {
			return nil, err
		}
		out["attachments"] = atts
	}
	if scheduledAt := resolveScheduledAt(req.ScheduledAt, req.ScheduledAtTime); scheduledAt != "" {
		out["scheduled_at"] = scheduledAt
	}

	return out, nil
}

func normalizeAttachments(items []Attachment) ([]map[string]string, error) {
	out := make([]map[string]string, 0, len(items))
	for i, att := range items {
		filename := strings.TrimSpace(att.Filename)
		if filename == "" {
			return nil, fmt.Errorf("ngesend: Attachments[%d].Filename is required", i)
		}
		if len(att.Content) > 0 && att.ContentBase64 != "" {
			return nil, fmt.Errorf("ngesend: Attachments[%d] cannot set both Content and ContentBase64", i)
		}

		var encoded string
		if att.ContentBase64 != "" {
			cleaned := strings.NewReplacer("\r", "", "\n", "").Replace(att.ContentBase64)
			if _, err := base64.StdEncoding.DecodeString(cleaned); err != nil {
				return nil, fmt.Errorf("ngesend: Attachments[%d].ContentBase64 is not valid base64: %w", i, err)
			}
			encoded = cleaned
		} else {
			encoded = base64.StdEncoding.EncodeToString(att.Content)
		}

		entry := map[string]string{
			"filename": filename,
			"content":  encoded,
		}
		if ct := strings.TrimSpace(att.ContentType); ct != "" {
			entry["content_type"] = ct
		}
		out = append(out, entry)
	}
	return out, nil
}
