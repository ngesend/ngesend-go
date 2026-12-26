package ngesend

import (
	"errors"
	"fmt"
)

// ErrorName classifies API, network, and client-side transport errors returned by ngesend.
type ErrorName string

const (
	ErrorNameValidation          ErrorName = "validation_error"
	ErrorNameAuthentication      ErrorName = "authentication_error"
	ErrorNameQuotaExhausted      ErrorName = "quota_exhausted"
	ErrorNameForbidden           ErrorName = "forbidden_error"
	ErrorNameNotFound            ErrorName = "not_found"
	ErrorNameIdempotencyConflict ErrorName = "idempotency_conflict"
	ErrorNameUnprocessableEntity ErrorName = "unprocessable_entity"
	ErrorNameRateLimitExceeded   ErrorName = "rate_limit_exceeded"
	ErrorNameNetwork             ErrorName = "network_error"
	ErrorNameTimeout             ErrorName = "timeout_error"
	ErrorNameInternalServer      ErrorName = "internal_server_error"
	ErrorNameAPI                 ErrorName = "api_error"
)

// Error represents a structured HTTP API or transport failure from ngesend.
type Error struct {
	// Name is the machine-readable error classification (e.g. "rate_limit_exceeded").
	Name ErrorName `json:"name"`
	// Message is the human-readable error message returned by the API or transport.
	Message string `json:"message"`
	// StatusCode is the HTTP status code, or 0 for network/timeout errors.
	StatusCode int `json:"status_code"`
	// RetryAfter is the Retry-After duration in seconds when provided by the server (e.g. on 429).
	RetryAfter int `json:"retry_after,omitempty"`
	// HasRetryAfter reports whether the server explicitly returned a Retry-After header.
	HasRetryAfter bool `json:"-"`
}

func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.StatusCode > 0 {
		return fmt.Sprintf("ngesend: %s (status %d): %s", e.Name, e.StatusCode, e.Message)
	}
	return fmt.Sprintf("ngesend: %s: %s", e.Name, e.Message)
}

// WebhookSignatureError is returned when webhook HMAC verification or payload decoding fails.
type WebhookSignatureError struct {
	Message string
}

func (e *WebhookSignatureError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return "ngesend webhook: " + e.Message
}

func statusToErrorName(status int) ErrorName {
	switch status {
	case 400:
		return ErrorNameValidation
	case 401:
		return ErrorNameAuthentication
	case 402:
		return ErrorNameQuotaExhausted
	case 403:
		return ErrorNameForbidden
	case 404:
		return ErrorNameNotFound
	case 409:
		return ErrorNameIdempotencyConflict
	case 422:
		return ErrorNameUnprocessableEntity
	case 429:
		return ErrorNameRateLimitExceeded
	default:
		if status >= 500 {
			return ErrorNameInternalServer
		}
		return ErrorNameAPI
	}
}

// IsRateLimit reports whether err is a *ngesend.Error with status 429 (rate_limit_exceeded).
func IsRateLimit(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.Name == ErrorNameRateLimitExceeded
}

// IsNotFound reports whether err is a *ngesend.Error with status 404 (not_found).
func IsNotFound(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.Name == ErrorNameNotFound
}

// IsAuthentication reports whether err is a *ngesend.Error with status 401 (authentication_error).
func IsAuthentication(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.Name == ErrorNameAuthentication
}

// IsQuotaExhausted reports whether err is a *ngesend.Error with status 402 (quota_exhausted).
func IsQuotaExhausted(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.Name == ErrorNameQuotaExhausted
}

// IsTimeout reports whether err is a *ngesend.Error classified as timeout_error.
func IsTimeout(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.Name == ErrorNameTimeout
}
