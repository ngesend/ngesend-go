package ngesend

import (
	"context"
	"errors"
	"strings"
)

// DomainsService manages sender domains and DNS verification (/v1/domains).
type DomainsService struct {
	client *Client
}

// Create registers a sender domain in the workspace (POST /v1/domains). Requires FULL_ACCESS.
func (s *DomainsService) Create(
	ctx context.Context,
	req *CreateDomainRequest,
	opts ...RequestOption,
) (*DomainRecord, error) {
	if req == nil || strings.TrimSpace(req.DomainName) == "" {
		return nil, errors.New("ngesend: DomainName is required")
	}

	body := map[string]string{
		"domain_name": strings.TrimSpace(req.DomainName),
	}
	if region := strings.TrimSpace(req.Region); region != "" {
		body["region"] = region
	}

	var out DomainRecord
	if err := s.client.doRequest(ctx, "POST", "/v1/domains", body, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// List returns all sender domains in the workspace (GET /v1/domains). Requires FULL_ACCESS.
func (s *DomainsService) List(
	ctx context.Context,
	opts ...RequestOption,
) (*ListDomainsResponse, error) {
	var out ListDomainsResponse
	if err := s.client.doRequest(ctx, "GET", "/v1/domains", nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get retrieves domain details and DNS verification status (GET /v1/domains/{id}). Requires FULL_ACCESS.
func (s *DomainsService) Get(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*DomainRecord, error) {
	safeID, err := encodePathSegment(id, "domain ID")
	if err != nil {
		return nil, err
	}
	var out DomainRecord
	if err := s.client.doRequest(ctx, "GET", "/v1/domains/"+safeID, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Verify triggers live DNS verification for a sender domain (POST /v1/domains/{id}/verify). Requires FULL_ACCESS.
func (s *DomainsService) Verify(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*DomainRecord, error) {
	safeID, err := encodePathSegment(id, "domain ID")
	if err != nil {
		return nil, err
	}
	var out DomainRecord
	if err := s.client.doRequest(ctx, "POST", "/v1/domains/"+safeID+"/verify", nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Remove deletes a sender domain from the workspace (DELETE /v1/domains/{id}). Requires FULL_ACCESS.
func (s *DomainsService) Remove(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*DeleteResourceResponse, error) {
	safeID, err := encodePathSegment(id, "domain ID")
	if err != nil {
		return nil, err
	}
	var out DeleteResourceResponse
	if err := s.client.doRequest(ctx, "DELETE", "/v1/domains/"+safeID, nil, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete is an alias for Remove.
func (s *DomainsService) Delete(
	ctx context.Context,
	id string,
	opts ...RequestOption,
) (*DeleteResourceResponse, error) {
	return s.Remove(ctx, id, opts...)
}
