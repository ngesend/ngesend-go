package ngesend

import (
	"context"
	"errors"
	"fmt"
)

// BatchService handles atomic batch email queueing (/v1/emails/batch).
type BatchService struct {
	client *Client
}

// Send queues up to 100 distinct transactional emails atomically in a single request
// (POST /v1/emails/batch).
func (s *BatchService) Send(
	ctx context.Context,
	emails []SendEmailRequest,
	opts ...RequestOption,
) (*SendBatchEmailsResponse, error) {
	if len(emails) == 0 {
		return nil, errors.New("ngesend: batch emails slice must contain at least one email")
	}

	serialized := make([]map[string]any, 0, len(emails))
	for i := range emails {
		item, err := serializeSendEmailRequest(&emails[i])
		if err != nil {
			return nil, fmt.Errorf("batch[%d]: %w", i, err)
		}
		serialized = append(serialized, item)
	}

	body := map[string]any{
		"emails": serialized,
	}

	var out SendBatchEmailsResponse
	if err := s.client.doRequest(ctx, "POST", "/v1/emails/batch", body, &out, opts); err != nil {
		return nil, err
	}
	return &out, nil
}
