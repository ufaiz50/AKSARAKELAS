package payments

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang-rest-api-template/pkg/models"
)

// MockGateway is a deterministic local/staging gateway for QRIS & Virtual Account
// testing. Production/Release mode MUST reject mock webhooks with HTTP 403.
type MockGateway struct {
	WebhookSecret string
	BaseURL       string
}

func (g *MockGateway) Provider() string {
	return models.PaymentProviderMock
}

// SignMockWebhook returns the hex-encoded HMAC-SHA256 signature for mock webhooks.
func SignMockWebhook(secret string, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(rawBody)
	return hex.EncodeToString(mac.Sum(nil))
}

func (g *MockGateway) CreateCheckout(_ context.Context, input CheckoutInput) (*CheckoutOutput, error) {
	channel := strings.ToLower(strings.TrimSpace(input.PaymentChannel))
	if !models.IsValidPaymentChannel(channel) {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedChannel, input.PaymentChannel)
	}
	if strings.TrimSpace(input.ExternalOrderID) == "" || input.AmountIDR <= 0 {
		return nil, fmt.Errorf("external_order_id and positive amount_idr are required")
	}

	now := time.Now().UTC()
	expiresAt := now.Add(defaultExpiryDuration(channel, input.ExpiryMinutes))
	digest := sha256.Sum256([]byte(fmt.Sprintf("%s|%s|%d|%s", input.ExternalOrderID, input.SchoolID, input.AmountIDR, channel)))
	extTxID := "MOCK-TX-" + strings.ToUpper(hex.EncodeToString(digest[:8]))

	out := &CheckoutOutput{
		Provider:              models.PaymentProviderMock,
		PaymentChannel:        channel,
		ExternalOrderID:       input.ExternalOrderID,
		ExternalTransactionID: extTxID,
		ExpiresAt:             expiresAt,
	}

	baseURL := strings.TrimRight(strings.TrimSpace(g.BaseURL), "/")
	if baseURL == "" {
		baseURL = "https://mock-pay.aksarakelas.local"
	}
	out.CheckoutURL = fmt.Sprintf("%s/checkout?order_id=%s&channel=%s", baseURL, url.QueryEscape(input.ExternalOrderID), url.QueryEscape(channel))

	if channel == models.PaymentChannelQRIS {
		out.QRString = buildDeterministicMockQRIS(input.ExternalOrderID, input.AmountIDR, digest[:])
	} else {
		bank := bankNameForChannel(channel)
		if bank == "" {
			bank = "OTHER"
		}
		out.VABank = bank
		out.VANumber = buildDeterministicMockVA(channel, digest[:])
	}

	reqPayload := map[string]interface{}{
		"provider":          models.PaymentProviderMock,
		"external_order_id": input.ExternalOrderID,
		"invoice_number":    input.InvoiceNumber,
		"school_id":         input.SchoolID,
		"amount_idr":        input.AmountIDR,
		"payment_channel":   channel,
		"expires_at":        expiresAt.Format(time.RFC3339),
	}
	if rawReq, err := json.Marshal(reqPayload); err == nil {
		out.RawRequestJSON = string(rawReq)
	}
	return out, nil
}

type mockWebhookPayload struct {
	EventID               string `json:"event_id"`
	WebhookEventID        string `json:"webhook_event_id"`
	ExternalOrderID       string `json:"external_order_id"`
	OrderID               string `json:"order_id"`
	ExternalTransactionID string `json:"external_transaction_id"`
	TransactionID         string `json:"transaction_id"`
	Status                string `json:"status"`
	AmountIDR             *int64 `json:"amount_idr"`
	SettledAmountIDR      *int64 `json:"settled_amount_idr"`
	Amount                *int64 `json:"amount"`
	PaymentChannel        string `json:"payment_channel"`
	PaidAt                string `json:"paid_at"`
}

