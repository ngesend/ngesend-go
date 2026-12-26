package ngesend

import (
	"context"
	"errors"
	"strings"
)

// TemplatesService manages reusable email templates (/v1/templates).
type TemplatesService struct {
	client *Client
}

// Create creates a reusable email template with {{variable}} placeholders (POST /v1/templates).
// Requires FULL_ACCESS.
func (s *TemplatesService) Create(
	ctx context.Context,
	req *UpsertTemplateRequest,
	opts ...RequestOption,
) (*TemplateRecord, error) {
	body, err := serializeTemplateRequest(req)
	if err != nil {
		return nil, err
	}
	var out TemplateRecord
	if err := s.client.doRequest(ctx, "POST", "/v1/templates", body, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// List retrieves templates in the workspace (GET /v1/templates). Requires FULL_ACCESS.
func (s *TemplatesService) List(
	ctx context.Context,
	opts ...RequestOption,
) (*ListTemplatesResponse, error) {
	var out ListTemplatesResponse
	if err := s.client.doRequest(ctx, "GET", "/v1/templates", nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get retrieves a template by ID (GET /v1/templates/{id}). Requires FULL_ACCESS.
func (s *TemplatesService) Get(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*TemplateRecord, error) {
	safeID, err := encodePathSegment(id, "template ID")
	if err != nil {
		return nil, err
	}
	var out TemplateRecord
	if err := s.client.doRequest(ctx, "GET", "/v1/templates/"+safeID, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update modifies an existing template (PATCH /v1/templates/{id}). Requires FULL_ACCESS.
func (s *TemplatesService) Update(
	ctx context.Context,
	id string,
	req *UpsertTemplateRequest,
	opts ...RequestOption,
) (*TemplateRecord, error) {
	safeID, err := encodePathSegment(id, "template ID")
	if err != nil {
		return nil, err
	}
	body, err := serializeTemplateRequest(req)
	if err != nil {
		return nil, err
	}
	var out TemplateRecord
	if err := s.client.doRequest(ctx, "PATCH", "/v1/templates/"+safeID, body, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Remove deletes a template by ID (DELETE /v1/templates/{id}). Requires FULL_ACCESS.
func (s *TemplatesService) Remove(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*DeleteResourceResponse, error) {
	safeID, err := encodePathSegment(id, "template ID")
	if err != nil {
		return nil, err
	}
	var out DeleteResourceResponse
	if err := s.client.doRequest(ctx, "DELETE", "/v1/templates/"+safeID, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete is an alias for Remove.
func (s *TemplatesService) Delete(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*DeleteResourceResponse, error) {
	return s.Remove(ctx, id, opts...)
}

func serializeTemplateRequest(req *UpsertTemplateRequest) (map[string]string, error) {
	if req == nil {
		return nil, errors.New("ngesend: UpsertTemplateRequest is required")
	}
	if strings.TrimSpace(req.Name) == "" {
		return nil, errors.New("ngesend: template Name is required")
	}
	if strings.TrimSpace(req.Subject) == "" {
		return nil, errors.New("ngesend: template Subject is required")
	}

	htmlBody := req.HTMLBody
	if htmlBody == "" {
		htmlBody = req.HTML
	}
	textBody := req.TextBody
	if textBody == "" {
		textBody = req.Text
	}

	return map[string]string{
		"name":      req.Name,
		"subject":   req.Subject,
		"html_body": htmlBody,
		"text_body": textBody,
	}, nil
}
