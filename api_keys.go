package ngesend

import (
	"context"
	"errors"
	"strings"
)

// APIKeysService manages workspace API keys (/v1/api-keys).
type APIKeysService struct {
	client *Client
}

// Create mints a new workspace API key (POST /v1/api-keys). Requires FULL_ACCESS.
func (s *APIKeysService) Create(
	ctx context.Context,
	req *CreateAPIKeyRequest,
	opts ...RequestOption,
) (*CreateAPIKeyResponse, error) {
	if req == nil || strings.TrimSpace(req.Name) == "" {
		return nil, errors.New("ngesend: API key Name is required")
	}

	body := map[string]string{
		"name": strings.TrimSpace(req.Name),
	}
	if perm := strings.TrimSpace(string(req.Permission)); perm != "" {
		body["permission"] = perm
	}
	if env := strings.TrimSpace(string(req.Environment)); env != "" {
		body["environment"] = env
	}
	if domainID := strings.TrimSpace(req.DomainID); domainID != "" {
		body["domain_id"] = domainID
	}
	if quotaID := strings.TrimSpace(req.QuotaID); quotaID != "" {
		body["quota_id"] = quotaID
	}

	var out CreateAPIKeyResponse
	if err := s.client.doRequest(ctx, "POST", "/v1/api-keys", body, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// List returns active API keys in the workspace (GET /v1/api-keys). Requires FULL_ACCESS.
func (s *APIKeysService) List(
	ctx context.Context,
	opts ...RequestOption,
) (*ListAPIKeysResponse, error) {
	var out ListAPIKeysResponse
	if err := s.client.doRequest(ctx, "GET", "/v1/api-keys", nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Remove revokes an API key by ID (DELETE /v1/api-keys/{id}). Requires FULL_ACCESS.
func (s *APIKeysService) Remove(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*DeleteResourceResponse, error) {
	safeID, err := encodePathSegment(id, "API key ID")
	if err != nil {
		return nil, err
	}
	var out DeleteResourceResponse
	if err := s.client.doRequest(ctx, "DELETE", "/v1/api-keys/"+safeID, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete is an alias for Remove.
func (s *APIKeysService) Delete(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*DeleteResourceResponse, error) {
	return s.Remove(ctx, id, opts...)
}