func (g *MockGateway) VerifyAndParseWebhook(headers http.Header, rawBody []byte) (*WebhookEvent, error) {
	if strings.TrimSpace(g.WebhookSecret) == "" {
		return nil, fmt.Errorf("%w: PAYMENT_MOCK_WEBHOOK_SECRET is empty", ErrGatewayNotConfigured)
	}
	sig := ""
	if headers != nil {
		sig = headers.Get("X-Mock-Signature")
	}
	if !verifyHMACSHA256Hex(rawBody, g.WebhookSecret, sig) {
		return nil, ErrInvalidSignature
	}

	var payload mockWebhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidWebhookPayload, err)
	}

	orderID := strings.TrimSpace(payload.ExternalOrderID)
	if orderID == "" {
		orderID = strings.TrimSpace(payload.OrderID)
	}
	if orderID == "" {
		return nil, fmt.Errorf("%w: external_order_id is required", ErrInvalidWebhookPayload)
	}

	status := normalizeMockStatus(payload.Status)
	if status == "" {
		return nil, fmt.Errorf("%w: unsupported status %q", ErrInvalidWebhookPayload, payload.Status)
	}

	var amount int64
	switch {
	case payload.SettledAmountIDR != nil:
		amount = *payload.SettledAmountIDR
	case payload.AmountIDR != nil:
		amount = *payload.AmountIDR
	case payload.Amount != nil:
		amount = *payload.Amount
	}

	eventID := strings.TrimSpace(payload.WebhookEventID)
	if eventID == "" {
		eventID = strings.TrimSpace(payload.EventID)
	}
	txID := strings.TrimSpace(payload.ExternalTransactionID)
	if txID == "" {
		txID = strings.TrimSpace(payload.TransactionID)
	}
	if eventID == "" {
		eventID = fmt.Sprintf("mock:%s:%s", orderID, status)
	}

	var paidAt *time.Time
	if rawPaid := strings.TrimSpace(payload.PaidAt); rawPaid != "" {
		if parsed, err := time.Parse(time.RFC3339, rawPaid); err == nil {
			t := parsed.UTC()
			paidAt = &t
		}
	}

	return &WebhookEvent{
		Provider:              models.PaymentProviderMock,
		WebhookEventID:        eventID,
		ExternalOrderID:       orderID,
		ExternalTransactionID: txID,
		Status:                status,
		SettledAmountIDR:      amount,
		PaidAt:                paidAt,
		PaymentChannel:        strings.ToLower(strings.TrimSpace(payload.PaymentChannel)),
		RawStatus:             payload.Status,
	}, nil
}

func normalizeMockStatus(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "paid", "settlement", "settled", "capture", "success":
		return models.PaymentStatusPaid
	case "pending", "unpaid":
		return models.PaymentStatusPending
	case "expired", "expire":
		return models.PaymentStatusExpired
	case "failed", "deny", "cancel", "cancelled", "failure":
		return models.PaymentStatusFailed
	case "refunded", "refund":
		return models.PaymentStatusRefunded
	default:
		return ""
	}
}

func tlv(tag, value string) string {
	return fmt.Sprintf("%s%02d%s", tag, len(value), value)
}

func crc16CCITT(data []byte) uint16 {
	var crc uint16 = 0xFFFF
	for _, b := range data {
		crc ^= uint16(b) << 8
		for i := 0; i < 8; i++ {
			if (crc & 0x8000) != 0 {
				crc = (crc << 1) ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

func buildDeterministicMockQRIS(orderID string, amountIDR int64, digest []byte) string {
	merchantAcc := tlv("00", "ID.CO.AKSARA.MOCK") +
		tlv("01", "93600999"+strings.ToUpper(hex.EncodeToString(digest[:4]))) +
		tlv("02", "ID2026AKSARA001") +
		tlv("03", "UMI")
	ref := orderID
	if len(ref) > 25 {
		ref = ref[len(ref)-25:]
	}
	body := tlv("00", "01") +
		tlv("01", "12") +
		tlv("26", merchantAcc) +
		tlv("52", "8299") +
		tlv("53", "360") +
		tlv("54", fmt.Sprintf("%d", amountIDR)) +
		tlv("58", "ID") +
		tlv("59", "AKSARA KELAS") +
		tlv("60", "JAKARTA") +
		tlv("62", tlv("01", ref)) +
		"6304"
	return body + fmt.Sprintf("%04X", crc16CCITT([]byte(body)))
}

func buildDeterministicMockVA(channel string, digest []byte) string {
	prefix := "88000"
	switch channel {
	case models.PaymentChannelVABCA:
		prefix = "88010"
	case models.PaymentChannelVABNI:
		prefix = "88080"
	case models.PaymentChannelVABRI:
		prefix = "88020"
	case models.PaymentChannelVAMandiri:
		prefix = "88090"
	case models.PaymentChannelVAPermata:
		prefix = "88050"
	}
	num := binary.BigEndian.Uint64(digest[:8]) % 100000000000
	return fmt.Sprintf("%s%011d", prefix, num)
}
