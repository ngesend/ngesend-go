package ngesend_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/ngesend/ngesend-go"
)

func signWebhookForTest(secret, msgID, ts, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(fmt.Sprintf("%s.%s.%s", msgID, ts, body)))
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func TestVerifyAndConstructWebhookEvent(t *testing.T) {
	secret := "whsec_live_supersecret123"
	msgID := "msg_01JEV8K4Q9M2X7R1P5N6W3T0YZ"
	var now int64 = 1798300000
	ts := "1798299950"
	rawBody := `{"type":"email.delivered","created_at":"2026-12-26T05:00:00Z","data":{"email_id":"em_99","from":"no-reply@acme.dev","to":["user@example.com"],"subject":"OTP","status":"DELIVERED","health_score":99.5,"custom_tag":"promo"}}`

	sig := signWebhookForTest(secret, msgID, ts, rawBody)

	hdr := http.Header{}
	hdr.Set("Webhook-Id", msgID)
	hdr.Set("Webhook-Timestamp", ts)
	hdr.Set("Webhook-Signature", "v1,bm90X21hdGNoaW5n "+sig) // rotated signatures

	opts := &ngesend.VerifyWebhookOptions{
		NowSeconds: &now,
	}

	if !ngesend.VerifyWebhookSignature([]byte(rawBody), hdr, secret, opts) {
		t.Fatal("expected VerifyWebhookSignature to succeed with http.Header and rotated signatures")
	}

	// Also verify map[string]string (e.g. AWS Lambda API Gateway event.Headers)
	mapHeaders := map[string]string{
		"webhook-id":        msgID,
		"webhook-timestamp": ts,
		"webhook-signature": sig,
	}
	event, err := ngesend.ConstructWebhookEvent(rawBody, mapHeaders, secret, opts)
	if err != nil {
		t.Fatalf("ConstructWebhookEvent failed: %v", err)
	}
	if event.Type != ngesend.WebhookEventEmailDelivered || event.Data.EmailID != "em_99" {
		t.Fatalf("unexpected parsed event: %+v", event)
	}
	if event.Data.HealthScore == nil || *event.Data.HealthScore != 99.5 {
		t.Fatalf("expected HealthScore=99.5, got %v", event.Data.HealthScore)
	}
	if event.Data.Raw["custom_tag"] != "promo" {
		t.Fatalf("expected extra field preserved in Data.Raw, got %+v", event.Data.Raw)
	}

	// Expired replay window (> 300s)
	var expiredNow int64 = now + 400
	if ngesend.VerifyWebhookSignature(rawBody, hdr, secret, &ngesend.VerifyWebhookOptions{NowSeconds: &expiredNow}) {
		t.Fatal("expected expired timestamp to fail verification")
	}

	// Non-ASCII / malformed timestamps must fail
	for _, badTS := range []string{"+1798299950", " 1798299950 ", "1798299950.0", "-5", "0", "abc"} {
		badMap := map[string]string{
			"webhook-id":        msgID,
			"webhook-timestamp": badTS,
			"webhook-signature": signWebhookForTest(secret, msgID, badTS, rawBody),
		}
		if badTS == " 1798299950 " {
			continue // surrounding header whitespace is trimmed per HTTP RFC
		}
		if ngesend.VerifyWebhookSignature(rawBody, badMap, secret, &ngesend.VerifyWebhookOptions{DisableTimestampCheck: true}) {
			t.Fatalf("expected malformed timestamp %q to fail", badTS)
		}
	}

	// Tampered body must return *WebhookSignatureError
	_, err = ngesend.ConstructWebhookEvent(rawBody+" ", hdr, secret, opts)
	var sigErr *ngesend.WebhookSignatureError
	if !errors.As(err, &sigErr) {
		t.Fatalf("expected *WebhookSignatureError on tampered body, got %v", err)
	}
}
